---
type: Architecture
title: "Task Execution and State Isolation"
description: "How zug and zug/worker run tasks serially or in parallel, deduplicate executions, aggregate errors, and recover panics."
tags: [architecture, tasks, concurrency, errors]
generated: {by: "antigravity/gemini-4", at: "2026-12-07T01:35:41Z"}
verified:
  - {by: "human:swdunlop", at: "2026-12-07T00:12:13Z"}
  - {by: "human:swdunlop", at: "2026-12-07T00:35:18Z"}
  - {by: "human:swdunlop", at: "2026-12-07T00:45:09Z"}
  - {by: "human:swdunlop", at: "2026-12-07T01:49:08Z"}
---
# Task Abstraction

A task is anything implementing `zug.Task` (`RunTask(context.Context) error`), optionally implementing `zug.NamedTask` (`TaskName() string`) so errors identify which task failed.

To keep task definitions lightweight, `zug.Run` and `zug.Start` accept `...any` and adapt three plain Go function signatures via reflection:

- `func(context.Context) error`
- `func() error`
- `func()`

Task names for plain functions are derived from `runtime.FuncForPC` with Go's `-fm` method-value suffix stripped. `zug.Alias(name, task)` overrides the name without wrapping the underlying execution logic.

# Serial vs. Parallel Semantics

- **`zug.Run(ctx, tasks...)`** executes tasks sequentially and returns on the first error.
- **`zug.Start(ctx, tasks...)`** launches all tasks concurrently in separate goroutines, waits for every task to finish via `sync.WaitGroup`, and returns a `zug.Errors` slice containing every non-nil failure (or `nil` if all succeeded).

`Start` intentionally does not cancel sibling tasks when one fails. Waiting for every launched task to complete avoids leaving partial background side effects running after control returns to an embedding host.

# Once-by-Default Memoization

Tasks are expected to either be idempotent or execute at most once. `zugzug-go` uses two distinct deduplication mechanisms depending on how a task is constructed:

1. **Function tasks (`fnTask`)**: plain functions passed directly to `zug.Run` or `zug.Start` delegate to `worker.Run(ctx, uint(t.pc), t.fn)` so adapted `func() error` and `func()` wrappers keep distinct keys per original function. `zug/worker` keys results by `(id, funcPC)` inside a mutex-guarded map of `sync.Once` entries, defaulting to a package-level `globalWorker`.
2. **Wrapped tasks (`zug.New`)**: `zug.New(fn)` returns a `*wrapTask` holding its own embedded `sync.Once` and cached `err`. Its memoization is bound to that `wrapTask` instance rather than to `zug/worker`'s context table.

`zug/worker` defines two context-scoping options for `fnTask` execution:

- `worker.EmptyState()` — creates a fresh state map so previously run tasks can run again (`zug.WithEmptyState(ctx)` is a convenience wrapper around this option).
- `worker.LocalState()` — clones entries from the parent worker so prior results are reused, while new executions do not leak back to the parent (`zug.WithLocalState(ctx)` is a convenience wrapper around this option).

# Panic Recovery and Error Attribution

Every task invocation runs inside `runTask`, which wraps failures in `zug.Error{Task, Err, Stack}`:

- Normal errors populate `Task` and `Err`.
- Panics are caught with `recover()`, converted to an `error`, and annotated with up to 64 stack frames via `runtime.Callers`. Both `zug/worker` and `zug.New` record a panic error before letting the original panic propagate out of `sync.Once.Do`, so subsequent retries in the same worker or task instance return an error rather than `nil`.
- Setting `zug.Debug = true` re-panics after capturing the stack so debuggers and test runners can inspect the original panic directly.

`zug.Error` implements `Unwrap() error` and `zug.Errors` implements `Unwrap() []error` so `errors.Is` and `errors.As` traverse task error wrappers (including `zugzug.Exit`). `zug.Errors.Error()` returns `""` for zero errors, the single error's message for one error, and `"<N> errors"` when multiple parallel tasks fail.

# Related Concepts

- [Package Architecture](package-boundaries.md)
- [CLI and REPL Command Dispatch](command-dispatch.md)
- [Design Principles](../principles/design-principles.md)
