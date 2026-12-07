---
type: Architecture
title: "Package Architecture"
description: "Package boundaries, acyclic dependency layering, and context-carrier conventions across zugzug-go's six packages."
tags: [architecture, packages, boundaries]
generated: {by: "antigravity/gemini-4", at: "2026-12-07T00:43:02Z"}
verified:
  - {by: "human:swdunlop", at: "2026-12-07T00:12:13Z"}
  - {by: "human:swdunlop", at: "2026-12-07T00:45:09Z"}
---
# Package Layout

`zugzug-go` is split into six small packages so callers can adopt the full CLI/REPL harness or only the task and console primitives underneath.

| Package | Role | Direct internal imports |
| --- | --- | --- |
| `zugzug` (root) | Subcommand dispatch, env `Settings`, help output, `Verbosity`, `Main`/`New` entry points | `zug`, `zug/console`, `zug/parser`, `zug/worker` |
| `zug` | Serial (`Run`) and parallel (`Start`) task execution, `Task`/`NamedTask`, `Error`/`Errors`, panic recovery | `zug/worker` |
| `zug/worker` | Context-scoped memoization table for once-by-default function tasks | none |
| `zug/parser` | Declarative `spf13/pflag` wrapper, `Arg`/`Example` help metadata, `Custom()` pass-through | none (`spf13/pflag` only) |
| `zug/console` | Context-carried `stdout`/`stderr`/`stdin`/`dir`/`env`, verbosity, `os/exec` helpers, POSIX formatting | `zug`, `zug/console/indent` |
| `zug/console/indent` | Concurrency-safe line-prefixing `io.Writer` | none |

# Dependency Direction

Dependencies form a strict DAG with `zugzug` at the top and zero external dependencies outside `zug/parser`:

- `zug/console` imports `zug` only for `console.Do`, which wraps `console.Run` as a `zug.NamedTask`.
- `zug` imports neither `zug/console` nor `zug/parser`, keeping the core task engine independent of CLI concerns.
- `zug/parser` depends only on `github.com/spf13/pflag` and the standard library; it does not import `zug` or `zugzug` (sharing behavior through small interfaces such as `Helper` and `BoolFlagger`).

# Context-Carrier Pattern

Runtime configuration flows downward through `context.Context` using unexported struct keys:

- `zug/console` carries I/O writers/readers, working directory, environment, and verbosity via `console.With` / `console.From`.
- `zug/worker` carries task-execution state via `worker.With`.
- `zug/parser` attaches remaining positional arguments to the task context via `parser.Args(ctx)`.
- `zugzug` passes a signal-notified context in `Main`, applies per-task `console` options via context hooks, and reads `Settings` from `console.From(ctx).Env()` rather than directly from `os.Getenv`.

# Subsystem Concepts

- [Task Execution and State Isolation](task-execution.md)
- [CLI and REPL Command Dispatch](command-dispatch.md)
- [Declarative Flag and Argument Parsing](flag-parsing.md)
- [Context-Scoped Console and Command Tracing](console-and-tracing.md)
- [Design Principles](../principles/design-principles.md)
