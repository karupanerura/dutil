package io

import (
	"context"
	"fmt"
	"github.com/karupanerura/dutil/internal/command"
	"github.com/karupanerura/dutil/internal/datastore"
	"log"
)

type UpdateCommand struct {
	DatastoreOptions
	Force  bool `name:"force" short:"f" optional:"" env:"DATASTORE_CLI_FORCE_UPDATE" help:"Force update without confirmation"`
	Commit bool `name:"commit" short:"c" optional:"" help:"Commit transaction without confirmation"`
	Silent bool `name:"silent" short:"s" optional:"" help:"Silent mode"`
}

func (r *UpdateCommand) Run(ctx context.Context, opts command.GlobalOptions) error {
	// Nothing may happen for input that cannot be written as a whole.
	entities, err := readMutationInput(opts.Stdin, mutationUpdate)
	if err != nil {
		return err
	}

	client, err := r.DatastoreOptions.CreateClient(ctx)
	if err != nil {
		return err
	}
	defer client.Close()

	keys := make(datastore.Keys, len(entities))
	mutations := make([]*datastore.Mutation, len(entities))
	for i, entity := range entities {
		keys[i] = entity.Key
		mutations[i] = datastore.NewUpdate(entity.Key.ToDatastore(), entity)
	}

	// pre confirmation
	if !r.Silent {
		log.Printf("%d keys to update:", len(keys))
		for _, key := range keys {
			log.Println(key.String())
		}
	}
	if !r.Force && !confirm("Update these entities?") {
		return fmt.Errorf("aborted")
	}

	if _, err = client.RunInTransaction(ctx, func(tx *datastore.Transaction) error {
		if _, err := tx.Mutate(mutations...); err != nil {
			return fmt.Errorf("client.Mutate: %w", err)
		}

		// post confirmation
		if !r.Force && !r.Commit && !confirm("Commit?") {
			return fmt.Errorf("aborted")
		}

		return nil
	}); err != nil {
		return fmt.Errorf("client.RunInTransaction: %w", err)
	}

	return nil
}
