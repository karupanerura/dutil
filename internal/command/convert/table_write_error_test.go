package convert_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/karupanerura/dutil/internal/command"
	"github.com/karupanerura/dutil/internal/command/convert"
)

var errWrite = errors.New("write failed")

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestTableCommand_Run_PropagatesWriteError(t *testing.T) {
	t.Parallel()

	stdin := strings.NewReader(`{"kind":"Foo","name":"FooName1"}`)
	cmd := &convert.TableCommand{From: "key"}
	err := cmd.Run(t.Context(), command.GlobalOptions{Stdin: stdin, Stdout: errorWriter{}})
	if !errors.Is(err, errWrite) {
		t.Errorf("Run() error = %v, want %v", err, errWrite)
	}
}
