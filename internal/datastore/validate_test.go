package datastore

import (
	"bufio"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestEntityValidate_Valid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{name: "no properties", input: `{` + testKey + `}`},
		{name: "key with a name", input: `{"key":{"kind":"Task","name":"a"}}`},
		{name: "incomplete key", input: `{"key":{"kind":"Task"}}`},
		{name: "incomplete key under complete ancestors", input: `{"key":{"kind":"Task","namespace":"ns","parent":{"kind":"List","id":1,"namespace":"ns","parent":{"kind":"Owner","name":"a","namespace":"ns"}}}}`},
		{name: "negative id", input: `{"key":{"kind":"Task","id":-1}}`},
		{name: "coordinates at the limits", input: entityWithProperties(`{"name":"a","type":"geo","value":{"lat":90,"lng":-180}},{"name":"b","type":"geo","value":{"lat":-90,"lng":180}}`)},
		{name: "key value in another namespace", input: entityWithProperties(`{"name":"a","type":"key","value":{"kind":"Task","id":1,"namespace":"other","parent":{"kind":"List","name":"a","namespace":"other"}}}`)},
		{name: "embedded entity without a key", input: entityWithProperties(`{"name":"a","type":"entity","value":[]},{"name":"b","type":"entity","value":{}}`)},
		{name: "embedded entity with a complete key", input: entityWithProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"Task","id":1},"properties":[]}}`)},
		{name: "embedded entity with an incomplete key", input: entityWithProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"Task","parent":{"kind":"List","id":1}},"properties":[]}}`)},
		{name: "embedded entity key in another namespace", input: entityWithProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"Task","id":1,"namespace":"other"},"properties":[]}}`)},
		{name: "same property name in different entities", input: entityWithProperties(`{"name":"a","type":"entity","value":[{"name":"a","type":"entity","value":{"properties":[{"name":"a","type":"int","value":1}]}}]},{"name":"b","type":"array","value":[{"type":"entity","value":[{"name":"a","type":"int","value":1}]},{"type":"entity","value":[{"name":"a","type":"int","value":2}]}]}`)},
		{name: "array in an embedded entity in an array", input: entityWithProperties(`{"name":"a","type":"array","value":[{"type":"entity","value":[{"name":"b","type":"array","value":[{"type":"int","value":1}]}]}]}`)},
		{name: "empty array", input: entityWithProperties(`{"name":"a","type":"array","value":[]}`)},
		{name: "property names that differ in case", input: entityWithProperties(`{"name":"a","type":"int","value":1},{"name":"A","type":"int","value":2}`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := mustDecodeJSONEntity(t, tt.input).Validate(); err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
		})
	}
}

// TestEntityValidate_Dump makes sure that validation never rejects what the
// read commands write.
func TestEntityValidate_Dump(t *testing.T) {
	t.Parallel()

	f, err := os.Open("testdata/dump.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 1<<20)
	for record := 1; scanner.Scan(); record++ {
		if err := mustDecodeJSONEntity(t, scanner.Text()).Validate(); err != nil {
			t.Errorf("record %d: Validate() = %v, want nil", record, err)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestEntityValidate_Invalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no key",
			input: `{"properties":[]}`,
			want:  `key: is required`,
		},
		{
			name:  "empty kind",
			input: `{"key":{"kind":"","id":1}}`,
			want:  `key.kind: must not be empty`,
		},
		{
			name:  "both id and name",
			input: `{"key":{"kind":"Task","id":1,"name":"a"}}`,
			want:  `key: id and name are mutually exclusive`,
		},
		{
			name:  "incomplete parent",
			input: `{"key":{"kind":"Task","id":1,"parent":{"kind":"List"}}}`,
			want:  `key.parent: an ancestor key must have an id or a name`,
		},
		{
			name:  "ancestor without kind",
			input: `{"key":{"kind":"Task","id":1,"parent":{"kind":"List","id":1,"parent":{"id":1}}}}`,
			want:  `key.parent.parent.kind: must not be empty`,
		},
		{
			name:  "ancestor with both id and name",
			input: `{"key":{"kind":"Task","id":1,"parent":{"kind":"List","id":1,"name":"a"}}}`,
			want:  `key.parent: id and name are mutually exclusive`,
		},
		{
			name:  "parent without the namespace of its child",
			input: `{"key":{"kind":"Task","id":1,"namespace":"ns","parent":{"kind":"List","id":1}}}`,
			want:  `key.parent.namespace: must be "ns" like the namespace of the child key, got ""`,
		},
		{
			name:  "grandparent in another namespace",
			input: `{"key":{"kind":"Task","id":1,"namespace":"ns","parent":{"kind":"List","id":1,"namespace":"ns","parent":{"kind":"Owner","id":1,"namespace":"other"}}}}`,
			want:  `key.parent.parent.namespace: must be "ns" like the namespace of the child key, got "other"`,
		},
		{
			name:  "empty property name",
			input: entityWithProperties(`{"name":"a","type":"int","value":1},{"type":"int","value":2}`),
			want:  `properties[1].name: must not be empty`,
		},
		{
			name:  "reserved property name",
			input: entityWithProperties(`{"name":"__key__","type":"key","value":{"kind":"Task","id":1}}`),
			want:  `properties[0].name: "__key__" is reserved for the entity key and would not be stored`,
		},
		{
			name:  "duplicate property name",
			input: entityWithProperties(`{"name":"a","type":"int","value":1},{"name":"b","type":"int","value":2},{"name":"a","type":"string","value":"x"}`),
			want:  `properties[2].name: duplicate property name "a", already used by properties[0]`,
		},
		{
			name:  "latitude out of range",
			input: entityWithProperties(`{"name":"a","type":"geo","value":{"lat":90.000001,"lng":0}}`),
			want:  `properties[0].value.lat: must be between -90 and 90, got 90.000001`,
		},
		{
			name:  "longitude out of range",
			input: entityWithProperties(`{"name":"a","type":"geo","value":{"lat":0,"lng":-180.5}}`),
			want:  `properties[0].value.lng: must be between -180 and 180, got -180.5`,
		},
		{
			name:  "incomplete key value",
			input: entityWithProperties(`{"name":"a","type":"key","value":{"kind":"Task"}}`),
			want:  `properties[0].value: a key value must have an id or a name`,
		},
		{
			name:  "key value with an incomplete parent",
			input: entityWithProperties(`{"name":"a","type":"key","value":{"kind":"Task","id":1,"parent":{"kind":"List"}}}`),
			want:  `properties[0].value.parent: an ancestor key must have an id or a name`,
		},
		{
			name:  "array directly in an array",
			input: entityWithProperties(`{"name":"a","type":"array","value":[{"type":"int","value":1},{"type":"array","value":[]}]}`),
			want:  `properties[0].value[1]: an array must not directly contain another array`,
		},
		{
			name:  "invalid value in an array",
			input: entityWithProperties(`{"name":"a","type":"array","value":[{"type":"int","value":1},{"type":"key","value":{"kind":"Task"}}]}`),
			want:  `properties[0].value[1].value: a key value must have an id or a name`,
		},
		{
			name:  "duplicate property name in a keyless embedded entity",
			input: entityWithProperties(`{"name":"a","type":"entity","value":[{"name":"b","type":"int","value":1},{"name":"b","type":"int","value":2}]}`),
			want:  `properties[0].value[1].name: duplicate property name "b", already used by properties[0].value[0]`,
		},
		{
			name:  "invalid key of an embedded entity",
			input: entityWithProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"Task","namespace":"ns","parent":{"kind":"List","id":1}},"properties":[]}}`),
			want:  `properties[0].value.key.parent.namespace: must be "ns" like the namespace of the child key, got ""`,
		},
		{
			name:  "invalid property of a keyed embedded entity",
			input: entityWithProperties(`{"name":"a","type":"entity","value":{"key":{"kind":"Task"},"properties":[{"name":"b","type":"geo","value":{"lat":0,"lng":181}}]}}`),
			want:  `properties[0].value.properties[0].value.lng: must be between -180 and 180, got 181`,
		},
		{
			name:  "array in an array through an embedded entity",
			input: entityWithProperties(`{"name":"a","type":"array","value":[{"type":"entity","value":{"properties":[{"name":"b","type":"array","value":[{"type":"array","value":[]}]}]}}]}`),
			want:  `properties[0].value[0].value.properties[0].value[0]: an array must not directly contain another array`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := mustDecodeJSONEntity(t, tt.input).Validate()
			fieldErr, ok := errors.AsType[*FieldError](err)
			if !ok {
				t.Fatalf("Validate() = %v (%T), want a *FieldError", err, err)
			}
			if fieldErr.Record != 0 {
				t.Errorf("Validate() set record %d, want it left to the caller", fieldErr.Record)
			}
			if diff := cmp.Diff(tt.want, fieldErr.Error()); diff != "" {
				t.Errorf("unexpected error (-want +got):\n%s", diff)
			}
		})
	}
}

