package io

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/karupanerura/dutil/internal/command"
	"github.com/karupanerura/dutil/internal/datastore"
)

// The tests in this file write to a Datastore emulator. They are skipped unless
// DATASTORE_EMULATOR_HOST is set, which is also what keeps the client library
// away from Google Cloud: with it, the library talks to that host only and
// sends no credentials.

// emulator is one test's corner of the emulator: a namespace of its own, so
// that neither earlier runs nor other tests can influence what it reads back.
type emulator struct {
	t       *testing.T
	options DatastoreOptions
}

func newEmulator(t *testing.T) *emulator {
	t.Helper()

	host := os.Getenv("DATASTORE_EMULATOR_HOST")
	if host == "" {
		t.Skip("DATASTORE_EMULATOR_HOST is not set")
	}

	// These tests pass --force, so asking for confirmation would be a bug.
	origConfirm := confirm
	t.Cleanup(func() { confirm = origConfirm })
	confirm = func(prompt string) bool {
		t.Errorf("asked for confirmation %q despite --force", prompt)
		return false
	}

	return &emulator{t: t, options: DatastoreOptions{
		// Never a real project: the emulator accepts any project ID.
		ProjectID:    "dutil-test",
		EmulatorHost: host,
		Namespace:    "test-" + rand.Text(),
	}}
}

// run runs the mutation command named name with --force and input on stdin.
func (e *emulator) run(name, input string) error {
	e.t.Helper()

	var cmd mutationCommand
	switch name {
	case "insert":
		cmd = &InsertCommand{DatastoreOptions: e.options, Force: true, Silent: true}
	case "update":
		cmd = &UpdateCommand{DatastoreOptions: e.options, Force: true, Silent: true}
	case "upsert":
		cmd = &UpsertCommand{DatastoreOptions: e.options, Force: true, Silent: true}
	default:
		e.t.Fatalf("unknown mutation command %q", name)
	}
	return runMutation(e.t, cmd, input)
}

// dump returns what `dutil io query kind` prints for the test's namespace.
func (e *emulator) dump(kind string) string {
	e.t.Helper()

	var stdout bytes.Buffer
	cmd := &QueryCommand{DatastoreOptions: e.options, Kind: kind, KeyFormat: "json"}
	if err := cmd.Run(e.t.Context(), command.GlobalOptions{Stdout: &stdout}); err != nil {
		e.t.Fatalf("query %s: %v", kind, err)
	}
	return stdout.String()
}

// record builds a record of kind Task in the test's namespace. key is the rest
// of the key object and properties the property list, both as JSON.
func (e *emulator) record(key, properties string) string {
	record := `{"key":{"kind":"Task",` + key + `"namespace":"` + e.options.Namespace + `"}`
	if properties != "" {
		record += `,"properties":[` + properties + `]`
	}
	return record + "}\n"
}

// decodeDump decodes a dump into entities ordered by key.
func decodeDump(t *testing.T, dump string) []datastore.Entity {
	t.Helper()

	var entities []datastore.Entity
	decoder := datastore.NewJSONDecoder(strings.NewReader(dump))
	for {
		var entity datastore.Entity
		if err := decoder.Decode(&entity); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("%v in dump:\n%s", err, dump)
		}
		entities = append(entities, entity)
	}
	slices.SortFunc(entities, func(a, b datastore.Entity) int {
		return strings.Compare(a.Key.String(), b.Key.String())
	})
	return entities
}

// diffDumps compares what two dumps mean. Datastore keeps neither the order of
// the properties of an entity nor the UTC offset of a timestamp, so dumps of
// the same entities are not the same bytes.
func diffDumps(t *testing.T, want, got string) string {
	t.Helper()

	return cmp.Diff(decodeDump(t, want), decodeDump(t, got),
		cmpopts.SortSlices(func(a, b datastore.Property) bool { return a.Name < b.Name }),
	)
}

// dumpInNamespace returns the dump of the unit tests with every entity moved
// into the test's namespace.
func (e *emulator) dumpInNamespace() string {
	e.t.Helper()

	source, err := os.ReadFile("../../datastore/testdata/dump.jsonl")
	if err != nil {
		e.t.Fatal(err)
	}

	var dump strings.Builder
	for _, entity := range decodeDump(e.t, string(source)) {
		entity.Key.SetNamespace(e.options.Namespace)
		// Metadata is not part of a query result.
		entity.Metadata = nil
		// The emulator rejects an embedded entity with an incomplete key. dutil
		// leaves that decision to the server, see Entity.Validate.
		entity.Properties = slices.DeleteFunc(entity.Properties, func(p datastore.Property) bool {
			return p.Name == "embeddedWithIncompleteKey"
		})

		line, err := json.Marshal(&entity)
		if err != nil {
			e.t.Fatal(err)
		}
		dump.Write(line)
		dump.WriteByte('\n')
	}
	return dump.String()
}

