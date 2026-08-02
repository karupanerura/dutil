package datastore

import (
	"net/url"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestKeySetNamespace(t *testing.T) {
	t.Parallel()

	key := &Key{
		Kind: "Baz",
		Name: "BazName",
		Parent: &Key{
			Kind: "Bar",
			ID:   1,
			Parent: &Key{
				Kind: "Foo",
				Name: "FooName",
			},
		},
	}
	key.SetNamespace("ns1")

	expected := &Key{
		Kind:      "Baz",
		Name:      "BazName",
		Namespace: "ns1",
		Parent: &Key{
			Kind:      "Bar",
			ID:        1,
			Namespace: "ns1",
			Parent: &Key{
				Kind:      "Foo",
				Name:      "FooName",
				Namespace: "ns1",
			},
		},
	}
	if df := cmp.Diff(expected, key); df != "" {
		t.Errorf("unexpected key after SetNamespace (-want +got):\n%s", df)
	}
}

func TestKeySetNamespaceNilReceiver(t *testing.T) {
	t.Parallel()

	var key *Key
	key.SetNamespace("ns1") // must not panic
}

func TestParseTextProtoKeyEmptyPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "empty input",
			input: "",
		},
		{
			name:  "partition only",
			input: `partition_id: { namespace_id: "ns1" }`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			key, err := ParseTextProtoKey([]byte(tt.input))
			if err == nil {
				t.Fatalf("ParseTextProtoKey(%q) = %v, want an error", tt.input, key)
			}
			if !strings.Contains(err.Error(), "empty path") {
				t.Errorf("ParseTextProtoKey(%q) error = %q, want it to mention the empty path", tt.input, err)
			}
		})
	}
}

func TestParseEncodedProtoKeyEmptyPath(t *testing.T) {
	t.Parallel()

	input := url.QueryEscape(`partition_id: { namespace_id: "ns1" }`)
	key, err := ParseEncodedProtoKey(input)
	if err == nil {
		t.Fatalf("ParseEncodedProtoKey(%q) = %v, want an error", input, key)
	}
	if !strings.Contains(err.Error(), "empty path") {
		t.Errorf("ParseEncodedProtoKey(%q) error = %q, want it to mention the empty path", input, err)
	}
}

func TestParseTextProtoKeyValidKey(t *testing.T) {
	t.Parallel()

	key, err := ParseTextProtoKey([]byte(`partition_id: { namespace_id: "ns1" } path: { kind: "Foo" name: "FooName" }`))
	if err != nil {
		t.Fatal(err)
	}

	expected := &Key{Kind: "Foo", Name: "FooName", Namespace: "ns1"}
	if df := cmp.Diff(expected, key); df != "" {
		t.Errorf("unexpected key (-want +got):\n%s", df)
	}
}
