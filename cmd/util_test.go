package cmd

import (
	"sync"
	"testing"
	"time"
)

func TestMapConcurrent(t *testing.T) {
	const limit = 3
	items := make([]int, 20)
	for i := range items {
		items[i] = i
	}

	var mu sync.Mutex
	running, peak := 0, 0
	progressCount := 0 // unsynchronized: calls to progress must not overlap

	results := mapConcurrent(limit, items, func(n int) int {
		mu.Lock()
		running++
		peak = max(peak, running)
		mu.Unlock()

		time.Sleep(time.Millisecond)

		mu.Lock()
		running--
		mu.Unlock()
		return n * n
	}, func() { progressCount++ })

	if len(results) != len(items) {
		t.Fatalf("expected %d results, got %d", len(items), len(results))
	}
	for i, got := range results {
		if got != i*i {
			t.Errorf("result %d: expected %d, got %d", i, i*i, got)
		}
	}
	if progressCount != len(items) {
		t.Errorf("expected progress count %d, got %d", len(items), progressCount)
	}
	if peak > limit {
		t.Errorf("expected at most %d concurrent calls, got %d", limit, peak)
	}
}

func TestMapConcurrentEmpty(t *testing.T) {
	results := mapConcurrent(3, nil, func(n int) int { return n }, func() {
		t.Error("progress called with no items")
	})
	if len(results) != 0 {
		t.Errorf("expected no results, got %v", results)
	}
}
