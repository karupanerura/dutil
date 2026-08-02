package datastore

import (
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
