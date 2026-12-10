package io

import (
	"context"
	"encoding/json"
	"github.com/karupanerura/dutil/internal/command"
	"reflect"
	"strings"
	"testing"
)

func TestMutationInput(t *testing.T) {
	const first = `{"key":{"kind":"A","id":1}}`
	for _, op := range []string{"insert", "update", "upsert"} {
		t.Run(op, func(t *testing.T) {
			for _, tc := range []struct{ record, path string }{
				{"null", "root"}, {`{}`, "key"}, {`{"key":{"kind":"A","id":1,"parent":{"kind":"P"}}}`, "key.parent"}, {`{"key":{"kind":"A","id":1,"name":"a"}}`, "key"}, {`{"key":{"kind":"A","id":1,"namespace":"n","parent":{"kind":"P","id":2}}}`, "key.parent.namespace"},
				{`{"key":{"kind":"A","id":1},"properties":[{"name":"p","type":"entity","value":{"key":{},"properties":[]}}]}`, "properties[0].value.key.kind"},
				{`{"key":{"kind":"A","id":1},"properties":[{"name":"p","type":"entity","value":{"key":{"kind":"X","parent":{"kind":"P"}},"properties":[]}}]}`, "properties[0].value.key.parent"},
				{`{"key":{"kind":"A","id":1},"properties":[{"name":"p","type":"array","value":[{"type":"int","value":null}]}]}`, "properties[0].value[0].value"},
				{`{"key":{"kind":"A","id":1},"properties":[{"name":"p","type":"key","value":null}]}`, "properties[0].value"},
				{"{", "root at offset"}, {"!", "root at offset"},
			} {
				input := first + "\n" + tc.record
				batch, err := readMutationInput(strings.NewReader(input), op)
				want := "record 2, " + tc.path
				if batch != nil || err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("%s: %v %v", input, batch, err)
				}
				opts := command.GlobalOptions{Stdin: strings.NewReader(input)}
				ctx := context.Background()
				switch op {
				case "insert":
					err = (&InsertCommand{}).Run(ctx, opts)
				case "update":
					err = (&UpdateCommand{}).Run(ctx, opts)
				case "upsert":
					err = (&UpsertCommand{}).Run(ctx, opts)
				}
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("command: %v", err)
				}
			}
			_, err := readMutationInput(strings.NewReader(`{"key":{"kind":"A"}}`), op)
			if (err != nil) != (op == "update") {
				t.Fatalf("incomplete leaf: %v", err)
			}
			batch, err := readMutationInput(strings.NewReader(`{"key":{"kind":"A","id":1},"properties":[{"name":"p","type":"entity","value":{"key":{"kind":"X"},"properties":[]}}]}`), op)
			if err != nil || len(batch) != 1 {
				t.Fatalf("incomplete embedded key: %v %v", batch, err)
			}
		})
	}
}
func TestMutationInputDumpRoundTrip(t *testing.T) {
	const dump = `{"key":{"kind":"A","id":2,"namespace":"ns","parent":{"kind":"P","name":"p","namespace":"ns"}},"properties":[{"name":"a","type":"entity","value":[]},{"name":"b","type":"entity","value":{"key":{"kind":"B","id":3},"properties":[{"name":"c","type":"array","value":[{"type":"null","value":null}]}]}},{"name":"d","type":"entity","value":{"key":{"kind":"D"},"properties":[{"name":"e","type":"string","value":"v"}]}}]}`
	batch, err := readMutationInput(strings.NewReader(" \n"+dump+"\t"+`{"key":{"kind":"C","name":"`+strings.Repeat("x", 70000)+`"}}`), "update")
	if err != nil {
		t.Fatal(err)
	}
	if len(batch) != 2 || batch[1].Key.Kind != "C" {
		t.Fatal("record order")
	}
	e := batch[0]
	props, err := e.Save()
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Load(props); err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if err = json.Unmarshal(got, &a); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal([]byte(dump), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("round trip: %s", got)
	}
}
