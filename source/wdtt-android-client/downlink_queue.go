package main

import (
	"encoding/binary"
	"slices"
	"time"
)

// Only the dispatcher writer owns these buffers. WireGuard still authenticates
// every datagram, including late arrivals and duplicates, after this step.
const (
	downlinkWindow = 512
	downlinkWait   = 24 * time.Millisecond
)

type downlinkQueue struct {
	initialized bool
	key         uint32
	next        uint64
	pending     map[uint64][]byte
	deadline    time.Time
}

func (q *downlinkQueue) flush(send func([]byte)) {
	if len(q.pending) == 0 {
		return
	}
	keys := make([]uint64, 0, len(q.pending))
	for n := range q.pending {
		keys = append(keys, n)
	}
	slices.Sort(keys)
	for _, n := range keys {
		send(q.pending[n])
		q.next = n + 1
	}
	clear(q.pending)
	q.deadline = time.Time{}
}

func (q *downlinkQueue) push(pkt []byte, now time.Time, send func([]byte)) {
	if len(pkt) < wireGuardEmptyDataSize || binary.LittleEndian.Uint32(pkt) != wireGuardTransportDataType {
		send(pkt)
		return
	}
	key := binary.LittleEndian.Uint32(pkt[4:])
	n := binary.LittleEndian.Uint64(pkt[8:])
	if !q.initialized || key != q.key {
		q.flush(send)
		q.initialized = true
		q.key = key
		q.next = n
	}
	if !q.deadline.IsZero() && !now.Before(q.deadline) {
		q.flush(send)
	}
	if n < q.next || q.pending[n] != nil {
		send(pkt)
		return
	}
	// Do not start a wait for a short interactive packet or a keepalive.
	if n-q.next > downlinkWindow || (n > q.next && len(q.pending) == 0 && len(pkt) < 1000) {
		q.flush(send)
		q.next = n
	}
	if n > q.next {
		if q.pending == nil {
			q.pending = make(map[uint64][]byte)
		}
		// Never move the deadline forward on a continuous stream with a lost packet.
		if len(q.pending) == 0 {
			q.deadline = now.Add(downlinkWait)
		}
		q.pending[n] = pkt
		return
	}
	for pkt != nil {
		send(pkt)
		q.next++
		pkt = q.pending[q.next]
		if pkt != nil {
			delete(q.pending, q.next)
		}
	}
	if len(q.pending) == 0 {
		q.deadline = time.Time{}
	}
}
