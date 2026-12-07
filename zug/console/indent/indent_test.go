package indent_test

import (
	"bytes"
	"sync"
	"testing"

	"github.com/swdunlop/zugzug-go/zug/console/indent"
)

func TestIndentWriter(t *testing.T) {
	var buf bytes.Buffer
	w := indent.Writer(&buf, "  ")

	_, err := w.Write([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.Write([]byte(" world\nline2\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.Write([]byte("line3"))
	if err != nil {
		t.Fatal(err)
	}

	want := "  hello world\n  line2\n  line3"
	if got := buf.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestNestedIndentWriter(t *testing.T) {
	var buf bytes.Buffer
	w1 := indent.Writer(&buf, "  ")
	w2 := indent.Writer(w1, "> ")

	_, _ = w1.Write([]byte("outer\n"))
	_, _ = w2.Write([]byte("inner1\ninner2\n"))
	_, _ = w1.Write([]byte("outer2\n"))

	want := "  outer\n  > inner1\n  > inner2\n  outer2\n"
	if got := buf.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestIndentWriterConcurrent(t *testing.T) {
	var buf bytes.Buffer
	w := indent.Writer(&buf, "  ")

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_, _ = w.Write([]byte("line\n"))
			}
		}()
	}
	wg.Wait()

	if got := bytes.Count(buf.Bytes(), []byte("  line\n")); got != 160 {
		t.Fatalf("expected 160 indented lines, got %d", got)
	}
}
