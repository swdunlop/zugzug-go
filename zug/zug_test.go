package zug_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/swdunlop/zugzug-go/zug"
	"github.com/swdunlop/zugzug-go/zug/worker"
)

var (
	countErrA atomic.Int32
	countErrB atomic.Int32
	countVoidA atomic.Int32
	countVoidB atomic.Int32
)

func taskErrA() error { countErrA.Add(1); return nil }
func taskErrB() error { countErrB.Add(1); return nil }
func taskVoidA()      { countVoidA.Add(1) }
func taskVoidB()      { countVoidB.Add(1) }

func TestRunDistinctNoContextFuncs(t *testing.T) {
	countErrA.Store(0)
	countErrB.Store(0)
	countVoidA.Store(0)
	countVoidB.Store(0)

	ctx := worker.With(context.Background(), worker.EmptyState())
	if err := zug.Run(ctx, taskErrA, taskErrB, taskErrA, taskVoidA, taskVoidB, taskVoidA); err != nil {
		t.Fatalf("zug.Run failed: %v", err)
	}
	if got := countErrA.Load(); got != 1 {
		t.Errorf("taskErrA ran %d times, want 1", got)
	}
	if got := countErrB.Load(); got != 1 {
		t.Errorf("taskErrB ran %d times, want 1", got)
	}
	if got := countVoidA.Load(); got != 1 {
		t.Errorf("taskVoidA ran %d times, want 1", got)
	}
	if got := countVoidB.Load(); got != 1 {
		t.Errorf("taskVoidB ran %d times, want 1", got)
	}
}

func TestRunStopsOnFirstErrorAndUnwraps(t *testing.T) {
	sentinel := errors.New("first failed")
	secondRan := false

	first := func(context.Context) error { return sentinel }
	second := func(context.Context) error { secondRan = true; return nil }

	ctx := worker.With(context.Background(), worker.EmptyState())
	err := zug.Run(ctx, first, second)
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected errors.Is(err, sentinel), got %v", err)
	}
	if secondRan {
		t.Fatal("expected second task not to run after first failed")
	}
}

func TestStartParallelAggregatesErrors(t *testing.T) {
	errA := errors.New("fail A")
	errB := errors.New("fail B")
	var finished atomic.Int32

	taskA := zug.New(func(context.Context) error { finished.Add(1); return errA })
	taskB := zug.New(func(context.Context) error { finished.Add(1); return errB })
	taskC := zug.New(func(context.Context) error { finished.Add(1); return nil })

	ctx := worker.With(context.Background(), worker.EmptyState())
	err := zug.Start(ctx, taskA, taskB, taskC)
	if finished.Load() != 3 {
		t.Fatalf("expected all 3 tasks to finish, got %d", finished.Load())
	}
	if !errors.Is(err, errA) || !errors.Is(err, errB) {
		t.Fatalf("expected aggregated error to match errA and errB, got %v", err)
	}
	var errs zug.Errors
	if !errors.As(err, &errs) || len(errs) != 2 {
		t.Fatalf("expected zug.Errors of length 2, got %#v", err)
	}
}

func TestToTaskInvalidInputs(t *testing.T) {
	ctx := worker.With(context.Background(), worker.EmptyState())
	var nilFn func()

	for _, bad := range []any{nil, nilFn, 123, func(int) {}} {
		if err := zug.Run(ctx, bad); err == nil {
			t.Errorf("expected error for invalid task %#v, got nil", bad)
		}
	}
}

func TestPanicRecovery(t *testing.T) {
	ctx := worker.With(context.Background(), worker.EmptyState())
	panicker := zug.Alias("panicker", zug.New(func(context.Context) error {
		panic("kaboom")
	}))

	err := zug.Run(ctx, panicker)
	var taskErr zug.Error
	if !errors.As(err, &taskErr) {
		t.Fatalf("expected zug.Error, got %T (%v)", err, err)
	}
	if taskErr.Task != "panicker" {
		t.Errorf("expected task name panicker, got %q", taskErr.Task)
	}
	if len(taskErr.Stack) == 0 {
		t.Error("expected captured stack frames on panic")
	}

	// Retrying a panicked wrapTask must not falsely return nil.
	if err2 := zug.Run(ctx, panicker); err2 == nil {
		t.Fatal("expected non-nil error on retry of panicked wrapTask")
	}

	// Retrying a panicked worker-backed function task must also not falsely return nil.
	panickingFn := func(context.Context) error { panic("fn-kaboom") }
	if err1 := zug.Run(ctx, panickingFn); err1 == nil {
		t.Fatal("expected panic error on first fn call")
	}
	if err2 := zug.Run(ctx, panickingFn); err2 == nil {
		t.Fatal("expected non-nil error on retry of panicked fn task")
	}
}

type unnamedTask struct{ err error }

func (u unnamedTask) RunTask(context.Context) error { return u.err }

func TestUnnamedTaskErrorFormatting(t *testing.T) {
	err := zug.Run(context.Background(), unnamedTask{err: errors.New("boom")})
	if err == nil || err.Error() != "boom" {
		t.Fatalf("expected %q for unnamed task error, got %v", "boom", err)
	}
}

func TestWithLocalState(t *testing.T) {
	var parentCount, childCount atomic.Int32
	parentFn := func(context.Context) error { parentCount.Add(1); return nil }
	childFn := func(context.Context) error { childCount.Add(1); return nil }

	parent := worker.With(context.Background(), worker.EmptyState())
	if err := zug.Run(parent, parentFn); err != nil {
		t.Fatal(err)
	}

	child := zug.WithLocalState(parent)
	if err := zug.Run(child, parentFn, childFn); err != nil {
		t.Fatal(err)
	}
	if parentCount.Load() != 1 {
		t.Fatalf("expected parentFn to stay deduplicated in child, ran %d times", parentCount.Load())
	}
	if childCount.Load() != 1 {
		t.Fatalf("expected childFn to run once in child, ran %d times", childCount.Load())
	}

	// childFn must not have leaked back to parent.
	if err := zug.Run(parent, childFn); err != nil {
		t.Fatal(err)
	}
	if childCount.Load() != 2 {
		t.Fatalf("expected childFn to run again in parent, ran %d times", childCount.Load())
	}
}

func TestWithEmptyState(t *testing.T) {
	var runs atomic.Int32
	fn := func(context.Context) error { runs.Add(1); return nil }

	parent := zug.WithEmptyState(context.Background())
	if err := zug.Run(parent, fn, fn); err != nil {
		t.Fatal(err)
	}
	if runs.Load() != 1 {
		t.Fatalf("expected 1 run in parent, got %d", runs.Load())
	}

	fresh := zug.WithEmptyState(parent)
	if err := zug.Run(fresh, fn); err != nil {
		t.Fatal(err)
	}
	if runs.Load() != 2 {
		t.Fatalf("expected 2 runs after WithEmptyState, got %d", runs.Load())
	}
}
