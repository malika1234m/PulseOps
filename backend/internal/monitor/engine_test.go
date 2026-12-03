package monitor

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testStore struct{ recorded chan int64 }

func (s testStore) Due(context.Context, int) ([]Target, error) {
	// Return the same IDs even during an in-flight check to exercise admission control.
	return []Target{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}, nil
}
func (s testStore) Record(_ context.Context, target Target, _ Result) (bool, error) {
	s.recorded <- target.ID
	return true, nil
}
func (s testStore) Prune(context.Context, time.Time) error { return nil }

func TestEngineBoundsAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := testStore{recorded: make(chan int64, 16)}
	started := make(chan int64, 16)
	unblock := make(chan struct{})
	var current, peak atomic.Int32
	var repeated atomic.Bool
	var mu sync.Mutex
	inFlight := map[int64]bool{}
	e := Engine{Store: store, Workers: 2, Retention: time.Hour, Changed: func(int64) {}, Check: func(ctx context.Context, target Target) Result {
		mu.Lock()
		if inFlight[target.ID] {
			repeated.Store(true)
		}
		inFlight[target.ID] = true
		mu.Unlock()
		n := current.Add(1)
		for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
		}
		started <- target.ID
		select {
		case <-unblock:
		case <-ctx.Done():
		}
		current.Add(-1)
		mu.Lock()
		delete(inFlight, target.ID)
		mu.Unlock()
		return Result{Success: true}
	}}
	done := make(chan struct{})
	go func() { defer close(done); e.Run(ctx) }()
	for range 2 {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("worker did not start")
		}
	}
	select {
	case <-started:
		t.Fatal("worker budget exceeded")
	case <-time.After(1150 * time.Millisecond):
	}
	close(unblock)
	completed := map[int64]bool{}
	deadline := time.After(5 * time.Second)
	for len(completed) < 4 {
		select {
		case id := <-store.recorded:
			completed[id] = true
		case <-deadline:
			t.Fatal("checks did not complete")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("engine did not exit")
	}
	if peak.Load() != 2 || repeated.Load() {
		t.Fatalf("peak=%d, overlap=%t", peak.Load(), repeated.Load())
	}
}

func BenchmarkHTTPChecks(b *testing.B) {
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(10 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer endpoint.Close()
	check := func() {
		response, err := endpoint.Client().Get(endpoint.URL)
		if err != nil {
			b.Error(err)
			return
		}
		response.Body.Close()
	}
	for _, workers := range []int{1, 4} {
		b.Run(fmt.Sprintf("%d-workers", workers), func(b *testing.B) {
			for range b.N {
				if workers == 1 {
					for range 16 {
						check()
					}
					continue
				}
				jobs := make(chan struct{}, 16)
				var pool sync.WaitGroup
				for range workers {
					pool.Go(func() {
						for range jobs {
							check()
						}
					})
				}
				for range 16 {
					jobs <- struct{}{}
				}
				close(jobs)
				pool.Wait()
			}
		})
	}
}
