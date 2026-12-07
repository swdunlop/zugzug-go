package worker_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/swdunlop/zugzug-go/zug/worker"
)

func TestWorkerEmptyState(t *testing.T) {
	var runs atomic.Int32
	fn := func(context.Context) error {
		runs.Add(1)
		return nil
	}

	ctx1 := worker.With(context.Background(), worker.EmptyState())
	if err := worker.Run(ctx1, 1, fn); err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	if err := worker.Run(ctx1, 1, fn); err != nil {
		t.Fatalf("second run in same context failed: %v", err)
	}
	if got := runs.Load(); got != 1 {
		t.Fatalf("expected 1 execution in same worker context, got %d", got)
	}

	ctx2 := worker.With(ctx1, worker.EmptyState())
	if err := worker.Run(ctx2, 1, fn); err != nil {
		t.Fatalf("run in empty state context failed: %v", err)
	}
	if got := runs.Load(); got != 2 {
		t.Fatalf("expected 2 executions after EmptyState, got %d", got)
	}
}

func TestWorkerLocalState(t *testing.T) {
	var parentRuns, childRuns atomic.Int32
	parentFn := func(context.Context) error {
		parentRuns.Add(1)
		return nil
	}
	childFn := func(context.Context) error {
		childRuns.Add(1)
		return nil
	}

	parentCtx := worker.With(context.Background(), worker.EmptyState())
	if err := worker.Run(parentCtx, 1, parentFn); err != nil {
		t.Fatalf("parent run failed: %v", err)
	}

	childCtx := worker.With(parentCtx, worker.LocalState())
	// Task already run in parent must not run again in child.
	if err := worker.Run(childCtx, 1, parentFn); err != nil {
		t.Fatalf("parentFn in child failed: %v", err)
	}
	if got := parentRuns.Load(); got != 1 {
		t.Fatalf("expected parentFn to run once, got %d", got)
	}

	// Task run in child must not leak back to parent.
	if err := worker.Run(childCtx, 2, childFn); err != nil {
		t.Fatalf("childFn in child failed: %v", err)
	}
	if err := worker.Run(parentCtx, 2, childFn); err != nil {
		t.Fatalf("childFn in parent failed: %v", err)
	}
	if got := childRuns.Load(); got != 2 {
		t.Fatalf("expected childFn to run once in child and once in parent, got %d", got)
	}
}

func TestWorkerConcurrentDeduplication(t *testing.T) {
	sentinel := errors.New("boom")
	var runs atomic.Int32
	fn := func(context.Context) error {
		runs.Add(1)
		return sentinel
	}

	ctx := worker.With(context.Background(), worker.EmptyState())
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := worker.Run(ctx, 42, fn); !errors.Is(err, sentinel) {
				t.Errorf("expected sentinel error, got %v", err)
			}
		}()
	}
	wg.Wait()

	if got := runs.Load(); got != 1 {
		t.Fatalf("expected exactly 1 execution under concurrency, got %d", got)
	}
}
