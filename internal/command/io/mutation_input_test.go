package io

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	clouddatastore "cloud.google.com/go/datastore"
	"google.golang.org/api/option"

	"github.com/karupanerura/dutil/internal/command"
	"github.com/karupanerura/dutil/internal/datastore"
)

// errClientCreated is what the stubbed client factory returns: a command that
// fails with it accepted its whole input and went on to talk to Datastore.
var errClientCreated = errors.New("stub: datastore client created")

// sideEffects counts what a command did besides reading its input.
type sideEffects struct {
	clients       int
	confirmations int
}

// stubSideEffects replaces client creation and confirmation for one test, so
// that commands under test can never reach a Datastore or a terminal. Tests
// using it must not run in parallel.
func stubSideEffects(t *testing.T, newClient func(context.Context) (*datastore.Client, error)) *sideEffects {
	t.Helper()

	effects := &sideEffects{}
	origNewClient, origConfirm := newDatastoreClient, confirm
	t.Cleanup(func() {
		newDatastoreClient, confirm = origNewClient, origConfirm
	})
	newDatastoreClient = func(ctx context.Context, _ datastore.Options) (*datastore.Client, error) {
		effects.clients++
		return newClient(ctx)
	}
	confirm = func(string) bool {
		effects.confirmations++
		return false
	}
	return effects
}

func failingClient(context.Context) (*datastore.Client, error) {
	return nil, errClientCreated
}

// unusedClient returns a client that connects lazily and is never used by a
// command that rejects its input or is denied confirmation.
func unusedClient(ctx context.Context) (*datastore.Client, error) {
	return clouddatastore.NewClient(ctx, "dutil-test", option.WithoutAuthentication())
}

type mutationCommand interface {
	Run(context.Context, command.GlobalOptions) error
}

var mutationCommands = []struct {
	name string
	new  func(force bool) mutationCommand
}{
	{name: "insert", new: func(force bool) mutationCommand { return &InsertCommand{Force: force, Silent: true} }},
	{name: "update", new: func(force bool) mutationCommand { return &UpdateCommand{Force: force, Silent: true} }},
	{name: "upsert", new: func(force bool) mutationCommand { return &UpsertCommand{Force: force, Silent: true} }},
}

// runMutation runs cmd with input on stdin and reports a panic as a failure
// instead of taking the test binary down.
func runMutation(t *testing.T, cmd mutationCommand, input string) (err error) {
	t.Helper()

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("command panicked: %v", r)
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return cmd.Run(t.Context(), command.GlobalOptions{Stdin: strings.NewReader(input)})
}

const (
	validRecord = `{"key":{"kind":"Task","id":1},"properties":[{"name":"done","type":"bool","value":false}]}`
	validKey    = `"key":{"kind":"Task","id":2}`
)

// withProperties builds a record with a valid key and the given properties.
func withProperties(properties string) string {
	return `{` + validKey + `,"properties":[` + properties + `]}`
}

