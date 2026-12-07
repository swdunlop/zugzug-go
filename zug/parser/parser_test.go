package parser_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/swdunlop/zugzug-go/zug/parser"
)

func TestArgsWithoutParser(t *testing.T) {
	if args := parser.Args(context.Background()); args != nil {
		t.Fatalf("expected nil args without parser, got %v", args)
	}
}

func TestNewFlagsAndArgs(t *testing.T) {
	var (
		s   = "default"
		n   = 1
		u   uint
		f   = 1.5
		b   bool
		d   time.Duration
		ts  time.Time
		ss  []string
	)
	p := parser.New(
		parser.String(&s, "name", "n", "a name"),
		parser.Int(&n, "count", "c", "a count"),
		parser.Uint(&u, "size", "u", "a size"),
		parser.Float(&f, "ratio", "r", "a ratio"),
		parser.Bool(&b, "flag", "f", "a flag"),
		parser.Duration(&d, "timeout", "t", "a duration"),
		parser.UTCTime(&ts, "when", "w", "2006-01-02", "a date"),
		parser.StringSlice(&ss, "tag", "g", "tags"),
	)

	ctx, err := p.Parse(context.Background(), "tool run", []string{
		"-n", "alice",
		"-c", "42",
		"-u", "7",
		"-r", "2.25",
		"-f",
		"-t", "3s",
		"-w", "2026-12-06",
		"-g", "a,b",
		"pos1", "pos2",
	})
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if s != "alice" || n != 42 || u != 7 || f != 2.25 || !b || d != 3*time.Second {
		t.Fatalf("unexpected parsed values: s=%q n=%d u=%d f=%v b=%v d=%v", s, n, u, f, b, d)
	}
	if ts.Format("2006-01-02") != "2026-12-06" || ts.Location() != time.UTC {
		t.Fatalf("unexpected parsed time: %v", ts)
	}
	if len(ss) != 2 || ss[0] != "a" || ss[1] != "b" {
		t.Fatalf("unexpected string slice: %v", ss)
	}
	args := parser.Args(ctx)
	if len(args) != 2 || args[0] != "pos1" || args[1] != "pos2" {
		t.Fatalf("unexpected positional args: %v", args)
	}
}

func TestHelpAndMetadata(t *testing.T) {
	var verbose bool
	p := parser.New(
		parser.Bool(&verbose, "verbose", "v", "verbose output"),
		parser.Arg("target", "build target", true),
		parser.Arg("extra", "optional extra", false),
		parser.Example("tool build linux", "build for linux"),
	)

	ctx, err := p.Parse(context.Background(), "tool build", []string{"--help"})
	if err != nil || ctx != nil {
		t.Fatalf("expected (nil, nil) on --help, got (%v, %v)", ctx, err)
	}

	type helper interface{ Help(string) string }
	out := p.(helper).Help("tool build")
	for _, want := range []string{
		"COMMAND: tool build [flags] <target> [extra]",
		"ARGUMENTS:",
		"target",
		"(required)",
		"FLAGS:",
		"--verbose",
		"EXAMPLES:",
		"tool build linux",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("help output missing %q:\n%s", want, out)
		}
	}
}

func TestCustomParser(t *testing.T) {
	p := parser.Custom()
	ctx, err := p.Parse(context.Background(), "tool exec", []string{"--unknown", "-x", "foo"})
	if err != nil {
		t.Fatalf("Custom Parse failed: %v", err)
	}
	args := parser.Args(ctx)
	if len(args) != 3 || args[0] != "--unknown" || args[2] != "foo" {
		t.Fatalf("unexpected custom args: %v", args)
	}
}

func TestRepeatedParseResetsDefaults(t *testing.T) {
	var (
		name  = "init"
		count = 5
		dur   = 2 * time.Second
		when  = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		tags  = []string{"x"}
	)
	p := parser.New(
		parser.String(&name, "name", "n", "name"),
		parser.Int(&count, "count", "c", "count"),
		parser.Duration(&dur, "dur", "d", "duration"),
		parser.UTCTime(&when, "when", "w", "2006-01-02", "when"),
		parser.StringSlice(&tags, "tag", "t", "tags"),
	)

	if _, err := p.Parse(context.Background(), "cmd", []string{
		"-n", "changed", "-c", "99", "-d", "10s", "-w", "2026-12-06", "-t", "y,z",
	}); err != nil {
		t.Fatalf("first Parse failed: %v", err)
	}
	if name != "changed" || count != 99 || dur != 10*time.Second || when.Month() != 12 || len(tags) != 2 {
		t.Fatalf("unexpected values after first Parse: %q %d %v %v %v", name, count, dur, when, tags)
	}

	// Second Parse with no flags must reset every variable back to its original default.
	if _, err := p.Parse(context.Background(), "cmd", nil); err != nil {
		t.Fatalf("second Parse failed: %v", err)
	}
	if name != "init" || count != 5 || dur != 2*time.Second || when.Month() != 1 || len(tags) != 1 || tags[0] != "x" {
		t.Fatalf("defaults not restored on second Parse: %q %d %v %v %v", name, count, dur, when, tags)
	}

	type helper interface{ Help(string) string }
	helpOut := p.(helper).Help("cmd")
	if !strings.Contains(helpOut, `default "init"`) || !strings.Contains(helpOut, `default 5`) {
		t.Fatalf("expected original defaults in Help output:\n%s", helpOut)
	}
}

func TestPackageLevelParserLateDefaultInit(t *testing.T) {
	var host string
	p := parser.New(parser.String(&host, "host", "h", "server host"))

	// Simulate init()/main() setting default AFTER parser.New(...) was called at package scope.
	host = "prod.local"

	if _, err := p.Parse(context.Background(), "cmd", nil); err != nil {
		t.Fatal(err)
	}
	if host != "prod.local" {
		t.Fatalf("expected late-initialized default %q, got %q", "prod.local", host)
	}

	if _, err := p.Parse(context.Background(), "cmd", []string{"-h", "override.local"}); err != nil {
		t.Fatal(err)
	}
	if host != "override.local" {
		t.Fatalf("expected override %q, got %q", "override.local", host)
	}

	// Next Parse with no flags resets back to the lazily snapshotted default.
	if _, err := p.Parse(context.Background(), "cmd", nil); err != nil {
		t.Fatal(err)
	}
	if host != "prod.local" {
		t.Fatalf("expected reset to %q, got %q", "prod.local", host)
	}
}
