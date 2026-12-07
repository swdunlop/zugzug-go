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
