package main

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/alecthomas/kong"
)

type writerCLI struct {
	Out io.Writer `name:"out" type:"out"`
}

func parseWriter(t *testing.T, def io.Writer, path string) io.Writer {
	t.Helper()

	var cli writerCLI
	parser, err := kong.New(&cli, kong.NamedMapper("out", getFileWriterMapper(def)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.Parse([]string{"--out", path}); err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if c, ok := cli.Out.(io.Closer); ok && cli.Out != def {
		t.Cleanup(func() { _ = c.Close() })
	}
	return cli.Out
}

func writeAndClose(t *testing.T, w io.Writer, s string) {
	t.Helper()

	if _, err := io.WriteString(w, s); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
	if c, ok := w.(io.Closer); ok {
		if err := c.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}
}

func TestFileWriterMapper_Stdout(t *testing.T) {
	t.Parallel()

	def := &nopWriter{}
	if got := parseWriter(t, def, "-"); got != def {
		t.Errorf("writer for \"-\" = %v, want the default writer", got)
	}
}

type nopWriter struct{}

func (*nopWriter) Write(p []byte) (int, error) { return len(p), nil }

func TestFileWriterMapper_CreatesMissingFile(t *testing.T) {
	// not parallel: reads the process umask
	path := filepath.Join(t.TempDir(), "out.jsonl")
	writeAndClose(t, parseWriter(t, os.Stdout, path), "new\n")

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new\n" {
		t.Errorf("file content = %q, want %q", got, "new\n")
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	umask := syscall.Umask(0)
	syscall.Umask(umask)
	if want := os.FileMode(0o644) &^ os.FileMode(umask); info.Mode().Perm() != want {
		t.Errorf("file mode = %v, want %v", info.Mode().Perm(), want)
	}
}

func TestFileWriterMapper_TruncatesExistingFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "out.jsonl")
	if err := os.WriteFile(path, []byte("stale contents that are longer\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeAndClose(t, parseWriter(t, os.Stdout, path), "new\n")

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new\n" {
		t.Errorf("file content = %q, want %q", got, "new\n")
	}
}