// invalidRecords are records that every mutation command must reject. where is
// the location that the error must report after the record number.
var invalidRecords = []struct {
	name   string
	record string
	where  string
}{
	// The record itself.
	{name: "null record", record: `null`},
	{name: "array record", record: `[]`},
	{name: "string record", record: `"Task"`},
	{name: "number record", record: `1`},
	{name: "boolean record", record: `true`},

	// The entity key.
	{name: "no key", record: `{}`, where: "key"},
	{name: "no key with properties", record: `{"properties":[]}`, where: "key"},
	{name: "null key", record: `{"key":null}`, where: "key"},
	{name: "key is not an object", record: `{"key":"Task"}`, where: "key"},
	{name: "kind is not a string", record: `{"key":{"kind":1,"id":1}}`, where: "key.kind"},
	{name: "id is not a number", record: `{"key":{"kind":"Task","id":"1"}}`, where: "key.id"},
	{name: "id is not an integer", record: `{"key":{"kind":"Task","id":1.5}}`, where: "key.id"},
	{name: "name is not a string", record: `{"key":{"kind":"Task","name":1}}`, where: "key.name"},
	{name: "namespace is not a string", record: `{"key":{"kind":"Task","id":1,"namespace":1}}`, where: "key.namespace"},
	{name: "parent is not an object", record: `{"key":{"kind":"Task","id":1,"parent":"List"}}`, where: "key.parent"},
	{name: "no kind", record: `{"key":{"id":1}}`, where: "key.kind"},
	{name: "empty kind", record: `{"key":{"kind":"","id":1}}`, where: "key.kind"},
	{name: "both id and name", record: `{"key":{"kind":"Task","id":1,"name":"a"}}`, where: "key"},
	{name: "incomplete parent", record: `{"key":{"kind":"Task","id":1,"parent":{"kind":"List"}}}`, where: "key.parent"},
	{name: "parent without kind", record: `{"key":{"kind":"Task","id":1,"parent":{"id":1}}}`, where: "key.parent.kind"},
	{name: "incomplete grandparent", record: `{"key":{"kind":"Task","id":1,"parent":{"kind":"List","id":1,"parent":{"kind":"Owner"}}}}`, where: "key.parent.parent"},
	{name: "parent without the namespace", record: `{"key":{"kind":"Task","id":1,"namespace":"ns","parent":{"kind":"List","id":1}}}`, where: "key.parent.namespace"},
	{name: "parent in another namespace", record: `{"key":{"kind":"Task","id":1,"namespace":"ns","parent":{"kind":"List","id":1,"namespace":"other"}}}`, where: "key.parent.namespace"},
	{name: "only the parent has a namespace", record: `{"key":{"kind":"Task","id":1,"parent":{"kind":"List","id":1,"namespace":"ns"}}}`, where: "key.parent.namespace"},
	{name: "grandparent in another namespace", record: `{"key":{"kind":"Task","id":1,"namespace":"ns","parent":{"kind":"List","id":1,"namespace":"ns","parent":{"kind":"Owner","id":1,"namespace":"other"}}}}`, where: "key.parent.parent.namespace"},

	// The metadata, which is read although it is never written.
	{name: "metadata is not an object", record: `{` + validKey + `,"metadata":1}`, where: "metadata"},
	{name: "metadata version is not a number", record: `{` + validKey + `,"metadata":{"Version":"2"}}`, where: "metadata.Version"},

	// The property list.
	{name: "properties is not an array", record: `{` + validKey + `,"properties":{"a":1}}`, where: "properties"},
	{name: "null property", record: withProperties(`null`), where: "properties[0]"},
	{name: "property is not an object", record: withProperties(`1`), where: "properties[0]"},
	{name: "no property name", record: withProperties(`{"type":"int","value":1}`), where: "properties[0].name"},
	{name: "empty property name", record: withProperties(`{"name":"","type":"int","value":1}`), where: "properties[0].name"},
	{name: "property name is not a string", record: withProperties(`{"name":1,"type":"int","value":1}`), where: "properties[0].name"},
	{name: "duplicate property name", record: withProperties(`{"name":"a","type":"int","value":1},{"name":"b","type":"int","value":2},{"name":"a","type":"int","value":3}`), where: "properties[2].name"},
	{name: "reserved property name", record: withProperties(`{"name":"__key__","type":"int","value":1}`), where: "properties[0].name"},
	{name: "noIndex is not a boolean", record: withProperties(`{"name":"a","noIndex":"true","type":"int","value":1}`), where: "properties[0].noIndex"},

	// The declared type and its value.
	{name: "no type", record: withProperties(`{"name":"a","value":1}`), where: "properties[0].type"},
	{name: "unknown type", record: withProperties(`{"name":"a","type":"integer","value":1}`), where: "properties[0].type"},
	{name: "type is not a string", record: withProperties(`{"name":"a","type":1,"value":1}`), where: "properties[0].type"},
	{name: "no value", record: withProperties(`{"name":"a","type":"int"}`), where: "properties[0].value"},
	{name: "null as array", record: withProperties(`{"name":"a","type":"array","value":null}`), where: "properties[0].value"},
	{name: "null as blob", record: withProperties(`{"name":"a","type":"blob","value":null}`), where: "properties[0].value"},
	{name: "null as bool", record: withProperties(`{"name":"a","type":"bool","value":null}`), where: "properties[0].value"},
	{name: "null as timestamp", record: withProperties(`{"name":"a","type":"timestamp","value":null}`), where: "properties[0].value"},
	{name: "null as entity", record: withProperties(`{"name":"a","type":"entity","value":null}`), where: "properties[0].value"},
	{name: "null as float", record: withProperties(`{"name":"a","type":"float","value":null}`), where: "properties[0].value"},
	{name: "null as geo", record: withProperties(`{"name":"a","type":"geo","value":null}`), where: "properties[0].value"},
	{name: "null as int", record: withProperties(`{"name":"a","type":"int","value":null}`), where: "properties[0].value"},
	{name: "null as key", record: withProperties(`{"name":"a","type":"key","value":null}`), where: "properties[0].value"},
	{name: "null as string", record: withProperties(`{"name":"a","type":"string","value":null}`), where: "properties[0].value"},
	{name: "value for null type", record: withProperties(`{"name":"a","type":"null","value":0}`), where: "properties[0].value"},
	{name: "object as array", record: withProperties(`{"name":"a","type":"array","value":{}}`), where: "properties[0].value"},
	{name: "number as blob", record: withProperties(`{"name":"a","type":"blob","value":1}`), where: "properties[0].value"},
	{name: "blob is not base64", record: withProperties(`{"name":"a","type":"blob","value":"!!"}`), where: "properties[0].value"},
	{name: "string as bool", record: withProperties(`{"name":"a","type":"bool","value":"true"}`), where: "properties[0].value"},
	{name: "number as timestamp", record: withProperties(`{"name":"a","type":"timestamp","value":1700000000}`), where: "properties[0].value"},
	{name: "timestamp is not RFC 3339", record: withProperties(`{"name":"a","type":"timestamp","value":"2024-01-02 03:04:05"}`), where: "properties[0].value"},
	{name: "string as entity", record: withProperties(`{"name":"a","type":"entity","value":"x"}`), where: "properties[0].value"},
	{name: "string as float", record: withProperties(`{"name":"a","type":"float","value":"1.5"}`), where: "properties[0].value"},
	{name: "float out of range", record: withProperties(`{"name":"a","type":"float","value":1e999}`), where: "properties[0].value"},
	{name: "string as int", record: withProperties(`{"name":"a","type":"int","value":"1"}`), where: "properties[0].value"},
	{name: "fraction as int", record: withProperties(`{"name":"a","type":"int","value":1.5}`), where: "properties[0].value"},
	{name: "int out of range", record: withProperties(`{"name":"a","type":"int","value":9223372036854775808}`), where: "properties[0].value"},
	{name: "number as string", record: withProperties(`{"name":"a","type":"string","value":1}`), where: "properties[0].value"},

	// Geographic points.
	{name: "array as geo", record: withProperties(`{"name":"a","type":"geo","value":[1,2]}`), where: "properties[0].value"},
	{name: "geo without lat", record: withProperties(`{"name":"a","type":"geo","value":{"lng":1}}`), where: "properties[0].value.lat"},
	{name: "geo without lng", record: withProperties(`{"name":"a","type":"geo","value":{"lat":1}}`), where: "properties[0].value.lng"},
	{name: "geo with null lng", record: withProperties(`{"name":"a","type":"geo","value":{"lat":1,"lng":null}}`), where: "properties[0].value.lng"},
	{name: "geo lat is not a number", record: withProperties(`{"name":"a","type":"geo","value":{"lat":"1","lng":1}}`), where: "properties[0].value.lat"},
	{name: "geo lat too large", record: withProperties(`{"name":"a","type":"geo","value":{"lat":90.5,"lng":0}}`), where: "properties[0].value.lat"},
	{name: "geo lat too small", record: withProperties(`{"name":"a","type":"geo","value":{"lat":-91,"lng":0}}`), where: "properties[0].value.lat"},
	{name: "geo lng too large", record: withProperties(`{"name":"a","type":"geo","value":{"lat":0,"lng":180.5}}`), where: "properties[0].value.lng"},
	{name: "geo lng too small", record: withProperties(`{"name":"a","type":"geo","value":{"lat":0,"lng":-181}}`), where: "properties[0].value.lng"},

	// Key values.
	{name: "string as key", record: withProperties(`{"name":"a","type":"key","value":"KEY(Task, 1)"}`), where: "properties[0].value"},
	{name: "incomplete key value", record: withProperties(`{"name":"a","type":"key","value":{"kind":"Task"}}`), where: "properties[0].value"},
	{name: "key value without kind", record: withProperties(`{"name":"a","type":"key","value":{"id":1}}`), where: "properties[0].value.kind"},
	{name: "key value with id and name", record: withProperties(`{"name":"a","type":"key","value":{"kind":"Task","id":1,"name":"a"}}`), where: "properties[0].value"},
	{name: "key value with incomplete parent", record: withProperties(`{"name":"a","type":"key","value":{"kind":"Task","id":1,"parent":{"kind":"List"}}}`), where: "properties[0].value.parent"},
	{name: "key value with mixed namespaces", record: withProperties(`{"name":"a","type":"key","value":{"kind":"Task","id":1,"parent":{"kind":"List","id":1,"namespace":"ns"}}}`), where: "properties[0].value.parent.namespace"},

	// Arrays.
	{name: "null array element", record: withProperties(`{"name":"a","type":"array","value":[null]}`), where: "properties[0].value[0]"},
	{name: "array element is not an object", record: withProperties(`{"name":"a","type":"array","value":[1]}`), where: "properties[0].value[0]"},
	{name: "array element without type", record: withProperties(`{"name":"a","type":"array","value":[{"value":1}]}`), where: "properties[0].value[0].type"},
	{name: "array element of the wrong type", record: withProperties(`{"name":"a","type":"array","value":[{"type":"int","value":1},{"type":"int","value":"x"}]}`), where: "properties[0].value[1].value"},
	{name: "null array element value", record: withProperties(`{"name":"a","type":"array","value":[{"type":"int","value":null}]}`), where: "properties[0].value[0].value"},
	{name: "array directly in an array", record: withProperties(`{"name":"a","type":"array","value":[{"type":"int","value":1},{"type":"array","value":[]}]}`), where: "properties[0].value[1]"},
	{name: "invalid geo in an array", record: withProperties(`{"name":"a","type":"array","value":[{"type":"geo","value":{"lat":91,"lng":0}}]}`), where: "properties[0].value[0].value.lat"},
	{name: "incomplete key in an array", record: withProperties(`{"name":"a","type":"array","value":[{"type":"key","value":{"kind":"Task"}}]}`), where: "properties[0].value[0].value"},

	// Embedded entities.
	{name: "embedded property of the wrong type", record: withProperties(`{"name":"a","type":"entity","value":[{"name":"b","type":"int","value":"x"}]}`), where: "properties[0].value[0].value"},
	{name: "embedded property without name", record: withProperties(`{"name":"a","type":"entity","value":[{"type":"int","value":1}]}`), where: "properties[0].value[0].name"},
	{name: "duplicate embedded property name", record: withProperties(`{"name":"a","type":"entity","value":[{"name":"b","type":"int","value":1},{"name":"b","type":"int","value":2}]}`), where: "properties[0].value[1].name"},
	{name: "embedded key without kind", record: withProperties(`{"name":"a","type":"entity","value":{"key":{},"properties":[]}}`), where: "properties[0].value.key.kind"},
	{name: "embedded key is not an object", record: withProperties(`{"name":"a","type":"entity","value":{"key":"Task","properties":[]}}`), where: "properties[0].value.key"},
	{name: "embedded key with incomplete parent", record: withProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"Task","parent":{"kind":"List"}},"properties":[]}}`), where: "properties[0].value.key.parent"},
	{name: "embedded key with mixed namespaces", record: withProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"Task","namespace":"ns","parent":{"kind":"List","id":1}},"properties":[]}}`), where: "properties[0].value.key.parent.namespace"},
	{name: "keyed embedded properties is not an array", record: withProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"Task"},"properties":{}}}`), where: "properties[0].value.properties"},
	{name: "keyed embedded property of the wrong type", record: withProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"Task"},"properties":[{"name":"b","type":"string","value":1}]}}`), where: "properties[0].value.properties[0].value"},
	{name: "duplicate keyed embedded property name", record: withProperties(`{"name":"a","type":"entity","value":{"properties":[{"name":"b","type":"int","value":1},{"name":"b","type":"int","value":2}]}}`), where: "properties[0].value.properties[1].name"},
	{name: "array in an array through an embedded entity", record: withProperties(`{"name":"a","type":"array","value":[{"type":"int","value":1},{"type":"entity","value":{"properties":[{"name":"b","type":"array","value":[{"type":"array","value":[]}]}]}}]}`), where: "properties[0].value[1].value.properties[0].value[0]"},
	{name: "deeply nested value of the wrong type", record: withProperties(`{"name":"a","type":"array","value":[{"type":"int","value":1},{"type":"entity","value":{"properties":[{"name":"b","type":"array","value":[{"type":"int","value":"x"}]}]}}]}`), where: "properties[0].value[1].value.properties[0].value[0].value"},

	// A later property, to make sure indexes are not always zero.
	{name: "second property of the wrong type", record: withProperties(`{"name":"a","type":"int","value":1},{"name":"b","type":"bool","value":1}`), where: "properties[1].value"},
}