// TestEntityValidate_HandBuilt covers values that Decode never produces.
func TestEntityValidate_HandBuilt(t *testing.T) {
	t.Parallel()

	entity := &Entity{
		Key:        &Key{Kind: "Task", ID: 1},
		Properties: []Property{{Name: "a", Value: Value{Type: KeyType, Value: (*Key)(nil)}}},
	}
	err := entity.Validate()
	if want := "properties[0].value: must not be null"; err == nil || err.Error() != want {
		t.Errorf("Validate() = %v, want %q", err, want)
	}
}

// TestEntityValidate_DeepPath checks the path of an error far below the
// entity, which is only put together once the error is found.
func TestEntityValidate_DeepPath(t *testing.T) {
	t.Parallel()

	const depth = 300

	t.Run("key", func(t *testing.T) {
		t.Parallel()

		// The root of the key path has no kind.
		key := &Key{ID: 1}
		for range depth {
			key = &Key{Kind: "Task", ID: 1, Parent: key}
		}
		entity := &Entity{Key: key}

		err := entity.Validate()
		if want := "key" + strings.Repeat(".parent", depth) + ".kind: must not be empty"; err == nil || err.Error() != want {
			t.Errorf("Validate() = %v, want %q", err, want)
		}
	})

	t.Run("value", func(t *testing.T) {
		t.Parallel()

		// The second element of the innermost array is out of range.
		value := Value{Type: ArrayType, Value: []Value{
			{Type: IntType, Value: int64(1)},
			{Type: GeoPointType, Value: GeoPoint{Lat: 91}},
		}}
		for range depth {
			value = Value{Type: EntityType, Value: []Property{
				{Name: "a", Value: Value{Type: IntType, Value: int64(1)}},
				{Name: "b", Value: value},
			}}
		}
		entity := &Entity{Key: &Key{Kind: "Task", ID: 1}, Properties: []Property{{Name: "p", Value: value}}}

		err := entity.Validate()
		if want := "properties[0].value" + strings.Repeat("[1].value", depth+1) + ".lat: must be between -90 and 90, got 91"; err == nil || err.Error() != want {
			t.Errorf("Validate() = %v, want %q", err, want)
		}
	})
}

func TestKeyIncomplete(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		key  Key
		want bool
	}{
		{name: "id", key: Key{Kind: "Task", ID: 1}, want: false},
		{name: "name", key: Key{Kind: "Task", Name: "a"}, want: false},
		{name: "neither", key: Key{Kind: "Task"}, want: true},
		{name: "neither under a complete parent", key: Key{Kind: "Task", Parent: &Key{Kind: "List", ID: 1}}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.key.Incomplete(); got != tt.want {
				t.Errorf("Incomplete() = %t, want %t", got, tt.want)
			}
		})
	}
}
