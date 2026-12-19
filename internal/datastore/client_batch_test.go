package datastore

import (
	"context"
	"fmt"
	"strings"
	"testing"

	clouddatastore "cloud.google.com/go/datastore"
	"cloud.google.com/go/datastore/apiv1/datastorepb"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// fakeLookupClient finds the keys whose names start with "found" and reports
// the others missing. It defers keys while deferRounds is positive.
type fakeLookupClient struct {
	datastorepb.DatastoreClient
	requests    [][]*datastorepb.Key
	deferRounds int
}

func (c *fakeLookupClient) Lookup(_ context.Context, req *datastorepb.LookupRequest, _ ...grpc.CallOption) (*datastorepb.LookupResponse, error) {
	c.requests = append(c.requests, req.Keys)
	if len(req.Keys) > MaxLookupKeys {
		return nil, fmt.Errorf("too many keys: %d", len(req.Keys))
	}

	res := &datastorepb.LookupResponse{}
	keys := req.Keys
	if c.deferRounds > 0 {
		c.deferRounds--
		// Answer the first key and defer the rest, as Datastore may.
		res.Deferred = keys[1:]
		keys = keys[:1]
	}
	for _, key := range keys {
		name := key.Path[len(key.Path)-1].GetName()
		result := &datastorepb.EntityResult{Entity: &datastorepb.Entity{Key: key}}
		if strings.HasPrefix(name, "found") {
			var version int64
			fmt.Sscanf(name, "found%d", &version)
			result.Version = version + 1
			result.CreateTime = timestamppb.Now()
			result.UpdateTime = timestamppb.Now()
			res.Found = append(res.Found, result)
		} else {
			res.Missing = append(res.Missing, result)
		}
	}
	return res, nil
}

func lookupTestKeys(n int, found func(int) bool) []*clouddatastore.Key {
	keys := make([]*clouddatastore.Key, n)
	for i := range keys {
		name := fmt.Sprintf("missing%d", i)
		if found(i) {
			name = fmt.Sprintf("found%d", i)
		}
		keys[i] = clouddatastore.NameKey("Task", name, nil)
		keys[i].Namespace = "ns"
	}
	return keys
}

func TestGetMetadataMulti_Batches(t *testing.T) {
	keys := lookupTestKeys(2001, func(i int) bool { return i%2 == 0 })
	fake := &fakeLookupClient{deferRounds: 2}
	c := &LowLevelClient{lc: fake, dataset: "p"}

	metas, err := c.GetMetadataMulti(t.Context(), keys)
	if err != nil {
		t.Fatalf("GetMetadataMulti: %v", err)
	}

	for i, req := range fake.requests {
		if len(req) > MaxLookupKeys {
			t.Errorf("request %d has %d keys", i, len(req))
		}
	}
	if len(metas) != len(keys) {
		t.Fatalf("got %d metadata, want %d", len(metas), len(keys))
	}
	for i, meta := range metas {
		if i%2 != 0 {
			if meta != nil {
				t.Errorf("metas[%d] = %+v, want nil for a missing entity", i, meta)
			}
			continue
		}
		if meta == nil || meta.Version != int64(i)+1 {
			t.Errorf("metas[%d] = %+v, want version %d", i, meta, i+1)
		}
	}
}

func TestGetMetadataMulti_GivesUpWithoutProgress(t *testing.T) {
	keys := lookupTestKeys(3, func(int) bool { return true })
	fake := &stallingLookupClient{}
	c := &LowLevelClient{lc: fake, dataset: "p"}

	if _, err := c.GetMetadataMulti(t.Context(), keys); err == nil {
		t.Fatal("GetMetadataMulti succeeded, want an error")
	}
	if fake.calls != maxLookupAttemptsWithoutProgress {
		t.Errorf("Lookup was called %d times, want %d", fake.calls, maxLookupAttemptsWithoutProgress)
	}
}

func TestGetMetadataMulti_Cancelled(t *testing.T) {
	keys := lookupTestKeys(3, func(int) bool { return true })
	fake := &stallingLookupClient{}
	c := &LowLevelClient{lc: fake, dataset: "p"}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.GetMetadataMulti(ctx, keys); err != context.Canceled {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if fake.calls != 0 {
		t.Errorf("Lookup was called %d times after cancellation", fake.calls)
	}
}

// stallingLookupClient defers every key.
type stallingLookupClient struct {
	datastorepb.DatastoreClient
	calls int
}

func (c *stallingLookupClient) Lookup(_ context.Context, req *datastorepb.LookupRequest, _ ...grpc.CallOption) (*datastorepb.LookupResponse, error) {
	c.calls++
	return &datastorepb.LookupResponse{Deferred: req.Keys}, nil
}
