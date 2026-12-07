package zugzug_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	zugzug "github.com/swdunlop/zugzug-go"
	"github.com/swdunlop/zugzug-go/zug/console"
	"github.com/swdunlop/zugzug-go/zug/parser"
	"github.com/swdunlop/zugzug-go/zug/worker"
)

func TestExitErrorUnwrapsThroughRun(t *testing.T) {
	cli, err := zugzug.New(zugzug.Tasks{
		{Name: "quit", Fn: func(context.Context) error { return zugzug.Exit(42) }},
	})
	if err != nil {
		t.Fatal(err)
	}

	err = cli.Run(context.Background(), "quit")
	var exit zugzug.Exit
	if !errors.As(err, &exit) || exit != 42 {
		t.Fatalf("expected errors.As Exit(42), got %v", err)
	}
}

func TestVerbosityRepeatedCallsAndOptionOrder(t *testing.T) {
	var stderr bytes.Buffer
	sharedParser := parser.New()

	// Place Verbosity() AFTER Tasks to verify option-order independence.
	cli, err := zugzug.New(
		zugzug.CommandName("tool"),
		zugzug.Tasks{
			{
				Name:   "first",
				Use:    "first command",
				Parser: sharedParser,
				Fn: func(ctx context.Context) error {
					return console.Run(ctx, "sh", "-c", "echo from-first >&2")
				},
			},
			{
				Name:   "second",
				Use:    "second command",
				Parser: sharedParser,
				Fn: func(ctx context.Context) error {
					return console.Run(ctx, "sh", "-c", "echo from-second >&2")
				},
			},
		},
		zugzug.Verbosity(),
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx := console.With(context.Background(), console.Stderr(&stderr))

	// help <topic> must show -v/-q/-s immediately (before any command runs).
	if err := cli.Run(ctx, "help", "first"); err != nil {
		t.Fatalf("help first failed: %v", err)
	}
	if !strings.Contains(stderr.String(), "--verbose") || !strings.Contains(stderr.String(), "first command") {
		t.Fatalf("expected --verbose and Use in topic help, got:\n%s", stderr.String())
	}

	// Run with -v on first; must stream stderr.
	stderr.Reset()
	if err := cli.Run(ctx, "first", "-v"); err != nil {
		t.Fatalf("first -v failed: %v", err)
	}
	if !strings.Contains(stderr.String(), "   from-first") {
		t.Fatalf("expected verbose stderr from first, got:\n%s", stderr.String())
	}

	// Run second WITHOUT -v; verbosity must NOT stick from prior call, and must NOT panic with flag redefined.
	stderr.Reset()
	if err := cli.Run(ctx, "second"); err != nil {
		t.Fatalf("second failed: %v", err)
	}
	if strings.Contains(stderr.String(), "   from-second") {
		t.Fatalf("expected verbose flag not to stick across runs, got:\n%s", stderr.String())
	}
}

func TestMultiWordHelpAndREPLCommandName(t *testing.T) {
	var stderr bytes.Buffer
	cli, err := zugzug.New(
		zugzug.CommandName(""),
		zugzug.Tasks{
			{Name: "list go sources", Use: "lists Go source files\nmore details here", Fn: func(context.Context) error { return nil }},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx := console.With(context.Background(), console.Stderr(&stderr))
	if err := cli.Run(ctx, "help", "list", "go", "sources"); err != nil {
		t.Fatalf("multi-word help failed: %v", err)
	}
	got := stderr.String()
	if !strings.Contains(got, "COMMAND: list go sources") || !strings.Contains(got, "more details here") {
		t.Fatalf("unexpected topic help:\n%s", got)
	}

	// Unknown topic error should not double-quote.
	err = cli.Run(ctx, "help", "nope")
	if err == nil || strings.Contains(err.Error(), `""nope""`) {
		t.Fatalf("unexpected unknown topic error: %v", err)
	}
}

func TestSettingsParsingAndHelpWithInvalidEnv(t *testing.T) {
	var (
		port  = "8080"
		limit = time.Second
		count = 1
		when  time.Time
	)

	cli, err := zugzug.New(
		zugzug.CommandName("app"),
		zugzug.Tasks{
			{
				Name: "serve",
				Use:  "serves traffic",
				Settings: zugzug.Settings{
					{Var: &port, Name: "PORT", Use: "listen port"},
					{Var: &limit, Name: "REQUEST_TIME_LIMIT", Use: "request timeout"},
					{Var: &count, Name: "COUNT", Use: "worker count"},
					{Var: &when, Name: "WHEN", Use: "start timestamp"},
				},
				Fn: func(context.Context) error { return nil },
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	// Valid settings, including time.Duration and encoding.TextUnmarshaler (time.Time).
	ctx := console.With(context.Background(), console.FullEnv([]string{
		"PORT=9090",
		"REQUEST_TIME_LIMIT=5s",
		"COUNT=4",
		"WHEN=2026-12-06T12:00:00Z",
	}))
	if err := cli.Run(ctx, "serve"); err != nil {
		t.Fatalf("serve failed: %v", err)
	}
	if port != "9090" || limit != 5*time.Second || count != 4 || when.Year() != 2026 {
		t.Fatalf("unexpected settings: port=%q limit=%v count=%d when=%v", port, limit, count, when)
	}

	// Help must still work even when an env var has an invalid value.
	var stderr bytes.Buffer
	badCtx := console.With(context.Background(),
		console.Stderr(&stderr),
		console.FullEnv([]string{"COUNT=notanint"}),
	)
	if err := cli.Run(badCtx, "serve", "--help"); err != nil {
		t.Fatalf("serve --help should succeed despite invalid env var, got: %v", err)
	}
	if !strings.Contains(stderr.String(), "SETTINGS:") {
		t.Fatalf("expected SETTINGS section in help, got:\n%s", stderr.String())
	}

	// Actually running with invalid env var should return a readable error without pointer formatting.
	err = cli.Run(badCtx, "serve")
	if err == nil {
		t.Fatal("expected error for invalid COUNT")
	}
	if !strings.Contains(err.Error(), "COUNT") || strings.Contains(err.Error(), "%!q") {
		t.Fatalf("unexpected settings error message: %v", err)
	}

	// Trailing garbage on a numeric env var must be rejected.
	trailingCtx := console.With(context.Background(), console.FullEnv([]string{"COUNT=4abc"}))
	if err := cli.Run(trailingCtx, "serve"); err == nil {
		t.Fatal("expected error for trailing garbage in COUNT=4abc")
	}
}

func TestTasksValidation(t *testing.T) {
	if _, err := zugzug.New(zugzug.Tasks{{Name: "broken", Fn: nil}}); err == nil {
		t.Fatal("expected error for nil Fn")
	}

	ran := false
	myTask := func(context.Context) error { ran = true; return nil }
	cli, err := zugzug.New(zugzug.Tasks{{Name: "   ", Fn: myTask}})
	if err != nil {
		t.Fatalf("unexpected error for whitespace name: %v", err)
	}
	// Should fall back to sanitized function name rather than infinite-looping on empty prefix.
	err = cli.Run(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected unknown command error, not infinite match")
	}
	if ran {
		t.Fatal("task should not have run for nonexistent command")
	}
}

func TestChainingWithoutParser(t *testing.T) {
	var order []string
	cli, err := zugzug.New(zugzug.Tasks{
		{Name: "one", Fn: func(context.Context) error { order = append(order, "one"); return nil }},
		{Name: "two", Fn: func(context.Context) error { order = append(order, "two"); return nil }},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cli.Run(context.Background(), "one", "two"); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "one" || order[1] != "two" {
		t.Fatalf("unexpected execution order: %v", order)
	}
}

func TestREPLReExecutionWithEmptyState(t *testing.T) {
	runs := 0
	cli, err := zugzug.New(zugzug.Tasks{
		{Name: "status", Fn: func(context.Context) error { runs++; return nil }},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Within the same worker context, chaining the same task deduplicates to one execution.
	ctx := worker.With(context.Background(), worker.EmptyState())
	if err := cli.Run(ctx, "status", "status"); err != nil {
		t.Fatal(err)
	}
	if runs != 1 {
		t.Fatalf("expected 1 run within same worker context, got %d", runs)
	}

	// A fresh EmptyState context allows re-running on the same zugzug.Interface (REPL turn).
	ctx2 := worker.With(context.Background(), worker.EmptyState())
	if err := cli.Run(ctx2, "status"); err != nil {
		t.Fatal(err)
	}
	if runs != 2 {
		t.Fatalf("expected 2 runs across fresh EmptyState contexts, got %d", runs)
	}
}

func TestLongestPrefixMatchAndHelp(t *testing.T) {
	var ran []string
	cli, err := zugzug.New(
		zugzug.CommandName("tool"),
		zugzug.Tasks{
			// Register shorter prefix BEFORE longer commands.
			{Name: "build", Use: "builds default target", Fn: func(context.Context) error { ran = append(ran, "build"); return nil }},
			{Name: "build macos", Use: "builds macos target", Fn: func(context.Context) error { ran = append(ran, "build macos"); return nil }},
			{Name: "build macos x86", Use: "builds macos x86 target", Fn: func(context.Context) error { ran = append(ran, "build macos x86"); return nil }},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"build", "macos", "x86"}, "build macos x86"},
		{[]string{"build", "macos"}, "build macos"},
		{[]string{"build"}, "build"},
	} {
		ran = nil
		ctx := worker.With(context.Background(), worker.EmptyState())
		if err := cli.Run(ctx, tc.args...); err != nil {
			t.Fatalf("Run(%v) failed: %v", tc.args, err)
		}
		if len(ran) != 1 || ran[0] != tc.want {
			t.Fatalf("Run(%v) ran %v, want [%q]", tc.args, ran, tc.want)
		}
	}

	// Top-level help must display each command's own Use description.
	var stderr bytes.Buffer
	ctx := console.With(context.Background(), console.Stderr(&stderr))
	if err := cli.Run(ctx, "help"); err != nil {
		t.Fatal(err)
	}
	out := stderr.String()
	for _, want := range []string{"builds default target", "builds macos target", "builds macos x86 target"} {
		if !strings.Contains(out, want) {
			t.Errorf("help missing %q:\n%s", want, out)
		}
	}

	// Unknown sub-topic under an existing prefix must error rather than matching the prefix.
	if err := cli.Run(ctx, "help", "build", "bogus"); err == nil {
		t.Fatal("expected error for unknown topic 'build bogus'")
	}
}

func TestConsoleOptionAppliesToHelpAndSettings(t *testing.T) {
	var errOut bytes.Buffer
	port := "8080"
	var flagVal string

	cli, err := zugzug.New(
		zugzug.CommandName(""),
		zugzug.Console(console.Stderr(&errOut), console.Env("PORT=7777")),
		zugzug.Tasks{
			{
				Name: "serve",
				Use:  "serves HTTP",
				Settings: zugzug.Settings{
					{Var: &port, Name: "PORT", Use: "listen port"},
				},
				Fn: func(context.Context) error { return nil },
			},
			{
				Name:   "parsed",
				Use:    "parsed command",
				Parser: parser.New(parser.String(&flagVal, "flag", "f", "a flag")),
				Fn:     func(context.Context) error { return nil },
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	// Top-level help must write to zugzug.Console's Stderr.
	if err := cli.Run(context.Background(), "help"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "COMMANDS:") {
		t.Fatalf("expected help output in zugzug.Console stderr, got %q", errOut.String())
	}

	// Topic --help on both parserless and parser-backed tasks must write to zugzug.Console's Stderr.
	errOut.Reset()
	if err := cli.Run(context.Background(), "serve", "--help"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "serves HTTP") {
		t.Fatalf("expected parserless --help in zugzug.Console stderr, got %q", errOut.String())
	}

	errOut.Reset()
	if err := cli.Run(context.Background(), "parsed", "--help"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "--flag") {
		t.Fatalf("expected parsed --help in zugzug.Console stderr, got %q", errOut.String())
	}

	// Settings must see env vars injected by zugzug.Console(console.Env(...)).
	if err := cli.Run(worker.With(context.Background(), worker.EmptyState()), "serve"); err != nil {
		t.Fatal(err)
	}
	if port != "7777" {
		t.Fatalf("expected PORT=7777 from zugzug.Console, got %q", port)
	}
}

func TestDefaultMultiWordAndHelpDoesNotMutateCallerArgs(t *testing.T) {
	ran := false
	var errOut bytes.Buffer
	cli, err := zugzug.New(
		zugzug.Default("list go sources"),
		zugzug.Console(console.Stderr(&errOut)),
		zugzug.Tasks{
			{Name: "list go sources", Fn: func(context.Context) error { ran = true; return nil }},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := cli.Run(worker.With(context.Background(), worker.EmptyState())); err != nil {
		t.Fatalf("default multi-word task failed: %v", err)
	}
	if !ran {
		t.Fatal("expected multi-word default task to run")
	}

	callerArgs := []string{"--help"}
	if err := cli.Run(context.Background(), callerArgs...); err != nil {
		t.Fatal(err)
	}
	if callerArgs[0] != "--help" {
		t.Fatalf("Run mutated caller args slice: got %q, want %q", callerArgs[0], "--help")
	}
}

func TestNamedTaskAndSettingTypes(t *testing.T) {
	port := "8080"
	makeSetting := func(p *string) zugzug.Setting {
		return zugzug.Setting{Var: p, Name: "PORT", Use: "listen port"}
	}
	makeTask := func() zugzug.Task {
		return zugzug.Task{
			Name:     "serve",
			Use:      "serves traffic",
			Settings: zugzug.Settings{makeSetting(&port)},
			Fn:       func(context.Context) error { return nil },
		}
	}

	cli, err := zugzug.New(zugzug.Tasks{makeTask()})
	if err != nil {
		t.Fatal(err)
	}
	ctx := console.With(worker.With(context.Background(), worker.EmptyState()), console.FullEnv([]string{"PORT=9191"}))
	if err := cli.Run(ctx, "serve"); err != nil {
		t.Fatal(err)
	}
	if port != "9191" {
		t.Fatalf("expected PORT=9191, got %q", port)
	}
}

func TestSettingsAndParserPrecedence(t *testing.T) {
	port := "8080"
	timeout := time.Second
	var errOut bytes.Buffer

	cli, err := zugzug.New(
		zugzug.Console(console.Stderr(&errOut)),
		zugzug.Tasks{
			{
				Name: "serve",
				Use:  "serves traffic",
				Parser: parser.New(
					parser.String(&port, "port", "p", "listen port"),
					parser.Duration(&timeout, "timeout", "t", "request timeout"),
				),
				Settings: zugzug.Settings{
					{Var: &port, Name: "PORT", Use: "listen port"},
					{Var: &timeout, Name: "REQUEST_TIME_LIMIT", Use: "request timeout"},
				},
				Fn: func(context.Context) error { return nil },
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	freshCtx := func(env ...string) context.Context {
		return console.With(worker.With(context.Background(), worker.EmptyState()), console.FullEnv(env))
	}

	// 1. Env var overrides default when flag is omitted.
	if err := cli.Run(freshCtx("PORT=9090", "REQUEST_TIME_LIMIT=5s"), "serve"); err != nil {
		t.Fatal(err)
	}
	if port != "9090" || timeout != 5*time.Second {
		t.Fatalf("env should override defaults: got port=%q timeout=%v", port, timeout)
	}

	// 2. Explicit CLI flag overrides env var.
	if err := cli.Run(freshCtx("PORT=9090", "REQUEST_TIME_LIMIT=5s"), "serve", "--port", "7070", "--timeout", "10s"); err != nil {
		t.Fatal(err)
	}
	if port != "7070" || timeout != 10*time.Second {
		t.Fatalf("CLI flag should override env: got port=%q timeout=%v", port, timeout)
	}

	// 3. Explicit CLI flag set to the original default STILL overrides env var.
	if err := cli.Run(freshCtx("PORT=9090"), "serve", "--port", "8080"); err != nil {
		t.Fatal(err)
	}
	if port != "8080" {
		t.Fatalf("explicit default CLI flag should override env: got port=%q", port)
	}

	// 4. Invalid env var does NOT block --help.
	errOut.Reset()
	if err := cli.Run(freshCtx("REQUEST_TIME_LIMIT=notaduration"), "serve", "--help"); err != nil {
		t.Fatalf("--help should succeed despite invalid env var: %v", err)
	}
	if !strings.Contains(errOut.String(), "--timeout") {
		t.Fatalf("expected --timeout in help output, got:\n%s", errOut.String())
	}

	// 5. Subsequent run with neither env nor flag resets back to initial defaults.
	if err := cli.Run(freshCtx(), "serve"); err != nil {
		t.Fatal(err)
	}
	if port != "8080" || timeout != time.Second {
		t.Fatalf("expected reset to original defaults, got port=%q timeout=%v", port, timeout)
	}
}

func TestClosureFactoryTasksDoNotCollide(t *testing.T) {
	var built []string
	makeBuild := func(arch string) func(context.Context) error {
		return func(context.Context) error {
			built = append(built, arch)
			return nil
		}
	}

	cli, err := zugzug.New(zugzug.Tasks{
		{Name: "build amd64", Fn: makeBuild("amd64")},
		{Name: "build arm64", Fn: makeBuild("arm64")},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Chaining both closure-factory tasks in one run must run both, while repeating one deduplicates.
	ctx := worker.With(context.Background(), worker.EmptyState())
	if err := cli.Run(ctx, "build", "amd64", "build", "arm64", "build", "amd64"); err != nil {
		t.Fatal(err)
	}
	if len(built) != 2 || built[0] != "amd64" || built[1] != "arm64" {
		t.Fatalf("expected [amd64 arm64], got %v", built)
	}
}