func wantLocation(record int, where string) string {
	if where == "" {
		return fmt.Sprintf("record %d:", record)
	}
	return fmt.Sprintf("record %d, %s:", record, where)
}

// TestMutationCommands_InvalidRecord feeds every mutation command a valid
// record followed by an invalid one. The command must report where the invalid
// record is wrong and must not have created a client or asked for confirmation,
// whether or not --force is given.
func TestMutationCommands_InvalidRecord(t *testing.T) {
	for _, mc := range mutationCommands {
		for _, force := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/force=%t", mc.name, force), func(t *testing.T) {
				for _, tt := range invalidRecords {
					t.Run(tt.name, func(t *testing.T) {
						effects := stubSideEffects(t, failingClient)

						err := runMutation(t, mc.new(force), validRecord+"\n"+tt.record+"\n")
						if err == nil {
							t.Fatal("Run() succeeded, want an error")
						}
						if want := wantLocation(2, tt.where); !strings.Contains(err.Error(), want) {
							t.Errorf("Run() error = %q, want it to contain %q", err, want)
						}
						if effects.clients != 0 {
							t.Errorf("created %d Datastore clients before rejecting the input, want 0", effects.clients)
						}
						if effects.confirmations != 0 {
							t.Errorf("asked for confirmation %d times before rejecting the input, want 0", effects.confirmations)
						}
					})
				}
			})
		}
	}
}

