package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCachedAvailabilityProbeCachesAndRespectsTTLs(t *testing.T) {
	t.Parallel()

	current := time.Unix(1_000, 0)
	now := func() time.Time { return current }
	var calls atomic.Int32
	nextResult := true

	probe := newCachedAvailabilityProbe(
		30*time.Second,
		5*time.Second,
		now,
		func() bool {
			calls.Add(1)
			return nextResult
		},
	)

	if !probe() {
		t.Fatal("first probe = false, want true")
	}
	if !probe() {
		t.Fatal("cached probe = false, want true")
	}
	if calls.Load() != 1 {
		t.Fatalf("probe calls within ready TTL = %d, want 1", calls.Load())
	}

	current = current.Add(31 * time.Second)
	nextResult = false
	if probe() {
		t.Fatal("probe after ready TTL = true, want false")
	}
	if calls.Load() != 2 {
		t.Fatalf("probe calls after ready TTL = %d, want 2", calls.Load())
	}

	current = current.Add(3 * time.Second)
	if probe() {
		t.Fatal("cached unavailable probe = true, want false")
	}
	if calls.Load() != 2 {
		t.Fatalf("probe calls within unavailable TTL = %d, want 2", calls.Load())
	}

	current = current.Add(3 * time.Second)
	nextResult = true
	if !probe() {
		t.Fatal("probe after unavailable TTL = false, want true")
	}
	if calls.Load() != 3 {
		t.Fatalf("probe calls after unavailable TTL = %d, want 3", calls.Load())
	}
}

func TestCachedAvailabilityProbeDeduplicatesConcurrentCalls(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32

	probe := newCachedAvailabilityProbe(
		time.Minute,
		time.Second,
		time.Now,
		func() bool {
			if calls.Add(1) == 1 {
				close(started)
				<-release
			}
			return true
		},
	)

	var wg sync.WaitGroup
	results := make([]bool, 4)
	for index := range results {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			results[slot] = probe()
		}(index)
	}
	<-started
	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("concurrent probe calls = %d, want 1", calls.Load())
	}
	for index, got := range results {
		if !got {
			t.Fatalf("results[%d] = false, want true", index)
		}
	}
}
