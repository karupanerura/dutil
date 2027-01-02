package io

import (
	"context"
	"fmt"
	"github.com/karupanerura/dutil/internal/command"
	"github.com/karupanerura/dutil/internal/datastore"
	"log"
)

type UpsertCommand struct {
	DatastoreOptions
	Force  bool `name:"force" short:"f" optional:"" env:"DATASTORE_CLI_FORCE_UPSERT" help:"Force upsert without confirmation"`
	Commit bool `name:"commit" short:"c" optional:"" help:"Commit transaction without confirmation"`
	Silent bool `name:"silent" short:"s" optional:"" help:"Silent mode"`
}

func (r *UpsertCommand) Run(ctx context.Context, opts command.GlobalOptions) error {
	// Nothing may happen for input that cannot be written as a whole.
	entities, err := readMutationInput(opts.Stdin, mutationUpsert)
	if err != nil {
		return err
	}

	client, err := r.DatastoreOptions.CreateClient(ctx)
	if err != nil {
		return err
	}
	defer client.Close()

	keys := make(datastore.Keys, len(entities))
	for i, entity := range entities {
		keys[i] = entity.Key
	}

	// pre confirmation
	if !r.Silent {
		log.Printf("%d keys to upsert:", len(keys))
		for _, key := range keys {
			log.Println(key.String())
		}
	}
	if !r.Force && !confirm("Update or insert these entities?") {
		return fmt.Errorf("aborted")
	}

	if _, err = client.RunInTransaction(ctx, func(tx *datastore.Transaction) error {
		if _, err := tx.PutMulti(keys.ToDatastore(), entities); err != nil {
			return fmt.Errorf("client.PutMulti: %w", err)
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
