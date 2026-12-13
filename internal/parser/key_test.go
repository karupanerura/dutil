package parser_test

import (
	"testing"

	"github.com/karupanerura/dutil/internal/parser"
)

func TestKeyParser_ParseKey_EmptyInput(t *testing.T) {
	t.Parallel()

	// An empty string used to slip through ParseEncodedProtoKey as a nil key
	// with a nil error, which panicked later in Keys.ToDatastore.
	p := &parser.KeyParser{}
	key, err := p.ParseKey("")
	if err == nil {
		t.Fatalf("ParseKey(%q) = %v, want an error", "", key)
	}
}