// TestEmulator_DumpRoundTrip restores a dump with every command that can
// restore it, and expects the emulator to dump the very same records again.
func TestEmulator_DumpRoundTrip(t *testing.T) {
	for _, steps := range [][]string{
		{"insert", "update", "upsert"},
		{"upsert", "upsert", "update"},
	} {
		t.Run(strings.Join(steps, " then "), func(t *testing.T) {
			e := newEmulator(t)
			want := e.dumpInNamespace()

			input := want
			for _, step := range steps {
				if err := e.run(step, input); err != nil {
					t.Fatalf("%s: %v", step, err)
				}
				got := e.dump("Task")
				if diff := diffDumps(t, want, got); diff != "" {
					t.Fatalf("dump after %s differs from its input (-want +got):\n%s", step, diff)
				}
				// The next command reads what the emulator really dumped.
				input = got
			}
		})
	}
}

// TestEmulator_InvalidInputWritesNothing is the point of validating before
// writing: a valid record must not be written when a later record is invalid,
// even with --force.
func TestEmulator_InvalidInputWritesNothing(t *testing.T) {
	const stored = `{"type":"string","value":"stored","name":"state"}`
	const changed = `{"type":"string","value":"changed","name":"state"}`

	for _, name := range []string{"insert", "update", "upsert"} {
		t.Run(name, func(t *testing.T) {
			e := newEmulator(t)

			seed := e.record(`"id":1,`, stored)
			if err := e.run("insert", seed); err != nil {
				t.Fatalf("seed: %v", err)
			}

			valid := e.record(`"id":2,`, changed)
			if name == "update" {
				// Only an existing entity makes an update a valid mutation.
				valid = e.record(`"id":1,`, changed)
			}

			for invalidName, invalid := range map[string]string{
				"invalid value":  e.record(`"id":3,`, `{"type":"int","value":"1","name":"n"}`),
				"invalid key":    e.record(`"id":3,"name":"a",`, ""),
				"null record":    "null\n",
				"truncated JSON": `{"key":`,
			} {
				err := e.run(name, valid+invalid)
				if err == nil || !strings.HasPrefix(err.Error(), "invalid input: record 2") {
					t.Errorf("%s: error = %v, want one about record 2", invalidName, err)
				}
				if diff := cmp.Diff(seed, e.dump("Task")); diff != "" {
					t.Errorf("%s: stored entities changed (-want +got):\n%s", invalidName, diff)
				}
			}

			// The valid record alone is written, so the input above was rejected
			// for its second record and nothing else.
			if err := e.run(name, valid); err != nil {
				t.Fatalf("valid record alone: %v", err)
			}
			if got := e.dump("Task"); !strings.Contains(got, `"changed"`) {
				t.Errorf("valid record alone was not written, dump:\n%s", got)
			}
		})
	}
}

// TestEmulator_KeyCompleteness checks the operation-specific key rules against
// what Datastore does with the keys that pass them.
func TestEmulator_KeyCompleteness(t *testing.T) {
	const property = `{"type":"string","value":"v","name":"p"}`

	for _, name := range []string{"insert", "upsert"} {
		t.Run(name+" allocates an ID for an incomplete key", func(t *testing.T) {
			e := newEmulator(t)

			if err := e.run(name, e.record("", property)+e.record("", property)); err != nil {
				t.Fatal(err)
			}

			ids := map[int64]bool{}
			for _, entity := range decodeDump(t, e.dump("Task")) {
				if entity.Key.Incomplete() {
					t.Errorf("stored key %s is incomplete", entity.Key)
				}
				ids[entity.Key.ID] = true
			}
			if len(ids) != 2 {
				t.Errorf("stored %d entities with distinct IDs, want 2", len(ids))
			}
		})
	}

	t.Run("update rejects an incomplete key", func(t *testing.T) {
		e := newEmulator(t)

		err := e.run("update", e.record("", property))
		if want := "invalid input: record 1, key: must have an id or a name to update an entity"; err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
		if got := e.dump("Task"); got != "" {
			t.Errorf("update stored entities:\n%s", got)
		}
	})

	t.Run("insert does not overwrite", func(t *testing.T) {
		e := newEmulator(t)

		seed := e.record(`"id":1,`, property)
		if err := e.run("insert", seed); err != nil {
			t.Fatal(err)
		}
		if err := e.run("insert", e.record(`"id":2,`, property)+e.record(`"id":1,`, "")); err == nil {
			t.Error("inserting an existing key succeeded")
		}
		if diff := cmp.Diff(seed, e.dump("Task")); diff != "" {
			t.Errorf("a failed insert changed stored entities (-want +got):\n%s", diff)
		}
	})

	t.Run("update does not create", func(t *testing.T) {
		e := newEmulator(t)

		if err := e.run("update", e.record(`"id":1,`, property)); err == nil {
			t.Error("updating a missing entity succeeded")
		}
		if got := e.dump("Task"); got != "" {
			t.Errorf("a failed update stored entities:\n%s", got)
		}
	})
}