// TestMutationCommands_MalformedJSON covers input that is not a sequence of
// JSON values at all: the error must give the record number and the byte
// offset of the problem in the whole input.
func TestMutationCommands_MalformedJSON(t *testing.T) {
	prefix := validRecord + "\n"
	tests := []struct {
		name       string
		rest       string
		wantRecord int
		wantOffset int
	}{
		{name: "invalid character", rest: `!`, wantRecord: 2, wantOffset: len(prefix)},
		{name: "invalid character inside a record", rest: `{"key":!}`, wantRecord: 2, wantOffset: len(prefix) + len(`{"key":`)},
		{name: "truncated record", rest: `{"key":{"kind":"Task",`, wantRecord: 2, wantOffset: len(prefix) + len(`{"key":{"kind":"Task",`)},
		{name: "truncated string", rest: `{"key":{"kind":"Ta`, wantRecord: 2, wantOffset: len(prefix) + len(`{"key":{"kind":"Ta`)},
		{name: "text after a record", rest: validRecord + ` garbage`, wantRecord: 3, wantOffset: len(prefix) + len(validRecord) + 1},
		{name: "duplicate member name", rest: `{"key":{"kind":"Task","id":2},"key":{"kind":"Task","id":3}}`, wantRecord: 2, wantOffset: len(prefix) + len(`{"key":{"kind":"Task","id":2},`)},
		{name: "duplicate member name in a nested value", rest: withProperties(`{"name":"a","type":"array","value":[{"type":"int","value":1,"value":2}]}`), wantRecord: 2, wantOffset: len(prefix) + len(`{`+validKey+`,"properties":[{"name":"a","type":"array","value":[{"type":"int","value":1,`)},
		{name: "member names that differ only in case in a nested value", rest: withProperties(`{"name":"a","type":"geo","value":{"lat":1,"LAT":2,"lng":3}}`), wantRecord: 2, wantOffset: len(prefix) + len(`{`+validKey+`,"properties":[{"name":"a","type":"geo","value":{"lat":1,`)},
		{name: "truncated null instead of a property", rest: `{` + validKey + `,"properties":[nul`, wantRecord: 2, wantOffset: len(prefix) + len(`{`+validKey+`,"properties":[nul`)},
		{name: "invalid literal instead of a property", rest: `{` + validKey + `,"properties":[nope]}`, wantRecord: 2, wantOffset: len(prefix) + len(`{`+validKey+`,"properties":[n`)},
		{name: "invalid UTF-8", rest: withProperties("{\"name\":\"a\",\"type\":\"string\",\"value\":\"\xff\"}"), wantRecord: 2, wantOffset: len(prefix) + len(`{`+validKey+`,"properties":[{"name":"a","type":"string","value":"`)},
	}

	for _, mc := range mutationCommands {
		for _, force := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/force=%t", mc.name, force), func(t *testing.T) {
				for _, tt := range tests {
					t.Run(tt.name, func(t *testing.T) {
						effects := stubSideEffects(t, failingClient)

						err := runMutation(t, mc.new(force), prefix+tt.rest)
						if err == nil {
							t.Fatal("Run() succeeded, want an error")
						}
						if want := fmt.Sprintf("record %d, offset %d:", tt.wantRecord, tt.wantOffset); !strings.Contains(err.Error(), want) {
							t.Errorf("Run() error = %q, want it to contain %q", err, want)
						}
						if effects.clients != 0 || effects.confirmations != 0 {
							t.Errorf("created %d clients and asked for confirmation %d times before rejecting the input, want none", effects.clients, effects.confirmations)
						}
					})
				}
			})
		}
	}
}

