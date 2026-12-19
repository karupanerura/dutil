package datastore

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"unsafe"

	"cloud.google.com/go/datastore"
	"cloud.google.com/go/datastore/apiv1/datastorepb"
)

func NewClient(ctx context.Context, opts Options) (*datastore.Client, error) {
	if opts.Emulator != "" {
		// The Datastore SDK selects emulator mode through this environment
		// variable. dutil is a CLI, so this process-wide side effect is intentional.
		os.Setenv("DATASTORE_EMULATOR_HOST", opts.Emulator)
	}
	return datastore.NewClientWithDatabase(ctx, opts.ProjectID, opts.DatabaseID)
}

type LowLevelClient struct {
	c          *datastore.Client
	lc         datastorepb.DatastoreClient
	dataset    string
	databaseID string
}

// NewLowLevelClient extracts the Datastore SDK's private client, dataset, and
// databaseID fields. Metadata lookup needs those values, which the SDK does not
// expose through its public API. Keep TestNewLowLevelClientSDKCompatibility in
// sync with cloud.google.com/go/datastore upgrades.
func NewLowLevelClient(client *datastore.Client) *LowLevelClient {
	pv := reflect.ValueOf(client)
	sv := pv.Elem()
	lc := extractPrivateField[datastorepb.DatastoreClient](sv, "client")
	dataset := extractPrivateField[string](sv, "dataset")
	databaseID := extractPrivateField[string](sv, "databaseID")
	return &LowLevelClient{c: client, lc: lc, dataset: dataset, databaseID: databaseID}
}

func extractPrivateField[T any](sv reflect.Value, fieldName string) T {
	fv := sv.FieldByName(fieldName)
	cfv := reflect.NewAt(fv.Type(), unsafe.Pointer(fv.UnsafeAddr())).Elem()
	return cfv.Interface().(T)
}

// MaxLookupKeys is the largest number of keys that one Datastore lookup
// request accepts.
const MaxLookupKeys = 1000

// maxLookupAttemptsWithoutProgress bounds how many lookup requests in a row
// may return only deferred keys before GetMetadataMulti gives up.
const maxLookupAttemptsWithoutProgress = 5

// GetMetadataMulti returns the metadata of each key, in the order of keys.
// The metadata of a missing entity is nil. Keys are looked up in batches of
// at most MaxLookupKeys, and keys that Datastore defers are retried.
func (c *LowLevelClient) GetMetadataMulti(ctx context.Context, keys []*datastore.Key) ([]*EntityMetadata, error) {
	metas := make([]*EntityMetadata, len(keys))
	for start := 0; start < len(keys); start += MaxLookupKeys {
		end := min(start+MaxLookupKeys, len(keys))
		if err := c.lookupMetadata(ctx, keys[start:end], metas[start:end]); err != nil {
			return nil, err
		}
	}
	return metas, nil
}

func (c *LowLevelClient) lookupMetadata(ctx context.Context, keys []*datastore.Key, dst []*EntityMetadata) error {
	indexes := make(map[string][]int, len(keys))
	pending := make([]*datastorepb.Key, 0, len(keys))
	for i, key := range keys {
		lowLevelKey := c.toLowLevelKey(key)
		id := lowLevelKeyID(lowLevelKey)
		if _, ok := indexes[id]; !ok {
			pending = append(pending, lowLevelKey)
		}
		indexes[id] = append(indexes[id], i)
	}

	attemptsWithoutProgress := 0
	for len(pending) != 0 {
		if err := ctx.Err(); err != nil {
			return err
		}

		res, err := c.lc.Lookup(ctx, &datastorepb.LookupRequest{
			ProjectId:  c.dataset,
			DatabaseId: c.databaseID,
			Keys:       pending,
		})
		if err != nil {
			return err
		}

		for _, result := range res.Found {
			id := lowLevelKeyID(result.GetEntity().GetKey())
			idx, ok := indexes[id]
			if !ok {
				return fmt.Errorf("lookup returned a key that was not requested: %v", result.GetEntity().GetKey())
			}
			meta := &EntityMetadata{
				CreateTime: result.CreateTime.AsTime(),
				UpdateTime: result.UpdateTime.AsTime(),
				Version:    result.Version,
			}
			for _, i := range idx {
				dst[i] = meta
			}
		}
		// Missing entities keep nil metadata.

		if len(res.Found) == 0 && len(res.Missing) == 0 && len(res.Deferred) != 0 {
			attemptsWithoutProgress++
			if attemptsWithoutProgress >= maxLookupAttemptsWithoutProgress {
				return fmt.Errorf("lookup deferred %d keys %d times in a row", len(res.Deferred), attemptsWithoutProgress)
			}
		} else {
			attemptsWithoutProgress = 0
		}
		pending = res.Deferred
	}
	return nil
}

// lowLevelKeyID identifies a key by its namespace and path, which is how keys
// in a lookup response are matched with the requested ones.
func lowLevelKeyID(key *datastorepb.Key) string {
	var b strings.Builder
	b.WriteString(key.GetPartitionId().GetNamespaceId())
	for _, el := range key.GetPath() {
		b.WriteString("\x00")
		b.WriteString(el.GetKind())
		switch id := el.GetIdType().(type) {
		case *datastorepb.Key_PathElement_Id:
			fmt.Fprintf(&b, "\x00i%d", id.Id)
		case *datastorepb.Key_PathElement_Name:
			fmt.Fprintf(&b, "\x00n%s", id.Name)
		}
	}
	return b.String()
}

func (c *LowLevelClient) toLowLevelKey(src *datastore.Key) *datastorepb.Key {
	k := src
	var path []*datastorepb.Key_PathElement
	for {
		el := &datastorepb.Key_PathElement{Kind: k.Kind}
		if k.ID != 0 {
			el.IdType = &datastorepb.Key_PathElement_Id{Id: k.ID}
		} else if k.Name != "" {
			el.IdType = &datastorepb.Key_PathElement_Name{Name: k.Name}
		}
		path = append(path, el)
		if k.Parent == nil {
			break
		}
		k = k.Parent
	}
	slices.Reverse(path)

	key := &datastorepb.Key{Path: path}
	if src.Namespace != "" {
		key.PartitionId = &datastorepb.PartitionId{
			NamespaceId: src.Namespace,
		}
	}
	return key
}
