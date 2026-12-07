package console_test

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/swdunlop/zugzug-go/zug/console"
)

func TestConsoleEnvConcurrentIsolation(t *testing.T) {
	// Preallocate spare capacity so naive append would race on the shared backing array.
	baseEnv := make([]string, 1, 8)
	baseEnv[0] = "BASE=1"
	parent := console.With(context.Background(), console.FullEnv(baseEnv))

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			child := console.With(parent, console.Env("CHILD=ok"))
			env := console.From(child).Env()
			if len(env) != 2 || env[0] != "BASE=1" || env[1] != "CHILD=ok" {
				t.Errorf("unexpected child env: %v", env)
			}
		}(i)
	}
	wg.Wait()

	if got := console.From(parent).Env(); len(got) != 1 || got[0] != "BASE=1" {
		t.Fatalf("parent env mutated: %v", got)
	}
}

func TestFormatCommandAndPOSIXQuoting(t *testing.T) {
	cmd := exec.Command("echo", "plain", "hello world", "it's", `a\b`, `say"hi"`, "(sub)")
	cmd.Env = append(cmd.Env, "CGO_ENABLED=0", "GREETING=hello world")

	got := console.FormatCommand(cmd)
	want := `CGO_ENABLED=0 GREETING='hello world' echo plain 'hello world' 'it'\''s' 'a\b' 'say"hi"' '(sub)'`
	if got != want {
		t.Fatalf("FormatCommand:\ngot:  %s\nwant: %s", got, want)
	}

	noArgs := exec.Command("true")
	if gotNoArgs := console.FormatCommand(noArgs); gotNoArgs != "true" {
		t.Fatalf("expected no trailing space for no-arg command, got %q", gotNoArgs)
	}
}

func TestTeeStdinNilSafe(t *testing.T) {
	var teed, stdout, stderr bytes.Buffer
	ctx := console.With(context.Background(),
		console.Stdout(&stdout),
		console.Stderr(&stderr),
		console.Silent(),
		console.TeeStdin(&teed),
	)
	if err := console.Run(ctx, "sh", "-c", "printf ok"); err != nil {
		t.Fatalf("console.Run failed with TeeStdin on nil stdin: %v", err)
	}
	if stdout.String() != "ok" {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestVerbosityModes(t *testing.T) {
	t.Run("normal_success_hides_stderr", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		ctx := console.With(context.Background(), console.Stdout(&stdout), console.Stderr(&stderr))
		if err := console.Run(ctx, "sh", "-c", "echo out; echo noisy >&2"); err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(stdout.String()) != "out" {
			t.Fatalf("unexpected stdout: %q", stdout.String())
		}
		if !strings.Contains(stderr.String(), ">> sh") || strings.Contains(stderr.String(), "   noisy") {
			t.Fatalf("unexpected normal stderr: %q", stderr.String())
		}
	})

	t.Run("normal_failure_flushes_stderr_with_newline_before_bang", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		ctx := console.With(context.Background(), console.Stdout(&stdout), console.Stderr(&stderr))
		err := console.Run(ctx, "sh", "-c", "printf 'no-newline' >&2; exit 1")
		if err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(stderr.String(), "   no-newline\n!! ") {
			t.Fatalf("expected newline before !! banner, got: %q", stderr.String())
		}
	})

	t.Run("quiet_success_silent_and_failure_reports_command", func(t *testing.T) {
		var stderr bytes.Buffer
		ctx := console.With(context.Background(), console.Stderr(&stderr), console.Quiet())
		if err := console.Run(ctx, "sh", "-c", "echo noisy >&2"); err != nil {
			t.Fatal(err)
		}
		if stderr.Len() != 0 {
			t.Fatalf("expected empty stderr on quiet success, got %q", stderr.String())
		}

		if err := console.Run(ctx, "sh", "-c", "echo failmsg >&2; exit 1"); err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(stderr.String(), ">> sh") || !strings.Contains(stderr.String(), "failmsg") {
			t.Fatalf("expected command and stderr on quiet failure, got %q", stderr.String())
		}
	})

	t.Run("verbose_streams_stderr", func(t *testing.T) {
		var stderr bytes.Buffer
		ctx := console.With(context.Background(), console.Stderr(&stderr), console.Verbose())
		if err := console.Run(ctx, "sh", "-c", "echo live >&2"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stderr.String(), "   live\n") {
			t.Fatalf("expected indented live stderr in verbose mode, got %q", stderr.String())
		}
	})

	t.Run("verbose_failure_adds_newline_before_bang", func(t *testing.T) {
		var stderr bytes.Buffer
		ctx := console.With(context.Background(), console.Stderr(&stderr), console.Verbose())
		if err := console.Run(ctx, "sh", "-c", "printf 'no-newline' >&2; exit 1"); err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(stderr.String(), "   no-newline\n!! ") {
			t.Fatalf("expected newline before !! banner in verbose mode, got %q", stderr.String())
		}
	})

	t.Run("silent_discards_all_stderr", func(t *testing.T) {
		var stderr bytes.Buffer
		ctx := console.With(context.Background(), console.Stderr(&stderr), console.Silent())
		_ = console.Run(ctx, "sh", "-c", "echo hidden >&2; exit 1")
		if stderr.Len() != 0 {
			t.Fatalf("expected no stderr in silent mode, got %q", stderr.String())
		}
	})
}

func TestEval(t *testing.T) {
	ctx := console.With(context.Background(), console.Silent())
	out, err := console.Eval(ctx, "sh", "-c", "printf hello")
	if err != nil {
		t.Fatal(err)
	}
	if out != "hello" {
		t.Fatalf("got %q, want %q", out, "hello")
	}
}

func TestConsoleInterfaceStdin(t *testing.T) {
	if got := console.From(context.Background()).Stdin(); got != nil {
		t.Fatalf("expected nil default Stdin, got %v", got)
	}
	r := strings.NewReader("input")
	ctx := console.With(context.Background(), console.Stdin(r))
	if got := console.From(ctx).Stdin(); got != r {
		t.Fatalf("expected configured Stdin reader, got %v", got)
	}
}
