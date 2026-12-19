package io

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	clouddatastore "cloud.google.com/go/datastore"
	"github.com/karupanerura/dutil/internal/command"
	"github.com/karupanerura/dutil/internal/datastore"
	"github.com/karupanerura/dutil/internal/parser"
)

type LookupCommand struct {
	DatastoreOptions
	Keys         []string `arg:"" name:"keys" help:"Keys to lookup (format: https://support.google.com/cloud/answer/6361641)"`
	WithMetadata bool     `name:"with-metadata" help:"Lookup with internal metadata in datastore (EXPERIMENTAL)"`
}

func (r *LookupCommand) Run(ctx context.Context, opts command.GlobalOptions) error {
	client, err := r.CreateClient(ctx)
	if err != nil {
		return err
	}
	defer client.Close()

	keyParser := &parser.KeyParser{Namespace: r.Namespace}
	keys, err := keyParser.ParseKeys(r.Keys)
	if err != nil {
		return fmt.Errorf("keyParser.ParseKeys: %w", err)
	}

	dsKeys := keys.ToDatastore()
	entities, err := lookupEntities(ctx, client, dsKeys)
	if err != nil {
		return err
	}

	if r.WithMetadata {
		var foundKeys []*clouddatastore.Key
		var foundIndexes []int
		for i, entity := range entities {
			if entity != nil {
				foundKeys = append(foundKeys, dsKeys[i])
				foundIndexes = append(foundIndexes, i)
			}
		}

		metas, err := datastore.NewLowLevelClient(client).GetMetadataMulti(ctx, foundKeys)
		if err != nil {
			return err
		}
		for j, i := range foundIndexes {
			entities[i].Metadata = metas[j]
		}
	}

	encoder := json.NewEncoder(opts.Stdout)
	for _, entity := range entities {
		if err := encoder.Encode(entity); err != nil {
			return err
		}
	}
	return nil
}

type entityGetter interface {
	GetMulti(ctx context.Context, keys []*clouddatastore.Key, dst any) error
}

// lookupEntities looks up keys in batches of at most datastore.MaxLookupKeys
// and returns the entities in the order of keys, nil for a missing entity.
func lookupEntities(ctx context.Context, client entityGetter, keys []*clouddatastore.Key) ([]*datastore.Entity, error) {
	entities := make([]*datastore.Entity, len(keys))
	var errs []error
	for start := 0; start < len(keys); start += datastore.MaxLookupKeys {
		end := min(start+datastore.MaxLookupKeys, len(keys))
		err := client.GetMulti(ctx, keys[start:end], entities[start:end])
		if err == nil {
			continue
		}

		var mErr datastore.MultiError
		if !errors.As(err, &mErr) {
			return nil, err
		}
		for i, err := range mErr {
			switch {
			case err == nil:
			case errors.Is(err, datastore.ErrNoSuchEntity):
				entities[start+i] = nil
			default:
				errs = append(errs, fmt.Errorf("key %s: %w", keys[start+i].String(), err))
			}
		}
	}
	if len(errs) != 0 {
		return nil, errors.Join(errs...)
	}
	return entities, nil
}
