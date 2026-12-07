# zugzug-go

[![Go Reference](https://pkg.go.dev/badge/github.com/swdunlop/zugzug-go.svg)](https://pkg.go.dev/github.com/swdunlop/zugzug-go)

`zugzug-go` is an embeddable Go task runner and lightweight CLI/REPL command framework. It pairs serial and parallel task composition with zero-ceremony subcommands, flag parsing, environment-backed settings, and context-scoped command execution.

## Why zugzug-go Exists

Zugzug started as a response to needing flags in [Mage](https://magefile.org/) and wanting to spend less time waiting on code generation. Over time, it grew into a general-purpose toolkit for building CLIs, REPLs, and project automation in plain Go. It isn't meant as a competitor to Mage—it is a successor for my use cases, and there would be no Zug without the lessons learned from using Mage over the years.

The library is built around a handful of deliberate choices:

- **Plain Go over codegen and shell scripts.** There is no separate CLI binary, code generator, or magic build tag. `zugzug-go` is just a small set of ordinary Go packages you import and wire in `main()` (or embed inside a larger program).
- **Context-first and embeddable.** Standard I/O, working directory, environment variables, verbosity, and even task-deduplication state all flow through `context.Context`. Tasks don't rely on process globals, which makes them straightforward to test, redirect to buffers, or run inside a REPL or host application.
- **Flat, low-ceremony subcommand and REPL wiring.** Commands are declared as a plain `zugzug.Tasks` slice mapping Go functions to single- or multi-word subcommands, optional flag parsers, and environment `Settings`, with automatic `help` generation and `CommandName("")` for REPLs.
- **Predictable task composition and error handling.** `zug.Run` executes tasks serially and stops on the first failure; `zug.Start` runs them in parallel, waits for every task to finish, and returns all errors together instead of abruptly killing sibling tasks. Tasks run once by default (via `sync.Once`), and panics are recovered into errors with stack traces unless `zug.Debug` is enabled.
- **Built-in command tracing and verbosity.** `zug/console` wraps `os/exec` with POSIX-quoted command tracing (`>> ...`), indented stderr, and normal/verbose/quiet/silent modes—including buffering stderr so quiet commands only speak up when they fail.
- **Tiny dependency footprint.** Only the Go standard library plus [`github.com/spf13/pflag`](https://github.com/spf13/pflag).

## Packages

| Package | Purpose |
| --- | --- |
| `github.com/swdunlop/zugzug-go` (`zugzug`) | Binds tasks as CLI or REPL commands (`Main`, `New`, `Task`/`Tasks`, `Default`, `CommandName`, `Setting`/`Settings`, `Verbosity`, `Console`, `Exit`). |
| `github.com/swdunlop/zugzug-go/zug` | Core task runner: `Run` (serial), `Start` (parallel), `New`, `Alias`, `WithLocalState`, `WithEmptyState`, `Task`/`NamedTask`, `Error`/`Errors`, and `Debug`. |
| `github.com/swdunlop/zugzug-go/zug/worker` | Context-scoped task state tracking (`With`, `LocalState`, `EmptyState`) to isolate or re-run once-by-default tasks. |
| `github.com/swdunlop/zugzug-go/zug/parser` | Declarative `pflag`-backed flag parsing (`New`, `String`, `Int`, `Bool`, `Duration`, `Time`, `StringSlice`, `Var`, etc.), `Arg`/`Example` help metadata, and `Custom()` pass-through args. |
| `github.com/swdunlop/zugzug-go/zug/console` | Context-carried virtual console (`With`, `From`, `Print`/`Printf`, `Run`, `Eval`, `Do`, `Command`, `Tee*`, `Indent`, verbosity controls, and POSIX command formatting). |
| `github.com/swdunlop/zugzug-go/zug/console/indent` | Concurrency-safe `io.Writer` wrapper that prefixes each line with an indent. |

## Getting Started

```bash
go get github.com/swdunlop/zugzug-go
```

### Wiring a CLI

Declare tasks in a `zugzug.Tasks` table and hand control to `zugzug.Main`. When `Name` is omitted, the function name is automatically converted to kebab-case (e.g., `CheckAll` becomes `check-all`).

```go
package main

import (
	"context"
	"time"

	zugzug "github.com/swdunlop/zugzug-go"
	"github.com/swdunlop/zugzug-go/zug"
	"github.com/swdunlop/zugzug-go/zug/console"
	"github.com/swdunlop/zugzug-go/zug/parser"
)

var (
	addr    = ":8080"
	timeout = 5 * time.Second
)

func main() {
	zugzug.Main(
		zugzug.Verbosity(), // adds -v/--verbose, -q/--quiet, -s/--silent
		zugzug.Tasks{
			{Fn: Check, Use: "runs lint and tests in parallel"},
			{
				Name: "serve",
				Fn:   Serve,
				Use:  "starts the local server",
				Parser: parser.New(
					parser.Duration(&timeout, "timeout", "t", "request timeout"),
					parser.Arg("dir", "directory to serve", false),
					parser.Example("mytool serve -t 10s ./public", "serve ./public with a 10s timeout"),
				),
				Settings: zugzug.Settings{
					{Var: &addr, Name: "ADDR", Use: "listen address"},
				},
			},
			{Name: "exec", Fn: PassThrough, Use: "runs a raw command", Parser: parser.Custom()},
		},
	)
}

func Serve(ctx context.Context) error {
	args := parser.Args(ctx)
	return console.Printf(ctx, "serving on %s (timeout %s, args %v)\n", addr, timeout, args)
}

func PassThrough(ctx context.Context) error {
	args := parser.Args(ctx)
	if len(args) == 0 {
		return nil
	}
	return console.Run(ctx, args[0], args[1:]...)
}
```

### Composing Tasks and Running Commands

Tasks can be plain `func(context.Context) error`, `func() error`, `func()`, or anything implementing `zug.Task`. Use `zug.Run` for sequential steps and `zug.Start` for parallel work, with `console.With` to scope working directories, environment variables, or output streams.

```go
func Check(ctx context.Context) error {
	return zug.Start(ctx, RunTests, RunVet)
}

func RunTests(ctx context.Context) error {
	return console.Run(ctx, "go", "test", "./...")
}

func RunVet(ctx context.Context) error {
	subCtx := console.With(ctx, console.Env("CGO_ENABLED=0"))
	return console.Run(subCtx, "go", "vet", "./...")
}
```

### Embedding in a REPL or Host Application

Use `zugzug.New` instead of `zugzug.Main` when you want to drive command dispatch yourself—for example, inside a REPL, test suite, or host application. Pass `zugzug.CommandName("")` to omit the executable prefix from help text, `zugzug.Console(...)` (or `console.With` on the context) to route I/O, and `zug.WithEmptyState(ctx)` when commands should be re-runnable across turns:

```go
cli, err := zugzug.New(
	zugzug.CommandName(""),
	zugzug.Console(console.Stdout(&out), console.Stderr(&errOut)),
	zugzug.Tasks{
		{Name: "status", Fn: ShowStatus, Use: "shows current status"},
	},
)
if err != nil {
	return err
}

err = cli.Run(zug.WithEmptyState(ctx), args...)
```

See [./example/example.go](./example/example.go) for a complete runnable program.

## Key Behaviors to Know

- **Matching order:** Tasks are matched by longest word prefix (with ties broken by registration order), so multi-word commands like `build linux arm64` and `build linux` can be registered in any order without shadowing each other.
- **Task chaining vs. parsers:** When tasks do not have a parser, `zugzug` lets callers chain multiple tasks in a single invocation (`mytool build test`). Once a task has a parser—including when `zugzug.Verbosity()` is enabled, which attaches a parser to every task—that parser consumes the remaining arguments.
- **Settings and flag precedence:** When a variable is bound to both a `Setting` (environment variable) and a `Parser` flag, precedence is default < environment setting < explicit CLI flag, and `--help` still succeeds even if an environment variable is malformed.
- **Once-by-default execution:** Calling `zug.Run` or `zug.Start` with the same task function more than once in the same worker context only executes it the first time and returns the recorded error thereafter. Use `zug.WithEmptyState(ctx)` (or `worker.With(ctx, worker.EmptyState())`) to start with a clean slate, or `zug.WithLocalState(ctx)` to snapshot prior results without leaking new ones back to the parent context.
- **Console verbosity modes:**
  - *Normal (default):* prints `>> <command>` to stderr, buffers the command's stderr, and only flushes that stderr (indented) if the command returns an error.
  - *Verbose (`-v` / `console.Verbose()`):* prints `>> <command>` and streams indented stderr live.
  - *Quiet (`-q` / `console.Quiet()`):* prints neither the command nor its stderr unless the command fails.
  - *Silent (`-s` / `console.Silent()`):* suppresses command tracing and discards command stderr.
  - Note: command trace lines include novel variables added via `console.Env` / `console.FullEnv`; use `console.Silent()` (or `console.Quiet()` for non-failing commands) when passing secrets.
- **Clean exit codes:** Returning `zugzug.Exit(code)` from a task causes `zugzug.Main` to exit with `code` without printing an error banner.

## Status

`zugzug-go` is used regularly in both work and public projects with a stable `v1` API (Go 1.20+).

## License

`zugzug-go` is licensed under the BSD 3-Clause License. See [LICENSE](./LICENSE) for details.

## Contributing

Issues and pull requests are welcome.
