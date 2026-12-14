package datastore

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const testKey = `"key":{"kind":"Task","id":1}`

func entityWithProperties(properties string) string {
	return `{` + testKey + `,"properties":[` + properties + `]}`
}

// TestJSONDecoderFieldError pins the errors for well-formed JSON that does not fit
// the format, including their wording: users read them to fix their input.
func TestJSONDecoderFieldError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "record is not an object",
			input: `[]`,
			want:  `record 1: expected object, got array`,
		},
		{
			name:  "key is not an object",
			input: `{"key":"Task"}`,
			want:  `record 1, key: expected object, got string`,
		},
		{
			name:  "key field of the wrong type",
			input: `{"key":{"kind":"Task","id":1,"parent":{"kind":"List","id":1.5}}}`,
			want:  `record 1, key.parent.id: expected integer, got number 1.5`,
		},
		{
			name:  "metadata field of the wrong type",
			input: `{` + testKey + `,"metadata":{"Version":"3"}}`,
			want:  `record 1, metadata.Version: expected integer, got string`,
		},
		{
			name:  "properties is not an array",
			input: `{` + testKey + `,"properties":{}}`,
			want:  `record 1, properties: expected array, got object`,
		},
		{
			name:  "null property",
			input: entityWithProperties(`{"name":"a","type":"null"},null`),
			want:  `record 1, properties[1]: expected object, got null`,
		},
		{
			name:  "property name of the wrong type",
			input: entityWithProperties(`{"name":1,"type":"int","value":1}`),
			want:  `record 1, properties[0].name: expected string, got number`,
		},
		{
			name:  "missing type",
			input: entityWithProperties(`{"name":"a","value":1}`),
			want:  `record 1, properties[0].type: is required`,
		},
		{
			name:  "unknown type",
			input: entityWithProperties(`{"name":"a","type":"integer","value":1}`),
			want:  `record 1, properties[0].type: unknown type "integer"`,
		},
		{
			name:  "missing value",
			input: entityWithProperties(`{"name":"a","type":"int"}`),
			want:  `record 1, properties[0].value: is required`,
		},
		{
			name:  "null instead of a zero value",
			input: entityWithProperties(`{"name":"a","type":"int","value":null}`),
			want:  `record 1, properties[0].value: must not be null`,
		},
		{
			name:  "value for the null type",
			input: entityWithProperties(`{"name":"a","type":"null","value":0}`),
			want:  `record 1, properties[0].value: must be null for type "null"`,
		},
		{
			name:  "value of the wrong type",
			input: entityWithProperties(`{"name":"a","type":"int","value":"1"}`),
			want:  `record 1, properties[0].value: expected integer, got string`,
		},
		{
			name:  "integer out of range",
			input: entityWithProperties(`{"name":"a","type":"int","value":9223372036854775808}`),
			want:  `record 1, properties[0].value: expected integer, got number 9223372036854775808: value out of range`,
		},
		{
			name:  "invalid base64",
			input: entityWithProperties(`{"name":"a","type":"blob","value":"!!"}`),
			want:  `record 1, properties[0].value: expected base64 string, got string: illegal base64 data at input byte 0`,
		},
		{
			name:  "number as timestamp",
			input: entityWithProperties(`{"name":"a","type":"timestamp","value":1700000000}`),
			want:  `record 1, properties[0].value: expected RFC 3339 timestamp string, got number`,
		},
		{
			name:  "entity value that is neither form",
			input: entityWithProperties(`{"name":"a","type":"entity","value":"x"}`),
			want:  `record 1, properties[0].value: expected array or object, got string`,
		},
		{
			name:  "missing coordinate",
			input: entityWithProperties(`{"name":"a","type":"geo","value":{"lat":0}}`),
			want:  `record 1, properties[0].value.lng: is required`,
		},
		{
			name:  "array element",
			input: entityWithProperties(`{"name":"a","type":"array","value":[{"type":"int","value":1},{"type":"int","value":"x"}]}`),
			want:  `record 1, properties[0].value[1].value: expected integer, got string`,
		},
		{
			name:  "array element when value precedes type",
			input: entityWithProperties(`{"value":[{"value":1,"type":"int"},{"value":"x","type":"int"}],"type":"array","name":"a"}`),
			want:  `record 1, properties[0].value[1].value: expected integer, got string`,
		},
		{
			name:  "property of a keyless embedded entity",
			input: entityWithProperties(`{"name":"a","type":"entity","value":[{"name":"b","type":"key","value":{"kind":1}}]}`),
			want:  `record 1, properties[0].value[0].value.kind: expected string, got number`,
		},
		{
			name:  "key of an embedded entity",
			input: entityWithProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"E","parent":[]},"properties":[]}}`),
			want:  `record 1, properties[0].value.key.parent: expected object, got array`,
		},
		{
			name:  "value nested in arrays and embedded entities",
			input: entityWithProperties(`{"name":"a","type":"array","value":[{"type":"entity","value":{"properties":[{"name":"b","type":"array","value":[{"type":"geo","value":{"lat":"x","lng":0}}]}]}}]}`),
			want:  `record 1, properties[0].value[0].value.properties[0].value[0].value.lat: expected number, got string`,
		},
		{
			name:  "later record",
			input: `{` + testKey + `}` + "\n" + `null` + "\n" + entityWithProperties(`{"name":"a","type":"bool","value":0}`),
			want:  `record 3, properties[0].value: expected boolean, got number`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := decodeJSONEntities(tt.input)
			fieldErr, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("decode error = %v (%T), want a *FieldError", err, err)
			}
			if diff := cmp.Diff(tt.want, fieldErr.Error()); diff != "" {
				t.Errorf("unexpected error (-want +got):\n%s", diff)
			}
		})
	}
}

func TestJSONDecoderSyntaxError(t *testing.T) {
	t.Parallel()

	const first = `{` + testKey + `}` + "\n"
	tests := []struct {
		name       string
		input      string
		wantRecord int
		wantOffset int
		wantCause  string
	}{
		{
			name:       "invalid character",
			input:      first + `{"key":!}`,
			wantRecord: 2,
			wantOffset: len(first) + len(`{"key":`),
			wantCause:  "invalid character '!' at start of value",
		},
		{
			name:       "truncated",
			input:      first + `{"key":{"kind":`,
			wantRecord: 2,
			wantOffset: len(first) + len(`{"key":{"kind":`),
			wantCause:  "unexpected EOF",
		},
		{
			name:       "text after the last record",
			input:      first + `{` + testKey + `} x`,
			wantRecord: 3,
			wantOffset: len(first) + len(`{`+testKey+`} `),
			wantCause:  "invalid character 'x' at start of value",
		},
		{
			name:       "duplicate member name",
			input:      first + entityWithProperties(`{"name":"a","type":"int","value":1,"value":2}`),
			wantRecord: 2,
			wantOffset: len(first) + len(`{`+testKey+`,"properties":[{"name":"a","type":"int","value":1,`),
			wantCause:  `duplicate object member name "value"`,
		},
		{
			name:       "member names that differ only in case",
			input:      `{` + testKey + `,"Key":{"kind":"Task","id":2}}`,
			wantRecord: 1,
			wantOffset: len(`{` + testKey + `,`),
			wantCause:  `duplicate object member name "Key"`,
		},
		{
			name:       "duplicate member name in an ignored member",
			input:      `{` + testKey + `,"extra":{"a":1,"a":2}}`,
			wantRecord: 1,
			wantOffset: len(`{` + testKey + `,"extra":{"a":1,`),
			wantCause:  `duplicate object member name "a"`,
		},
		// A name that differs in case from an earlier one is only a duplicate
		// to the typed decode of a "value", which sees the value on its own.
		{
			name:       "member names that differ only in case in a geo point",
			input:      first + entityWithProperties(`{"name":"a","type":"geo","value":{"lat":12, "LAT":33,"lng":1}}`),
			wantRecord: 2,
			wantOffset: len(first) + len(`{`+testKey+`,"properties":[{"name":"a","type":"geo","value":{"lat":12, `),
			wantCause:  `duplicate object member name "LAT"`,
		},
		{
			name:       "member names that differ only in case in a key value",
			input:      entityWithProperties(`{"name":"a","type":"key","value" : {"kind":"Task","id":1,"ID":2}}`),
			wantRecord: 1,
			wantOffset: len(`{` + testKey + `,"properties":[{"name":"a","type":"key","value" : {"kind":"Task","id":1,`),
			wantCause:  `duplicate object member name "ID"`,
		},
		{
			name:       "member names that differ only in case in an array element",
			input:      entityWithProperties(`{"name":"a","type":"array","value":[ {"type":"int","value":1}, {"type":"int","value":1,"VALUE":2}]}`),
			wantRecord: 1,
			wantOffset: len(`{` + testKey + `,"properties":[{"name":"a","type":"array","value":[ {"type":"int","value":1}, {"type":"int","value":1,`),
			wantCause:  `duplicate object member name "VALUE"`,
		},
		{
			name:       "member names that differ only in case deep in nested values",
			input:      first + entityWithProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"E","name":"e"},"properties":[{"name":"b","type":"array","value":[{"type":"entity","value":[{"name":"c","type":"geo","value":{"lat":1,"lng":2,"Lng":3}}]}]}]}}`),
			wantRecord: 2,
			wantOffset: len(first) + len(`{`+testKey+`,"properties":[{"name":"a","type":"entity","value":{"key":{"kind":"E","name":"e"},"properties":[{"name":"b","type":"array","value":[{"type":"entity","value":[{"name":"c","type":"geo","value":{"lat":1,"lng":2,`),
			wantCause:  `duplicate object member name "Lng"`,
		},
		{
			name:       "member names that differ only in case in an embedded entity",
			input:      entityWithProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"E","KIND":"F"}}}`),
			wantRecord: 1,
			wantOffset: len(`{` + testKey + `,"properties":[{"name":"a","type":"entity","value":{"key":{"kind":"E",`),
			wantCause:  `duplicate object member name "KIND"`,
		},
		// Where an object is expected, "n" may start a null, which is a
		// problem of the format, or text that is not JSON at all.
		{
			name:       "truncated null instead of a property",
			input:      first + `{` + testKey + `,"properties":[nul`,
			wantRecord: 2,
			wantOffset: len(first) + len(`{`+testKey+`,"properties":[nul`),
			wantCause:  "unexpected EOF",
		},
		{
			name:       "truncated input after the start of a null",
			input:      `{` + testKey + `,"properties":[n`,
			wantRecord: 1,
			wantOffset: len(`{` + testKey + `,"properties":[n`),
			wantCause:  "unexpected EOF",
		},
		{
			name:       "invalid literal instead of a property",
			input:      `{` + testKey + `,"properties":[nope]}`,
			wantRecord: 1,
			wantOffset: len(`{` + testKey + `,"properties":[n`),
			wantCause:  "invalid character 'o' in literal null (expecting 'u')",
		},
		{
			name:       "invalid UTF-8",
			input:      entityWithProperties("{\"name\":\"a\",\"type\":\"string\",\"value\":\"\xff\"}"),
			wantRecord: 1,
			wantOffset: len(`{` + testKey + `,"properties":[{"name":"a","type":"string","value":"`),
			wantCause:  "invalid UTF-8",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := decodeJSONEntities(tt.input)
			syntaxErr, ok := errors.AsType[*JSONSyntaxError](err)
			if !ok {
				t.Fatalf("decode error = %v (%T), want a *JSONSyntaxError", err, err)
			}
			want := &JSONSyntaxError{Record: tt.wantRecord, Offset: int64(tt.wantOffset), Err: errors.New(tt.wantCause)}
			if diff := cmp.Diff(want.Error(), syntaxErr.Error()); diff != "" {
				t.Errorf("unexpected error (-want +got):\n%s", diff)
			}
		})
	}

	t.Run("truncation is recognizable", func(t *testing.T) {
		t.Parallel()

		if _, err := decodeJSONEntities(`{"key":`); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("decode error = %v, want it to wrap io.ErrUnexpectedEOF", err)
		}
	})
}

// TestJSONDecoderLeavesRulesToValidate pins the split of responsibilities: Decode
// rejects what it cannot represent, and nothing else. convert table relies on
// that to render missing entities, key-only records and incomplete keys.
func TestJSONDecoderLeavesRulesToValidate(t *testing.T) {
	t.Parallel()

	inputs := []struct {
		name  string
		input string
	}{
		{name: "null record", input: `null`},
		{name: "no key", input: `{"properties":[]}`},
		{name: "empty kind", input: `{"key":{"kind":""}}`},
		{name: "both id and name", input: `{"key":{"kind":"Task","id":1,"name":"a"}}`},
		{name: "incomplete parent", input: `{"key":{"kind":"Task","id":1,"parent":{"kind":"List"}}}`},
		{name: "mixed namespaces", input: `{"key":{"kind":"Task","id":1,"parent":{"kind":"List","id":1,"namespace":"ns"}}}`},
		{name: "empty property name", input: entityWithProperties(`{"name":"","type":"int","value":1}`)},
		{name: "duplicate property name", input: entityWithProperties(`{"name":"a","type":"int","value":1},{"name":"a","type":"int","value":2}`)},
		{name: "incomplete key value", input: entityWithProperties(`{"name":"a","type":"key","value":{"kind":"Task"}}`)},
		{name: "coordinate out of range", input: entityWithProperties(`{"name":"a","type":"geo","value":{"lat":91,"lng":181}}`)},
		{name: "array in an array", input: entityWithProperties(`{"name":"a","type":"array","value":[{"type":"array","value":[]}]}`)},
	}

	for _, tt := range inputs {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := decodeJSONEntities(tt.input); err != nil {
				t.Errorf("decode error = %v, want the record to be left to validation", err)
			}
		})
	}
}

func TestJSONDecoderDecodeKey(t *testing.T) {
	t.Parallel()

	decoder := NewJSONDecoder(strings.NewReader(`{"kind":"Task","id":1,"parent":{"kind":"List","name":"a"}}` + "\n" + `null` + "\n" + `{"kind":1}`))

	var key *Key
	if err := decoder.Decode(&key); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(&Key{Kind: "Task", ID: 1, Parent: &Key{Kind: "List", Name: "a"}}, key); diff != "" {
		t.Errorf("unexpected key (-want +got):\n%s", diff)
	}

	if err := decoder.Decode(&key); err != nil {
		t.Fatal(err)
	}
	if key != nil {
		t.Errorf("key = %v, want nil for a null record", key)
	}

	err := decoder.Decode(&key)
	if want := "record 3, kind: expected string, got number"; err == nil || err.Error() != want {
		t.Errorf("Decode() error = %v, want %q", err, want)
	}
}

func TestJSONDecoderRecordError(t *testing.T) {
	t.Parallel()

	decoder := NewJSONDecoder(strings.NewReader(`{` + testKey + `}` + "\n" + `{` + testKey + `}`))
	for range 2 {
		var entity *Entity
		if err := decoder.Decode(&entity); err != nil {
			t.Fatal(err)
		}
	}

	cause := errors.New("must not be empty")
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "error with a path", err: &FieldError{Path: "key.kind", Err: cause}, want: "record 2, key.kind: must not be empty"},
		{name: "error about the whole record", err: cause, want: "record 2: must not be empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := decoder.RecordError(tt.err)
			if err.Error() != tt.want {
				t.Errorf("RecordError() = %q, want %q", err, tt.want)
			}
			if !errors.Is(err, cause) {
				t.Errorf("RecordError() = %v, want it to wrap the cause", err)
			}
		})
	}
}
