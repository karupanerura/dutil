package io

import (
	"errors"
	"fmt"
	"io"

	"github.com/karupanerura/dutil/internal/datastore"
)

// mutation is what a command does with each entity in its input. It decides
// the one input rule that is not the same for every command.
type mutation int

const (
	mutationInsert mutation = iota
	mutationUpdate
	mutationUpsert
)

// readMutationInput reads every entity from r and checks that m can write it.
//
// It returns either the whole input or the first problem, located by record
// and field. A command must therefore call it before it creates a client,
// builds mutations or asks for confirmation: all of the commands write their
// input in a single transaction, so one bad record means that nothing should
// happen at all.
func readMutationInput(r io.Reader, m mutation) ([]*datastore.Entity, error) {
	decoder := datastore.NewJSONDecoder(r)
	var entities []*datastore.Entity
	for {
		var entity *datastore.Entity
		if err := decoder.Decode(&entity); err == io.EOF {
			return entities, nil
		} else if err != nil {
			return nil, fmt.Errorf("invalid input: %w", err)
		}
		if err := m.check(entity); err != nil {
			return nil, fmt.Errorf("invalid input: %w", decoder.RecordError(err))
		}
		entities = append(entities, entity)
	}
}

// check reports why m cannot write entity, which is nil for a null record.
func (m mutation) check(entity *datastore.Entity) error {
	if entity == nil {
		// The read commands write null for an entity that does not exist.
		return errors.New("expected entity object, got null")
	}
	if err := entity.Validate(); err != nil {
		return err
	}
	// Datastore allocates the ID of an incomplete key when it inserts the
	// entity, which is also what an upsert of such a key does. An update
	// has to name the entity that it replaces.
	if m == mutationUpdate && entity.Key.Incomplete() {
		return &datastore.FieldError{Path: "key", Err: errors.New("must have an id or a name to update an entity")}
	}
	return nil
}
