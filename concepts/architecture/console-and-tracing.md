---
type: Architecture
title: "Context-Scoped Console and Command Tracing"
description: "How zug/console and zug/console/indent isolate process I/O, environment, working directory, verbosity modes, and POSIX command tracing."
tags: [architecture, console, exec, tracing, io]
generated: {by: "antigravity/gemini-4", at: "2026-12-07T01:46:34Z"}
verified:
  - {by: "human:swdunlop", at: "2026-12-07T00:12:13Z"}
  - {by: "human:swdunlop", at: "2026-12-07T01:49:08Z"}
---
# Virtual Console Model

`zug/console` models process I/O and execution environment as an immutable-by-convention `config` struct stored in `context.Context`:

- **`console.With(ctx, options...)`** copies the parent `*config` by value, applies options (`Stdout`, `Stderr`, `Stdin`, `Dir`, `Env`, `FullEnv`, `TeeStdout`, `TeeStderr`, `TeeStdin`, `Indent`, `Verbose`, `Quiet`, `Silent`, `Apply`), and stores the new pointer in the derived context. Child scopes cannot mutate parent consoles.
- **`console.From(ctx)`** returns the context's console or lazily initializes a default console once (`sync.Once`) from `os.Stdout`, `os.Stderr`, and `os.Environ()`. Initialization is deferred until first use so process startup code can adjust standard streams or environment before defaults are captured.
- **`Stdin` is nil by default and single-consumer.** Unlike `stdout` and `stderr` (fan-in sinks), `stdin` is a destructive stream that cannot be safely shared across concurrent tasks. `initDefaultConfig` leaves `stdin` unset so embedded or parallel tasks do not contend with the host process for terminal input. Callers that need stdin opt in explicitly via `console.Stdin(...)` and read it via `console.From(ctx).Stdin()` or subprocess execution, taking responsibility for single-consumer ownership.

# Command Execution and Verbosity Modes

`zug/console` offers two tiers of subprocess execution:

- **`console.Command(ctx, name, args...)`** returns a raw `*exec.Cmd` populated with the console's `Dir`, `Stdout`, `Stderr`, `Stdin`, and `Env`, without tracing or verbosity wrapping.
- **`console.Run` / `console.Eval` / `console.Do`** route through `withCommand`, which formats the command line and controls stderr visibility according to four verbosity levels:

| Mode | Command trace (`>> <cmd>`) | Subprocess `stderr` | Failure banner (`!! <err>`) |
| --- | --- | --- | --- |
| Normal (default) | Printed immediately to console `stderr` | Buffered (indented `   `), flushed only on error | Printed with buffered `stderr` on error |
| Verbose (`console.Verbose()`) | Printed immediately to console `stderr` | Streamed live (indented `   `) | Printed to console `stderr` on error |
| Quiet (`console.Quiet()`) | Buffered; printed only on error | Buffered (indented `   `), flushed only on error | Printed with trace and `stderr` on error |
| Silent (`console.Silent()`) | Suppressed | Discarded (`io.Discard`) | Suppressed |

`stdout` is never indented or buffered by verbosity modes (and `Eval` captures `stdout` into a buffer and returns it as a string), preserving machine-readable command output.

# POSIX Command Formatting

`FormatCommand` and its `Append*` family render an `*exec.Cmd` in POSIX shell form for tracing:

- Executable paths found via `exec.LookPath` are shortened to their base filename.
- Arguments matching safe unquoted characters are emitted verbatim; others are single-quoted with escaping.
- Environment prefix rendering skips the shared prefix with `os.Environ()` so only added or overridden variables are formatted. Because novel `console.Env` / `console.FullEnv` variables appear in `>> ` traces under normal, verbose, and quiet-on-failure modes, callers passing secrets should pair them with `console.Silent()`.

# Indentation Writer (`zug/console/indent`)

`indent.Writer(w, prefix)` wraps an `io.Writer` to insert `prefix` before the first byte and after every `\n`. Nesting `indent.Writer` on an existing `*indent.writer` shares the underlying mutex-protected `sink` and concatenates the indent prefixes, preventing interleaved indent state across nested writers while keeping line prefixes aligned.

# Related Concepts

- [Package Architecture](package-boundaries.md)
- [CLI and REPL Command Dispatch](command-dispatch.md)
- [Design Principles](../principles/design-principles.md)
