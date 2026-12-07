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