// TestMutationCommands_InvalidRecordDoesNotPanic reproduces the crashes: the
// client can be created here, so nothing but input validation stands between
// these records and the code that dereferences them.
func TestMutationCommands_InvalidRecordDoesNotPanic(t *testing.T) {
	records := []struct {
		name   string
		record string
	}{
		{name: "null record", record: `null`},
		{name: "no key", record: `{"properties":[]}`},
		{name: "null key value", record: withProperties(`{"name":"a","type":"key","value":null}`)},
	}

	for _, mc := range mutationCommands {
		t.Run(mc.name, func(t *testing.T) {
			for _, tt := range records {
				t.Run(tt.name, func(t *testing.T) {
					stubSideEffects(t, unusedClient)

					err := runMutation(t, mc.new(false), tt.record)
					if err == nil {
						t.Fatal("Run() succeeded, want an error")
					}
					if !strings.Contains(err.Error(), "record 1") {
						t.Errorf("Run() error = %q, want it to name record 1", err)
					}
				})
			}
		})
	}
}

// TestMutationCommands_KeyCompleteness covers the one rule that depends on the
// operation: insert and upsert may leave the ID to Datastore, update may not.
func TestMutationCommands_KeyCompleteness(t *testing.T) {
	tests := []struct {
		name         string
		record       string
		wantAccepted map[string]bool
	}{
		{
			name:         "complete key with id",
			record:       `{"key":{"kind":"Task","id":1}}`,
			wantAccepted: map[string]bool{"insert": true, "update": true, "upsert": true},
		},
		{
			name:         "complete key with name",
			record:       `{"key":{"kind":"Task","name":"a","namespace":"ns"}}`,
			wantAccepted: map[string]bool{"insert": true, "update": true, "upsert": true},
		},
		{
			name:         "incomplete key",
			record:       `{"key":{"kind":"Task"}}`,
			wantAccepted: map[string]bool{"insert": true, "update": false, "upsert": true},
		},
		{
			name:         "incomplete key with zero id",
			record:       `{"key":{"kind":"Task","id":0,"name":""}}`,
			wantAccepted: map[string]bool{"insert": true, "update": false, "upsert": true},
		},
		{
			name:         "incomplete key under a complete parent",
			record:       `{"key":{"kind":"Task","namespace":"ns","parent":{"kind":"List","name":"a","namespace":"ns"}}}`,
			wantAccepted: map[string]bool{"insert": true, "update": false, "upsert": true},
		},
	}

	for _, mc := range mutationCommands {
		for _, force := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/force=%t", mc.name, force), func(t *testing.T) {
				for _, tt := range tests {
					t.Run(tt.name, func(t *testing.T) {
						effects := stubSideEffects(t, failingClient)

						err := runMutation(t, mc.new(force), validRecord+"\n"+tt.record+"\n")
						if tt.wantAccepted[mc.name] {
							if !errors.Is(err, errClientCreated) {
								t.Fatalf("Run() error = %v, want the input to be accepted", err)
							}
							return
						}
						if err == nil || errors.Is(err, errClientCreated) {
							t.Fatalf("Run() error = %v, want the incomplete key to be rejected", err)
						}
						if want := wantLocation(2, "key"); !strings.Contains(err.Error(), want) {
							t.Errorf("Run() error = %q, want it to contain %q", err, want)
						}
						if effects.clients != 0 || effects.confirmations != 0 {
							t.Errorf("created %d clients and asked for confirmation %d times before rejecting the input, want none", effects.clients, effects.confirmations)
						}
					})
				}
			})
		}
	}
}

