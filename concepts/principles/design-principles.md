---
type: Principle
title: "Design Principles"
description: "Origin and guiding design principles of zugzug-go as an embeddable, codegen-free Go task runner and CLI/REPL toolkit."
tags: [principles, design, philosophy]
generated: {by: "antigravity/gemini-4", at: "2026-12-07T00:08:24Z"}
sources:
  - id: mage
    resource: https://magefile.org/
    title: "Mage"
verified:
  - {by: "human:swdunlop", at: "2026-12-07T00:12:13Z"}
---
# Origin

`zugzug-go` started as a response to needing flags in [Mage](https://magefile.org/)[^mage] and wanting to spend less time waiting on code generation. Over time, it grew into a general-purpose toolkit for building CLIs, REPLs, and automation in plain Go. It is not a competitor to Mage—it is a successor for its author's use cases, shaped by lessons learned from using Mage over the years.

# Principles

- **Plain Go over code generation and shell scripts.** `zugzug-go` provides ordinary Go packages imported and wired in `main()` or embedded in a host program—no external generator binary, no magic build tags, and no target-parsing compilation step. See [Package Architecture](../architecture/package-boundaries.md).
- **Context-first and embeddable.** Standard I/O, working directory, environment variables, verbosity, and task-deduplication state travel through `context.Context` rather than process globals, so tasks can be tested, redirected to buffers, or hosted inside a REPL or larger program. See [Context-Scoped Console and Command Tracing](../architecture/console-and-tracing.md).
- **Flat, low-ceremony command wiring.** Commands are declared as a plain `zugzug.Tasks` table mapping Go functions to single- or multi-word names, optional flag parsers, and environment-backed settings, with automatic help generation and REPL-friendly formatting. See [CLI and REPL Command Dispatch](../architecture/command-dispatch.md).
- **Predictable task composition and error handling.** Serial runs fail fast; parallel runs wait for every sibling task to finish and aggregate all errors rather than abruptly canceling peers. Tasks execute once by default, and panics are recovered into errors with stack frames so concurrent runs stay controlled. See [Task Execution and State Isolation](../architecture/task-execution.md).
- **Built-in command tracing and verbosity.** Subprocess execution formats commands in POSIX shell syntax, indents stderr, and supports normal, verbose, quiet, and silent modes so noisy diagnostics stay hidden unless needed or a command fails. See [Context-Scoped Console and Command Tracing](../architecture/console-and-tracing.md).
- **Minimal dependency footprint.** The module depends only on the Go standard library and `github.com/spf13/pflag`. See [Declarative Flag and Argument Parsing](../architecture/flag-parsing.md).

[^mage]: Mage — Go make/build tool that inspired zugzug-go's task model.
