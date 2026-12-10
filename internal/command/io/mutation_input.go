package io

import (
	"encoding/json"
	"fmt"
	"github.com/karupanerura/dutil/internal/datastore"
	"io"
)

func readMutationInput(r io.Reader, op string) ([]*datastore.Entity, error) {
	d := json.NewDecoder(r)
	var entities []*datastore.Entity
	for {
		var raw json.RawMessage
		err := d.Decode(&raw)
		if err == io.EOF {
			return entities, nil
		}
		if err != nil {
			offset := d.InputOffset()
			if syntax, ok := err.(*json.SyntaxError); ok {
				offset = syntax.Offset
			} else if err == io.ErrUnexpectedEOF {
				n, _ := io.Copy(io.Discard, d.Buffered())
				offset += n
			}
			return nil, fmt.Errorf("record %d, root at offset %d: %w", len(entities)+1, offset, err)
		}
		entity, err := datastore.DecodeMutationEntity(raw, op == "update")
		if err != nil {
			return nil, fmt.Errorf("record %d, %w", len(entities)+1, err)
		}
		entities = append(entities, entity)
	}
}