// TestMutationCommands_AcceptDumpOutput feeds the output of the read commands
// back to every mutation command: all of it must pass validation.
func TestMutationCommands_AcceptDumpOutput(t *testing.T) {
	dump, err := os.ReadFile("../../datastore/testdata/dump.jsonl")
	if err != nil {
		t.Fatal(err)
	}

	for _, mc := range mutationCommands {
		t.Run(mc.name, func(t *testing.T) {
			effects := stubSideEffects(t, failingClient)

			if err := runMutation(t, mc.new(true), string(dump)); !errors.Is(err, errClientCreated) {
				t.Fatalf("Run() error = %v, want the dump to be accepted", err)
			}
			if effects.clients != 1 {
				t.Errorf("created %d Datastore clients, want 1", effects.clients)
			}
		})
	}
}

// TestMutationCommands_EmptyInput keeps empty input a no-op that still asks
// before doing anything.
func TestMutationCommands_EmptyInput(t *testing.T) {
	for _, mc := range mutationCommands {
		t.Run(mc.name, func(t *testing.T) {
			effects := stubSideEffects(t, unusedClient)

			err := runMutation(t, mc.new(false), " \n")
			if err == nil || !strings.Contains(err.Error(), "aborted") {
				t.Fatalf("Run() error = %v, want the denied confirmation to abort", err)
			}
			if effects.confirmations != 1 {
				t.Errorf("asked for confirmation %d times, want 1", effects.confirmations)
			}
		})
	}
}
