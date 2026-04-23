package worker

import (
	"math"
	"testing"
	"time"
)

func TestRetryDelay(t *testing.T) {
	tests := []struct {
		attempt int
		wantMin time.Duration
		wantMax time.Duration
	}{
		{1, 29 * time.Second, 31 * time.Second},
		{2, 59 * time.Second, 61 * time.Second},
		{3, 119 * time.Second, 121 * time.Second},
		{4, 239 * time.Second, 241 * time.Second},
		{5, 479 * time.Second, 481 * time.Second},
		{20, maxDelay - time.Second, maxDelay + time.Second},
	}

	for _, tc := range tests {
		got := retryDelay(tc.attempt)
		if got < tc.wantMin || got > tc.wantMax {
			t.Errorf("retryDelay(%d) = %s, want [%s, %s]",
				tc.attempt, got, tc.wantMin, tc.wantMax)
		}
	}
}

func TestRetryDelayExponential(t *testing.T) {
	prev := retryDelay(1)
	for attempt := 2; attempt <= 6; attempt++ {
		curr := retryDelay(attempt)
		if curr > maxDelay {
			break
		}
		ratio := float64(curr) / float64(prev)
		if math.Abs(ratio-2.0) > 0.01 {
			t.Errorf("attempt %d: ratio to prev = %.3f, want ~2.0", attempt, ratio)
		}
		prev = curr
	}
}

func TestRetryDelayCap(t *testing.T) {
	for attempt := 10; attempt <= 20; attempt++ {
		d := retryDelay(attempt)
		if d > maxDelay {
			t.Errorf("retryDelay(%d) = %s exceeds maxDelay %s", attempt, d, maxDelay)
		}
	}
}
