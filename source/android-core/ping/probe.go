package ping

import (
	"context"
	"sort"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/common/utils"
)

const (
	MinUsefulDelayMS = 5
	ProbeTimeout     = 8 * time.Second
	ProbeFastTimeout = 5 * time.Second
)

var URLTestTargets = []string{
	"https://www.gstatic.com/generate_204",
	"https://cp.cloudflare.com/generate_204",
	"https://connectivitycheck.gstatic.com/generate_204",
	"https://www.google.com/generate_204",
}

var noContent, _ = utils.NewUnsignedRanges[uint16]("204")
var okResponse, _ = utils.NewUnsignedRanges[uint16]("200")

const WireGuardFallbackTarget = "https://cp.cloudflare.com/"

func MeasureQuick(parent context.Context, tester URLTester, budget time.Duration) int {
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	targets := []string{"https://www.gstatic.com/generate_204", "https://cp.cloudflare.com/generate_204"}
	answers := make(chan int, len(targets))
	for _, target := range targets {
		go func(target string) {
			cold := false
			delay, err := tester.URLTest(adapter.WithColdOnlyFlag(ctx, &cold), target, noContent)
			value := -1
			if err == nil && !cold && int(delay) >= MinUsefulDelayMS && int(delay) < int(budget/time.Millisecond) {
				value = int(delay)
			}
			answers <- value
		}(target)
	}
	for range targets {
		select {
		case value := <-answers:
			if value >= 0 {
				return value
			}
		case <-ctx.Done():
			return -1
		}
	}
	return -1
}

type URLTester interface {
	URLTest(context.Context, string, utils.IntRanges[uint16]) (uint16, error)
}

func Measure(ctx context.Context, tester URLTester, wireGuardFallback bool) int {
	return measureTargets(ctx, tester, wireGuardFallback, len(URLTestTargets), false)
}

func MeasureSamples(ctx context.Context, tester URLTester, wireGuardFallback bool, samples int, fast bool) int {
	return measureTargets(ctx, tester, wireGuardFallback, samples, fast)
}

func measureTargets(ctx context.Context, tester URLTester, wireGuardFallback bool, samples int, fast bool) int {
	if samples < 1 {
		samples = 1
	}
	if samples > len(URLTestTargets) {
		samples = len(URLTestTargets)
	}
	timeout := ProbeTimeout
	if fast {
		timeout = ProbeFastTimeout
	}

	delays := make([]int, 0, samples)
	colds := make([]int, 0, samples)
	measure := func(target string) {
		cold := false
		probeCtx, cancel := context.WithTimeout(adapter.WithColdOnlyFlag(ctx, &cold), timeout)
		expected := noContent
		if target == WireGuardFallbackTarget {
			expected = okResponse
		}
		delay, err := tester.URLTest(probeCtx, target, expected)
		cancel()
		if err != nil || !usableDelay(int(delay), timeout) {
			return
		}
		if cold {
			colds = append(colds, int(delay))
		} else {
			delays = append(delays, int(delay))
		}
	}
	for index := 0; index < samples; index++ {
		if ctx.Err() != nil {
			return -1
		}
		measure(URLTestTargets[index])
	}

	if len(delays) == 0 && len(colds) == 0 && !wireGuardFallback && samples < len(URLTestTargets) && ctx.Err() == nil {
		type answer struct {
			delay int
			cold  bool
			ok    bool
		}
		rest := URLTestTargets[samples:]
		altCtx, stop := context.WithCancel(ctx)
		answers := make(chan answer, len(rest))
		for _, target := range rest {
			go func(target string) {
				cold := false
				probeCtx, cancel := context.WithTimeout(adapter.WithColdOnlyFlag(altCtx, &cold), timeout)
				delay, err := tester.URLTest(probeCtx, target, noContent)
				cancel()
				answers <- answer{int(delay), cold, err == nil && usableDelay(int(delay), timeout)}
			}(target)
		}
		for range rest {
			select {
			case a := <-answers:
				if !a.ok {
					continue
				}
				if a.cold {
					colds = append(colds, a.delay)
					continue
				}
				delays = append(delays, a.delay)
			case <-ctx.Done():
				stop()
				return -1
			}
			break
		}
		stop()
	}

	if len(delays) == 0 && len(colds) > 0 && ctx.Err() == nil {
		measure(URLTestTargets[0])
	}
	if len(delays) == 0 && len(colds) == 0 && wireGuardFallback && ctx.Err() == nil {
		measure(WireGuardFallbackTarget)
	}

	if len(delays) == 0 {
		return -1
	}
	sort.Ints(delays)
	return delays[len(delays)/2]
}

func usableDelay(delay int, timeout time.Duration) bool {
	return delay >= MinUsefulDelayMS && delay < int(timeout/time.Millisecond)-250
}
