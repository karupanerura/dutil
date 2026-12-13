package io

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/karupanerura/dutil/internal/datastore"
)

// TestReadMutationInput_DumpRoundTrip follows dump output through the whole
// write path short of the network: read as mutation input, convert to the
// values handed to the client library, and load those back the way the read
// commands do. The result must be the dump again.
func TestReadMutationInput_DumpRoundTrip(t *testing.T) {
	t.Parallel()

	dump, err := os.ReadFile("../../datastore/testdata/dump.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(dump)), "\n")

	for _, m := range []mutation{mutationInsert, mutationUpdate, mutationUpsert} {
		entities, err := readMutationInput(strings.NewReader(string(dump)), m)
		if err != nil {
			t.Fatalf("mutation %d: %v", m, err)
		}
		if len(entities) != len(lines) {
			t.Fatalf("mutation %d: read %d entities, want %d", m, len(entities), len(lines))
		}

		for i, entity := range entities {
			properties, err := entity.Save()
			if err != nil {
				t.Fatal(err)
			}
			var loaded datastore.Entity
			if err := loaded.LoadKey(entity.Key.ToDatastore()); err != nil {
				t.Fatal(err)
			}
			if err := loaded.Load(properties); err != nil {
				t.Fatal(err)
			}
			// Metadata is read-only: lookup reports it, writes ignore it.
			loaded.Metadata = entity.Metadata

			got, err := json.Marshal(&loaded)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(lines[i], string(got)); diff != "" {
				t.Errorf("mutation %d, record %d changed in a round trip (-want +got):\n%s", m, i+1, diff)
			}
		}
	}
}

func TestReadMutationInput_Errors(t *testing.T) {
	t.Parallel()

	const valid = `{"key":{"kind":"Task","id":1}}` + "\n"

	t.Run("invalid field", func(t *testing.T) {
		t.Parallel()

		entities, err := readMutationInput(strings.NewReader(valid+valid+`{"key":{"kind":"Task","id":1,"name":"a"}}`), mutationUpsert)
		if entities != nil {
			t.Errorf("returned %d entities along with an error, want none", len(entities))
		}
		fieldErr, ok := errors.AsType[*datastore.FieldError](err)
		if !ok {
			t.Fatalf("error = %v (%T), want a *datastore.FieldError", err, err)
		}
		if fieldErr.Record != 3 || fieldErr.Path != "key" {
			t.Errorf("error located at record %d, path %q; want record 3, path \"key\"", fieldErr.Record, fieldErr.Path)
		}
		if want := "invalid input: record 3, key: id and name are mutually exclusive"; err.Error() != want {
			t.Errorf("error = %q, want %q", err, want)
		}
	})

	t.Run("null record", func(t *testing.T) {
		t.Parallel()

		_, err := readMutationInput(strings.NewReader(valid+`null`), mutationInsert)
		if want := "invalid input: record 2: expected entity object, got null"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("incomplete key for update", func(t *testing.T) {
		t.Parallel()

		_, err := readMutationInput(strings.NewReader(valid+`{"key":{"kind":"Task"}}`), mutationUpdate)
		if want := "invalid input: record 2, key: must have an id or a name to update an entity"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("malformed JSON", func(t *testing.T) {
		t.Parallel()

		entities, err := readMutationInput(strings.NewReader(valid+`{"key":`), mutationInsert)
		if entities != nil {
			t.Errorf("returned %d entities along with an error, want none", len(entities))
		}
		syntaxErr, ok := errors.AsType[*datastore.JSONSyntaxError](err)
		if !ok {
			t.Fatalf("error = %v (%T), want a *datastore.JSONSyntaxError", err, err)
		}
		if want := int64(len(valid) + len(`{"key":`)); syntaxErr.Record != 2 || syntaxErr.Offset != want {
			t.Errorf("error located at record %d, offset %d; want record 2, offset %d", syntaxErr.Record, syntaxErr.Offset, want)
		}
	})

	t.Run("empty input", func(t *testing.T) {
		t.Parallel()

		entities, err := readMutationInput(strings.NewReader("\n"), mutationUpdate)
		if err != nil || len(entities) != 0 {
			t.Errorf("readMutationInput() = %d entities, %v; want none and no error", len(entities), err)
		}
	})
}
