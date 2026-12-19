package io

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	clouddatastore "cloud.google.com/go/datastore"

	"github.com/karupanerura/dutil/internal/command"
)

type lookupRecord struct {
	Key struct {
		Name string `json:"name"`
	} `json:"key"`
	Metadata *struct {
		Version int64
	} `json:"metadata"`
}

// newEmulatorLookupCommand returns a LookupCommand and a client that work in a
// namespace of their own on the Datastore emulator.
func newEmulatorLookupCommand(t *testing.T) (*LookupCommand, *clouddatastore.Client, string) {
	t.Helper()

	host := os.Getenv("DATASTORE_EMULATOR_HOST")
	if host == "" {
		t.Skip("DATASTORE_EMULATOR_HOST is not set")
	}
	projectID := os.Getenv("DATASTORE_PROJECT_ID")
	if projectID == "" {
		projectID = "dutil-test"
	}
	// Namespaces allow only letters, digits, '.', '_' and '-'.
	namespace := fmt.Sprintf("lookup-%d", time.Now().UnixNano())

	client, err := clouddatastore.NewClient(t.Context(), projectID)
	if err != nil {
		t.Fatalf("create Datastore client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	cmd := &LookupCommand{DatastoreOptions: DatastoreOptions{
		ProjectID:    projectID,
		Namespace:    namespace,
		EmulatorHost: host,
	}}
	return cmd, client, namespace
}

func putTask(t *testing.T, client *clouddatastore.Client, namespace, name string) {
	t.Helper()

	key := clouddatastore.NameKey("Task", name, nil)
	key.Namespace = namespace
	if _, err := client.Put(t.Context(), key, &struct{ Done bool }{Done: true}); err != nil {
		t.Fatalf("put %s: %v", name, err)
	}
}

func runLookup(t *testing.T, cmd *LookupCommand) []string {
	t.Helper()

	var out bytes.Buffer
	if err := cmd.Run(t.Context(), command.GlobalOptions{Stdout: &out}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
}

func decodeLookupRecord(t *testing.T, line string) *lookupRecord {
	t.Helper()

	var rec *lookupRecord
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		t.Fatalf("decode %q: %v", line, err)
	}
	return rec
}

func TestLookupCommand_MissingEntityWithMetadata(t *testing.T) {
	cmd, client, namespace := newEmulatorLookupCommand(t)
	putTask(t, client, namespace, "found")

	cmd.Keys = []string{`KEY(Task, "found")`, `KEY(Task, "missing")`}
	cmd.WithMetadata = true
	lines := runLookup(t, cmd)

	if len(lines) != 2 {
		t.Fatalf("got %d records, want 2: %q", len(lines), lines)
	}
	if found := decodeLookupRecord(t, lines[0]); found == nil || found.Key.Name != "found" || found.Metadata == nil {
		t.Errorf("record 1 = %s, want the found entity with metadata", lines[0])
	}
	if lines[1] != "null" {
		t.Errorf("record 2 = %s, want null", lines[1])
	}
}

func TestLookupCommand_MoreThan1000Keys(t *testing.T) {
	const numKeys = 2001
	foundAt := map[int]bool{0: true, 999: true, 1000: true, 2000: true}

	for _, withMetadata := range []bool{false, true} {
		t.Run(fmt.Sprintf("withMetadata=%v", withMetadata), func(t *testing.T) {
			cmd, client, namespace := newEmulatorLookupCommand(t)
			for i := range foundAt {
				putTask(t, client, namespace, fmt.Sprintf("task%04d", i))
			}

			cmd.Keys = make([]string, numKeys)
			for i := range cmd.Keys {
				cmd.Keys[i] = fmt.Sprintf(`KEY(Task, "task%04d")`, i)
			}
			cmd.WithMetadata = withMetadata
			lines := runLookup(t, cmd)

			if len(lines) != numKeys {
				t.Fatalf("got %d records, want %d", len(lines), numKeys)
			}
			for i, line := range lines {
				if !foundAt[i] {
					if line != "null" {
						t.Errorf("record %d = %s, want null", i+1, line)
					}
					continue
				}
				rec := decodeLookupRecord(t, line)
				if want := fmt.Sprintf("task%04d", i); rec == nil || rec.Key.Name != want {
					t.Errorf("record %d = %s, want key %s", i+1, line, want)
					continue
				}
				if withMetadata && rec.Metadata == nil {
					t.Errorf("record %d = %s, want metadata", i+1, line)
				}
			}
		})
	}
}
