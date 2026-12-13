package io

import (
	"encoding/json"
	"errors"
	"testing"

	clouddatastore "cloud.google.com/go/datastore"

	"github.com/karupanerura/dutil/internal/datastore"
)

var errWrite = errors.New("write failed")

// failingWriter fails on the failAt-th call of Write (1-origin).
type failingWriter struct {
	calls  int
	failAt int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == w.failAt {
		return 0, errWrite
	}
	return len(p), nil
}

func TestWriteQueryResult_PropagatesStringKeyWriteErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		failAt int
	}{
		{name: "payload", failAt: 1},
		{name: "newline", failAt: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			key := clouddatastore.NameKey("Task", "k", nil)
			w := &failingWriter{failAt: tt.failAt}
			err := writeQueryResult(
				w,
				json.NewEncoder(w),
				datastore.KeyFormatter{Format: "gql"},
				key,
				datastore.Entity{Key: datastore.FromDatastoreKey(key)},
				true,
			)
			if !errors.Is(err, errWrite) {
				t.Errorf("writeQueryResult() error = %v, want %v", err, errWrite)
			}
		})
	}
}
