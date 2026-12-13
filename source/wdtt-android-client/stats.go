package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

var globalActiveConnections atomic.Int32

var healthProbeHosts = strings.FieldsFunc(os.Getenv("WDTT_HEALTH_PROBE_HOSTS"), func(r rune) bool { return r == ',' })
var proxyAppBytes atomic.Uint64

func countsProxyAppTraffic(host string, port uint16) bool {
	if len(healthProbeHosts) == 0 || port == 53 {
		return false
	}
	host = strings.TrimSuffix(host, ".")
	for _, probe := range healthProbeHosts {
		if strings.EqualFold(host, probe) {
			return false
		}
	}
	return true
}

type proxyAppTrafficConn struct{ net.Conn }

func (c proxyAppTrafficConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if n > 0 {
		proxyAppBytes.Add(uint64(n))
	}
	return n, err
}

func (c proxyAppTrafficConn) CloseWrite() error { return closeProxyWrite(c.Conn) }

type Stats struct {
	ActiveConnections atomic.Int32
	TotalBytesUp      atomic.Int64
	TotalBytesDown    atomic.Int64
}

func NewStats() *Stats {
	return &Stats{}
}

func (s *Stats) RunLoop(shutdown <-chan struct{}) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	var trafficTicks <-chan time.Time
	var reported uint64
	if len(healthProbeHosts) > 0 {
		trafficTicker := time.NewTicker(time.Second)
		defer trafficTicker.Stop()
		trafficTicks = trafficTicker.C
		fmt.Println("WDTT_APP_TRAFFIC|0")
	}

	for {
		select {
		case <-shutdown:
			return
		case <-trafficTicks:
			if current := proxyAppBytes.Load(); current != reported {
				fmt.Printf("WDTT_APP_TRAFFIC|%d\n", current)
				reported = current
			}
		case <-ticker.C:
			active := s.ActiveConnections.Load()
			up := s.TotalBytesUp.Load()
			down := s.TotalBytesDown.Load()
			upMB := float64(up) / (1024.0 * 1024.0)
			downMB := float64(down) / (1024.0 * 1024.0)

			log.Printf("[СТАТИСТИКА] Активных: %d | ↓%.2f МБ / ↑%.2f МБ", active, downMB, upMB)
		}
	}
}
