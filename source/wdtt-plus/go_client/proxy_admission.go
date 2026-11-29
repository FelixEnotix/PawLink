package main

import (
	"context"
	"runtime/metrics"
	"sync"
	"time"
)

const (
	proxyMemoryAllowance  = 128 << 20
	proxySocketReserve    = 64 << 10
	proxyPressureInterval = 100 * time.Millisecond
)

// One admission counter is shared by all listeners of a tunnel. At pressure,
// each listener waits with at most one accepted socket; the OS owns the backlog.
type proxyAdmission struct {
	mu              sync.Mutex
	active          uint64
	changed         chan struct{}
	memoryAvailable func() uint64
}

func newProxyAdmission() *proxyAdmission {
	samples := []metrics.Sample{
		{Name: "/memory/classes/total:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
		{Name: "/gc/gomemlimit:bytes"},
	}
	usage := func() uint64 {
		metrics.Read(samples)
		total := samples[0].Value.Uint64()
		reusable := samples[1].Value.Uint64() + samples[2].Value.Uint64()
		return total - min(total, reusable)
	}
	budget := usage() + proxyMemoryAllowance
	var available uint64
	var sampledAt time.Time
	return &proxyAdmission{memoryAvailable: func() uint64 {
		if time.Since(sampledAt) >= proxyPressureInterval {
			used := usage()
			limit := min(budget, samples[3].Value.Uint64())
			available = limit - min(limit, used)
			sampledAt = time.Now()
		}
		return available
	}}
}

func (admission *proxyAdmission) acquire(ctx context.Context) bool {
	for ctx.Err() == nil {
		admission.mu.Lock()
		// Socket state also consumes resources outside the Go heap. Keep one
		// slot for recovery probes even when the runtime reports no headroom.
		if admission.active == 0 || admission.active < admission.memoryAvailable()/proxySocketReserve {
			admission.active++
			admission.mu.Unlock()
			return true
		}
		if admission.changed == nil {
			admission.changed = make(chan struct{})
		}
		changed := admission.changed
		admission.mu.Unlock()

		timer := time.NewTimer(proxyPressureInterval)
		select {
		case <-changed:
		case <-timer.C:
		case <-ctx.Done():
		}
		timer.Stop()
	}
	return false
}

func (admission *proxyAdmission) release() {
	admission.mu.Lock()
	defer admission.mu.Unlock()
	admission.active--
	if admission.changed != nil {
		close(admission.changed)
		admission.changed = nil
	}
}
