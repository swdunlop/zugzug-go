---
type: Architecture
title: "CLI and REPL Command Dispatch"
description: "How the root zugzug package maps tasks to subcommands, resolves environment settings, parses flags, formats help, and supports REPL embedding."
tags: [architecture, cli, repl, settings, dispatch]
generated: {by: "antigravity/gemini-4", at: "2026-12-07T01:46:34Z"}
verified:
  - {by: "human:swdunlop", at: "2026-12-07T00:12:13Z"}
  - {by: "human:swdunlop", at: "2026-12-07T00:35:18Z"}
  - {by: "human:swdunlop", at: "2026-12-07T00:45:09Z"}
  - {by: "human:swdunlop", at: "2026-12-07T01:49:08Z"}
---
# Entry Points: `Main` vs. `New`

The root `zugzug` package exposes two ways to run a command table:

- **`zugzug.Main(options...)`** installs an `os.Interrupt` signal context, builds a configuration via `New`, runs `os.Args[1:]`, and exits the process. Returning a `zugzug.Exit(code)` error exits with `code` silently; any other non-nil error prints `!! <err>` and exits with status `1`.
- **`zugzug.New(options...)`** returns a `zugzug.Interface` (`Run(ctx, args...) error`) with no process-global side effects, allowing callers to embed dispatch inside a REPL, test harness, or larger application.

Every configuration automatically registers a built-in `help` task and sets the default task (when `args` is empty) to `"help"`, overridable via `zugzug.Default(name)`.

# Task Registration and Matching

Tasks are registered via `zugzug.Tasks` (`[]zugzug.Task`):

- **Name derivation and worker routing:** If `Name` is non-empty, it is tokenized on whitespace (`\s+`) to support multi-word commands (e.g., `list go sources`). If `Name` is empty, the function name is extracted via `runtime.FuncForPC`, stripped of package prefix and `-fm` suffix, and converted to kebab-case (`ListGoSources` → `list-go-sources`). Missing functions or empty derived names return an error from `New`. Bound tasks dispatch through `zug/worker` keyed by per-task ID and function PC (so closure-factory tasks with the same PC do not collide), deduplicating repeated runs within a worker context while re-executing cleanly across REPL turns when given `zug.WithEmptyState(ctx)`.
- **Context hooks captured at bind time:** `zugzug.Console(...)` appends context hooks to `cfg.with`. Each `boundTask` copies the current `cfg.with` slice when bound (and `help` receives the final `cfg.with` slice), so option order relative to `zugzug.Tasks` determines which console options apply to which tasks. `zugzug.Verbosity()` applies globally after all options are registered, regardless of option order.
- **Longest-prefix lookup:** `cfg.match(args...)` scans registered tasks and returns the longest matching word prefix (breaking ties by registration order), so registration order between shorter and longer multi-word commands does not shadow more specific commands. Topic help (`help <topic>`) requires an exact command-name match.

# Two-Phase Dispatch and Chaining

`config.Run(ctx, args...)` separates argument planning from task execution:

1. **Plan loop:** While `args` is non-empty, `Run` matches the leading command, strips the matched command words, applies `task.with`, runs its `Parser` (if any), applies `postWith`, checks for trailing `-h`/`--help`, and applies its `Settings` from `console.From(taskCtx).Env()` (after help checks so invalid environment variables do not block `--help`), appending a `{ctx, task}` job.
   - Leading `-h` / `--help` on the command line is rewritten to `help` without mutating the caller's argument slice.
   - Trailing `-h` / `--help` after a parserless task stops planning and prints topic help immediately.
   - If a task has a `Parser`, `Parse` receives the full command name and all remaining arguments, and consumes the rest of `args` (`args = nil`). Returning `(nil, nil)` from `Parse` triggers topic help.
   - When a task has both `Settings` and a `zug/parser` `Parser`, explicit CLI flags are overlaid back on top of `Settings.Apply` so precedence is always default < environment setting < explicit CLI flag.
   - If `cfg.parserHooks` is non-empty (such as when `zugzug.Verbosity()` is enabled), `New` attaches `parser.New()` to parserless tasks and runs each hook once per distinct parser so global flags appear in both parsing and `help <topic>`—which also means those tasks consume remaining arguments instead of chaining.
   - Without a parser or parser hooks, remaining `args` continue through the plan loop, allowing multiple tasks to be chained in one invocation.
2. **Execution loop:** Every planned job runs sequentially via `zug.Run(job.ctx, job.task)`, stopping at the first error.

# Environment Settings

`zugzug.Settings` (`[]zugzug.Setting`) binds environment variable names to Go variable pointers (`*string` assigned directly, `*time.Duration` parsed via `time.ParseDuration`, `encoding.TextUnmarshaler` via `UnmarshalText`, and other types parsed with `fmt.Sscan` rejecting trailing tokens). Settings are looked up from `console.From(taskCtx).Env()` rather than `os.Getenv`, preserving context isolation when embedded or tested.

Help output lists every unique setting across all tasks under `SETTINGS:` (and per-task settings in topic help), printing each variable's current dereferenced value as `(default: ...)` when non-empty.

# Help and REPL Support

`baseCommandName()` defaults to the base filename of `os.Args[0]` (with `.exe` trimmed). Calling `zugzug.CommandName(name)` overrides it; passing `""` omits the executable prefix from both `COMMANDS:` listings and per-command help headers for REPL-style interfaces.

Per-topic help prefers `task.parser.(Helper)` over `task.task.(Helper)`, falling back to `COMMAND: <name>`.

# Related Concepts

- [Package Architecture](package-boundaries.md)
- [Task Execution and State Isolation](task-execution.md)
- [Declarative Flag and Argument Parsing](flag-parsing.md)
- [Context-Scoped Console and Command Tracing](console-and-tracing.md)
