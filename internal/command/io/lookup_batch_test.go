package io

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	clouddatastore "cloud.google.com/go/datastore"

	"github.com/karupanerura/dutil/internal/datastore"
)

// fakeEntityGetter finds the keys whose names start with "found", and fails
// on a request larger than one Datastore lookup accepts.
type fakeEntityGetter struct {
	batchSizes []int
	failName   string
}

func (g *fakeEntityGetter) GetMulti(_ context.Context, keys []*clouddatastore.Key, dst any) error {
	g.batchSizes = append(g.batchSizes, len(keys))
	if len(keys) > datastore.MaxLookupKeys {
		return fmt.Errorf("too many keys: %d", len(keys))
	}

	entities := dst.([]*datastore.Entity)
	mErr := make(datastore.MultiError, len(keys))
	failed := false
	for i, key := range keys {
		switch {
		case key.Name == g.failName:
			mErr[i] = errors.New("boom")
			failed = true
		case strings.HasPrefix(key.Name, "found"):
			entities[i] = &datastore.Entity{Key: datastore.FromDatastoreKey(key)}
		default:
			mErr[i] = datastore.ErrNoSuchEntity
			failed = true
		}
	}
	if failed {
		return mErr
	}
	return nil
}

func TestLookupEntities_Batches(t *testing.T) {
	keys := make([]*clouddatastore.Key, 2001)
	for i := range keys {
		name := fmt.Sprintf("missing%04d", i)
		if i%999 == 0 {
			name = fmt.Sprintf("found%04d", i)
		}
		keys[i] = clouddatastore.NameKey("Task", name, nil)
	}

	getter := &fakeEntityGetter{}
	entities, err := lookupEntities(t.Context(), getter, keys)
	if err != nil {
		t.Fatalf("lookupEntities: %v", err)
	}

	if want := []int{1000, 1000, 1}; fmt.Sprint(getter.batchSizes) != fmt.Sprint(want) {
		t.Errorf("batch sizes = %v, want %v", getter.batchSizes, want)
	}
	if len(entities) != len(keys) {
		t.Fatalf("got %d entities, want %d", len(entities), len(keys))
	}
	for i, entity := range entities {
		found := strings.HasPrefix(keys[i].Name, "found")
		switch {
		case found && (entity == nil || entity.Key.Name != keys[i].Name):
			t.Errorf("entities[%d] = %+v, want key %s", i, entity, keys[i].Name)
		case !found && entity != nil:
			t.Errorf("entities[%d] = %+v, want nil", i, entity)
		}
	}
}

func TestLookupEntities_ErrorNamesTheKey(t *testing.T) {
	keys := make([]*clouddatastore.Key, 1500)
	for i := range keys {
		keys[i] = clouddatastore.NameKey("Task", fmt.Sprintf("found%04d", i), nil)
	}

	getter := &fakeEntityGetter{failName: "found1234"}
	_, err := lookupEntities(t.Context(), getter, keys)
	if err == nil {
		t.Fatal("lookupEntities succeeded, want an error")
	}
	if !strings.Contains(err.Error(), "found1234") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("error = %v, want it to name found1234 and its cause", err)
	}
}
