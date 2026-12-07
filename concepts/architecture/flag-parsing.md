---
type: Architecture
title: "Declarative Flag and Argument Parsing"
description: "How zug/parser wraps spf13/pflag for per-command flags, help formatting, global flag hooks, and raw pass-through arguments."
tags: [architecture, parser, flags, pflag]
generated: {by: "antigravity/gemini-4", at: "2026-12-07T01:46:34Z"}
sources:
  - id: pflag
    resource: https://github.com/spf13/pflag
    title: "spf13/pflag"
verified:
  - {by: "human:swdunlop", at: "2026-12-07T00:12:13Z"}
  - {by: "human:swdunlop", at: "2026-12-07T00:45:09Z"}
  - {by: "human:swdunlop", at: "2026-12-07T01:49:08Z"}
---
# Parser Contract

`zug/parser` decouples flag parsing from `zugzug` through two small interfaces:

- **`parser.Interface`**: `Parse(ctx, name, arguments) (context.Context, error)`. On success, it returns a derived context carrying remaining positional arguments (retrieved via `parser.Args(ctx)`). Returning `(nil, nil)` signals that help was requested (for example on `-h` / `--help`), letting `zugzug` render topic help consistently instead of letting `pflag` print directly to stderr.
- **`parser.BoolFlagger`**: extends `Interface` with `BoolFlag(p, name, shorthand, usage)` so `zugzug` options like `zugzug.Verbosity()` can inject shared boolean flags (`-v`, `-q`, `-s`) before parsing without coupling `zugzug` to `pflag` internals.

# Deferred `pflag.FlagSet` Construction

`parser.New(options...)` stores flag builders as closures (`[]func(*pflag.FlagSet)`) rather than holding a single long-lived `*pflag.FlagSet`. Each call to `Parse` or `Help` constructs a fresh `pflag.NewFlagSet(name, pflag.ContinueOnError)` with `Usage` silenced and replays the option closures.[^pflag]

This design serves two purposes:

1. **Hook injection:** `zugzug` can append global flags via `BoolFlagger` after the task table is constructed and before `Parse` runs.
2. **Clean help formatting:** `Help(name)` receives the resolved command name (including any `CommandName` override) and formats wrapped flag usage without mutating parse state.

Supported flag constructors cover standard Go types (`String`, `Int`, `Bool`, `Uint`, `Float`, `StringSlice`, and custom `Var`), plus built-in `pflag.Value` wrappers for `Duration` (`time.ParseDuration`), `Time` (`time.Local`), and `UTCTime` (`time.UTC`). Typed flag constructors lazily snapshot the variable's initial value on the first `Parse` or `Help` call (`sync.Once`), so package-level `parser.New(...)` declarations still pick up defaults populated in `init()` or `main()` while repeated `Parse` calls reset omitted flags back to that initial default and `Help` output never drifts. An unexported-to-docs `ParseOverlay` method allows `zugzug` to overlay explicit CLI flags on top of `Settings` without resetting unset flags.

# Help Metadata and Pass-Through Mode

- **Positional and example metadata:** `parser.Arg(name, usage, required)` and `parser.Example(example, description)` document positional arguments (`<required>` / `[optional]`) and usage examples in `Help(name)` output. `Arg` is purely declarative help metadata; positional validation remains the task's responsibility via `parser.Args(ctx)`.
- **Custom pass-through:** `parser.Custom()` returns a parser that performs no flag parsing and stores all remaining arguments verbatim in context for `parser.Args(ctx)`—intended for wrapper tasks that forward raw flags and arguments to an external tool.

# Related Concepts

- [Package Architecture](package-boundaries.md)
- [CLI and REPL Command Dispatch](command-dispatch.md)
- [Design Principles](../principles/design-principles.md)

[^pflag]: `github.com/spf13/pflag` provides POSIX/GNU-style `--long` and `-s` flag parsing.
