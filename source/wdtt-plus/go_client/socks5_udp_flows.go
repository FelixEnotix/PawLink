package main

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	socksMaxUDPLookups   = 8
	socksMaxUDPPending   = 4
	socksUDPOpenTimeout  = 3 * time.Second
	socksUDPWriteTimeout = 250 * time.Millisecond
)

type socksUDPFlow struct {
	connection   net.Conn
	target       *net.UDPAddr
	lastUsed     time.Time
	countTraffic bool
}

func pruneSocksUDPFlows(flows map[string]*socksUDPFlow, now time.Time) {
	for key, flow := range flows {
		if now.Sub(flow.lastUsed) >= socksUDPFlowIdle {
			_ = flow.connection.Close()
			delete(flows, key)
		}
	}
}

func prepareSocksUDPFlowSlot(flows map[string]*socksUDPFlow, now time.Time) {
	pruneSocksUDPFlows(flows, now)
	if len(flows) < socksMaxUDPFlows {
		return
	}
	var oldestKey string
	var oldestTime time.Time
	for key, flow := range flows {
		if oldestKey == "" || flow.lastUsed.Before(oldestTime) {
			oldestKey, oldestTime = key, flow.lastUsed
		}
	}
	_ = flows[oldestKey].connection.Close()
	delete(flows, oldestKey)
}

type socksUDPFlows struct {
	mu        sync.Mutex
	workers   sync.WaitGroup
	ctx       context.Context
	server    *socks5Server
	relay     *net.UDPConn
	client    *net.UDPAddr
	flows     map[string]*socksUDPFlow
	pending   map[string][][]byte
	lastReply time.Time
}

func (a *socksUDPFlows) sweep(now time.Time) time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	pruneSocksUDPFlows(a.flows, now)
	return a.lastReply
}

func (a *socksUDPFlows) close() {
	a.mu.Lock()
	for _, flow := range a.flows {
		_ = flow.connection.Close()
	}
	clear(a.flows)
	clear(a.pending)
	a.mu.Unlock()
	a.workers.Wait()
}

func (a *socksUDPFlows) forward(target socksRequest, payload []byte) {
	key := net.JoinHostPort(strings.ToLower(target.host), strconv.Itoa(int(target.port)))
	a.mu.Lock()
	if flow := a.flows[key]; flow != nil {
		flow.lastUsed = time.Now()
		a.mu.Unlock()
		a.send(flow, payload)
		return
	}
	if _, err := netip.ParseAddr(target.host); err == nil {
		a.mu.Unlock()
		a.open(key, target, payload, false)
		return
	}
	if packets, exists := a.pending[key]; exists {
		if len(packets) < socksMaxUDPPending {
			a.pending[key] = append(packets, payload)
		}
		a.mu.Unlock()
		return
	}
	if len(a.pending) >= socksMaxUDPLookups {
		a.mu.Unlock()
		return
	}
	a.pending[key] = [][]byte{payload}
	a.workers.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.workers.Done()
		a.open(key, target, nil, true)
	}()
}

func (a *socksUDPFlows) open(key string, target socksRequest, payload []byte, pending bool) {
	ctx, cancel := context.WithTimeout(a.ctx, socksUDPOpenTimeout)
	defer cancel()
	var flow *socksUDPFlow
	if address, err := a.server.resolveIPv4(ctx, target.host, target.port); err == nil {
		if remote, err := netip.ParseAddrPort(address); err == nil {
			if connection, err := a.server.dialer.DialContext(ctx, "udp4", address); err == nil {
				flow = &socksUDPFlow{connection: connection, target: net.UDPAddrFromAddrPort(remote), lastUsed: time.Now(),
					countTraffic: countsProxyAppTraffic(target.host, target.port)}
			}
		}
	}
	a.mu.Lock()
	packets := [][]byte{payload}
	if pending {
		packets = a.pending[key]
		delete(a.pending, key)
	}
	if flow == nil || a.ctx.Err() != nil {
		a.mu.Unlock()
		if flow != nil {
			_ = flow.connection.Close()
		}
		return
	}
	if len(a.flows) >= socksMaxUDPFlows {
		prepareSocksUDPFlowSlot(a.flows, time.Now())
	}
	a.flows[key] = flow
	a.workers.Add(1)
	a.mu.Unlock()
	go a.readReplies(key, flow)
	for _, packet := range packets {
		a.send(flow, packet)
	}
}

func (a *socksUDPFlows) send(flow *socksUDPFlow, packet []byte) {
	_ = flow.connection.SetWriteDeadline(time.Now().Add(socksUDPWriteTimeout))
	_, _ = flow.connection.Write(packet)
}

func (a *socksUDPFlows) readReplies(key string, flow *socksUDPFlow) {
	defer a.workers.Done()
	defer func() {
		a.mu.Lock()
		if a.flows[key] == flow {
			delete(a.flows, key)
		}
		a.mu.Unlock()
		_ = flow.connection.Close()
	}()
	buffer := make([]byte, socksMaxUDPDatagram)
	for {
		size, err := flow.connection.Read(buffer)
		if err != nil {
			return
		}
		packet, err := buildSocksUDPDatagram(flow.target, buffer[:size])
		if err == nil {
			a.mu.Lock()
			flow.lastUsed = time.Now()
			a.lastReply = flow.lastUsed
			a.mu.Unlock()
			if _, err := a.relay.WriteToUDP(packet, a.client); err == nil && flow.countTraffic && size > 0 {
				proxyAppBytes.Add(uint64(size))
			}
		}
	}
}
