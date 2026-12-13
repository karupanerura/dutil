package datastore

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	clouddatastore "cloud.google.com/go/datastore"
	"github.com/google/go-cmp/cmp"
)

// decodeJSONEntities reads a stream of entity records the way the commands do.
func decodeJSONEntities(input string) ([]*Entity, error) {
	var entities []*Entity
	decoder := json.NewDecoder(strings.NewReader(input))
	for {
		var entity *Entity
		if err := decoder.Decode(&entity); errors.Is(err, io.EOF) {
			return entities, nil
		} else if err != nil {
			return nil, err
		}
		entities = append(entities, entity)
	}
}

func mustDecodeJSONEntity(t *testing.T, input string) *Entity {
	t.Helper()

	entities, err := decodeJSONEntities(input)
	if err != nil {
		t.Fatalf("decode %s: %v", input, err)
	}
	if len(entities) != 1 {
		t.Fatalf("decode %s: got %d records, want 1", input, len(entities))
	}
	return entities[0]
}

func marshalJSON(t *testing.T, v any) string {
	t.Helper()

	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

// TestDumpRoundTrip pins the dump format: every record that the read commands
// can emit must decode and encode back to exactly the same bytes.
func TestDumpRoundTrip(t *testing.T) {
	t.Parallel()

	f, err := os.Open("testdata/dump.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 1<<20)
	records := 0
	for scanner.Scan() {
		records++
		line := scanner.Text()
		entity := mustDecodeJSONEntity(t, line)
		if diff := cmp.Diff(line, marshalJSON(t, entity)); diff != "" {
			t.Errorf("record %d changed in a round trip (-want +got):\n%s", records, diff)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if records == 0 {
		t.Fatal("testdata/dump.jsonl has no records")
	}
}

// TestJSONDecodeEquivalentInput pins how input that differs from the dump
// output is understood. want is the dump representation of the decoded record.
func TestJSONDecodeEquivalentInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "field names match case-insensitively",
			input: `{"Key":{"Kind":"A","ID":1,"NameSpace":"ns","PARENT":{"kind":"P","NAME":"p","namespace":"ns"}},"PROPERTIES":[{"Name":"a","NoIndex":true,"TYPE":"int","Value":3}]}`,
			want:  `{"key":{"kind":"A","id":1,"parent":{"kind":"P","name":"p","namespace":"ns"},"namespace":"ns"},"properties":[{"type":"int","value":3,"name":"a","noIndex":true}]}`,
		},
		{
			name:  "field names of nested values match case-insensitively",
			input: `{"key":{"kind":"A","id":1},"properties":[{"name":"e","type":"entity","VALUE":{"KEY":{"KIND":"E","Name":"e"},"Properties":[{"NAME":"g","Type":"geo","value":{"LAT":1,"Lng":2}}]}},{"name":"l","type":"array","value":[{"TYPE":"string","VALUE":"x"}]}]}`,
			want:  `{"key":{"kind":"A","id":1},"properties":[{"type":"entity","value":{"key":{"kind":"E","name":"e"},"properties":[{"type":"geo","value":{"lat":1,"lng":2},"name":"g"}]},"name":"e"},{"type":"array","value":[{"type":"string","value":"x"}],"name":"l"}]}`,
		},
		{
			name:  "underscores and dashes are significant in field names",
			input: `{"key":{"kind":"A","id":1,"name_space":"ns","name-space":"ns"},"properties":[{"name":"a","no_index":true,"no-index":true,"type":"int","value":3}]}`,
			want:  `{"key":{"kind":"A","id":1},"properties":[{"type":"int","value":3,"name":"a"}]}`,
		},
		{
			name:  "unknown fields are ignored",
			input: `{"extra":{"a":[1,2]},"key":{"kind":"A","id":1,"extra":true},"properties":[{"name":"a","type":"entity","value":{"extra":1,"properties":[{"name":"g","type":"geo","value":{"lat":1,"lng":2,"alt":3},"extra":null}]},"extra":"x"}]}`,
			want:  `{"key":{"kind":"A","id":1},"properties":[{"type":"entity","value":{"properties":[{"type":"geo","value":{"lat":1,"lng":2},"name":"g"}]},"name":"a"}]}`,
		},
		{
			name:  "base64 may be wrapped with line breaks",
			input: `{"key":{"kind":"A","id":1},"properties":[{"name":"b","type":"blob","value":"aG\r\nk=\n"}]}`,
			want:  `{"key":{"kind":"A","id":1},"properties":[{"type":"blob","value":"aGk=","name":"b"}]}`,
		},
		{
			name:  "timestamps may deviate from RFC 3339 like encoding/json v1 allowed",
			input: `{"key":{"kind":"A","id":1},"properties":[{"name":"hour","type":"timestamp","value":"2024-01-02T3:04:05Z"},{"name":"fraction","type":"timestamp","value":"2024-01-02T03:04:05,5Z"}]}`,
			want:  `{"key":{"kind":"A","id":1},"properties":[{"type":"timestamp","value":"2024-01-02T03:04:05Z","name":"hour"},{"type":"timestamp","value":"2024-01-02T03:04:05.5Z","name":"fraction"}]}`,
		},
		{
			name:  "optional key fields may be null",
			input: `{"key":{"kind":"A","id":null,"name":"a","parent":null,"namespace":null}}`,
			want:  `{"key":{"kind":"A","name":"a"}}`,
		},
		{
			name:  "properties may be null",
			input: `{"key":{"kind":"A","id":1},"properties":null}`,
			want:  `{"key":{"kind":"A","id":1}}`,
		},
		{
			name:  "properties may be empty",
			input: `{"key":{"kind":"A","id":1},"properties":[]}`,
			want:  `{"key":{"kind":"A","id":1}}`,
		},
		{
			name:  "noIndex may be false or null",
			input: `{"key":{"kind":"A","id":1},"properties":[{"name":"a","noIndex":false,"type":"int","value":1},{"name":"b","noIndex":null,"type":"int","value":2}]}`,
			want:  `{"key":{"kind":"A","id":1},"properties":[{"type":"int","value":1,"name":"a"},{"type":"int","value":2,"name":"b"}]}`,
		},
		{
			name:  "value may precede type",
			input: `{"key":{"kind":"A","id":1},"properties":[{"value":[{"value":"x","type":"string"}],"name":"a","type":"array"}]}`,
			want:  `{"key":{"kind":"A","id":1},"properties":[{"type":"array","value":[{"type":"string","value":"x"}],"name":"a"}]}`,
		},
		{
			name:  "null type needs no value",
			input: `{"key":{"kind":"A","id":1},"properties":[{"name":"a","type":"null"},{"name":"b","type":"array","value":[{"type":"null"}]}]}`,
			want:  `{"key":{"kind":"A","id":1},"properties":[{"type":"null","value":null,"name":"a"},{"type":"array","value":[{"type":"null","value":null}],"name":"b"}]}`,
		},
		{
			name:  "embedded entity object may omit key and properties",
			input: `{"key":{"kind":"A","id":1},"properties":[{"name":"a","type":"entity","value":{}},{"name":"b","type":"entity","value":{"key":null,"properties":null}},{"name":"c","type":"entity","value":{"key":{"kind":"E","id":1}}}]}`,
			want:  `{"key":{"kind":"A","id":1},"properties":[{"type":"entity","value":{"properties":null},"name":"a"},{"type":"entity","value":{"properties":null},"name":"b"},{"type":"entity","value":{"key":{"kind":"E","id":1},"properties":null},"name":"c"}]}`,
		},
		{
			name:  "a float may be written as an integer",
			input: `{"key":{"kind":"A","id":1},"properties":[{"name":"a","type":"float","value":-3},{"name":"b","type":"float","value":1e2}]}`,
			want:  `{"key":{"kind":"A","id":1},"properties":[{"type":"float","value":-3,"name":"a"},{"type":"float","value":100,"name":"b"}]}`,
		},
		{
			name:  "a missing entity from lookup is null",
			input: `null`,
			want:  `null`,
		},
		{
			name:  "the key may be missing or null",
			input: `{"properties":[{"name":"a","type":"int","value":1}]}`,
			want:  `{"key":null,"properties":[{"type":"int","value":1,"name":"a"}]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			entity := mustDecodeJSONEntity(t, tt.input)
			if diff := cmp.Diff(tt.want, marshalJSON(t, entity)); diff != "" {
				t.Errorf("unexpected record (-want +got):\n%s", diff)
			}
		})
	}
}

func TestJSONDecodeRecordSeparators(t *testing.T) {
	t.Parallel()

	const record = `{"key":{"kind":"A","id":1}}`
	tests := []struct {
		name  string
		input string
		want  int
	}{
		{name: "empty input", input: "", want: 0},
		{name: "only whitespace", input: " \n\t\r\n", want: 0},
		{name: "one record without a newline", input: record, want: 1},
		{name: "newline separated", input: record + "\n" + record + "\n", want: 2},
		{name: "CRLF separated", input: record + "\r\n" + record + "\r\n", want: 2},
		{name: "blank lines and indentation", input: "\n\n  " + record + "\n\n\t" + record + "\n\n", want: 2},
		{name: "concatenated", input: record + record, want: 2},
		{name: "a record spanning lines", input: "{\n  \"key\": {\n    \"kind\": \"A\",\n    \"id\": 1\n  }\n}\n", want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			entities, err := decodeJSONEntities(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			if len(entities) != tt.want {
				t.Fatalf("got %d records, want %d", len(entities), tt.want)
			}
			for i, entity := range entities {
				if got := marshalJSON(t, entity); got != record {
					t.Errorf("record %d = %s, want %s", i+1, got, record)
				}
			}
		})
	}
}

// TestJSONDecodedEntitySave pins what a decoded record means to Datastore: the
// Go values handed to the client library for each declared type.
func TestJSONDecodedEntitySave(t *testing.T) {
	t.Parallel()

	entity := mustDecodeJSONEntity(t, `{"key":{"kind":"Task","id":2,"parent":{"kind":"List","name":"p","namespace":"ns"},"namespace":"ns"},"properties":[`+
		`{"name":"array","type":"array","value":[{"type":"int","value":1},{"type":"null","value":null},{"type":"entity","value":[{"name":"x","type":"string","value":"y"}]}]},`+
		`{"name":"blob","type":"blob","value":"aGk=","noIndex":true},`+
		`{"name":"bool","type":"bool","value":true},`+
		`{"name":"timestamp","type":"timestamp","value":"2024-01-02T03:04:05.123456Z"},`+
		`{"name":"keyless","type":"entity","value":[]},`+
		`{"name":"keyed","type":"entity","value":{"key":{"kind":"E","parent":{"kind":"EP","id":7,"namespace":"other"},"namespace":"other"},"properties":[{"name":"x","type":"int","value":1,"noIndex":true}]}},`+
		`{"name":"float","type":"float","value":2},`+
		`{"name":"geo","type":"geo","value":{"lat":-90,"lng":180}},`+
		`{"name":"int","type":"int","value":-5},`+
		`{"name":"key","type":"key","value":{"kind":"K","name":"k","namespace":"other"}},`+
		`{"name":"null","type":"null","value":null},`+
		`{"name":"string","type":"string","value":"s"}`+
		`]}`)

	wantKey := &clouddatastore.Key{Kind: "Task", ID: 2, Namespace: "ns", Parent: &clouddatastore.Key{Kind: "List", Name: "p", Namespace: "ns"}}
	if diff := cmp.Diff(wantKey, entity.Key.ToDatastore()); diff != "" {
		t.Errorf("unexpected key (-want +got):\n%s", diff)
	}

	want := []clouddatastore.Property{
		{Name: "array", Value: []any{int64(1), nil, &clouddatastore.Entity{Properties: []clouddatastore.Property{{Name: "x", Value: "y"}}}}},
		{Name: "blob", Value: []byte("hi"), NoIndex: true},
		{Name: "bool", Value: true},
		{Name: "timestamp", Value: time.Date(2024, 1, 2, 3, 4, 5, 123456000, time.UTC)},
		{Name: "keyless", Value: &clouddatastore.Entity{Properties: []clouddatastore.Property{}}},
		{Name: "keyed", Value: &clouddatastore.Entity{
			Key:        &clouddatastore.Key{Kind: "E", Namespace: "other", Parent: &clouddatastore.Key{Kind: "EP", ID: 7, Namespace: "other"}},
			Properties: []clouddatastore.Property{{Name: "x", Value: int64(1), NoIndex: true}},
		}},
		{Name: "float", Value: float64(2)},
		{Name: "geo", Value: clouddatastore.GeoPoint{Lat: -90, Lng: 180}},
		{Name: "int", Value: int64(-5)},
		{Name: "key", Value: &clouddatastore.Key{Kind: "K", Name: "k", Namespace: "other"}},
		{Name: "null", Value: nil},
		{Name: "string", Value: "s"},
	}
	got, err := entity.Save()
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("unexpected properties (-want +got):\n%s", diff)
	}
}
