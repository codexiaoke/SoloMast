// Command mesh-relay supervises a single operator-provisioned EasyTier relay independently of the panel.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"solomast/internal/mesh"
	"solomast/internal/mesh/pgstore"
	"solomast/internal/platform/pgdb"
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "solomast-mesh-relay:", err)
		os.Exit(1)
	}
}

func run(parent context.Context) error {
	ctx, stop := signal.NotifyContext(parent, syscall.SIGTERM, os.Interrupt)
	defer stop()
	slots, err := mesh.LoadIssuers(os.Getenv("SOLOMAST_MESH_ISSUERS"))
	core, secret, dsn := os.Getenv("SOLOMAST_EASYTIER_CORE"), os.Getenv("SOLOMAST_MESH_RELAY_SECRET_FILE"), os.Getenv("SOLOMAST_DATABASE_URL")
	if err != nil || dsn == "" || !filepath.IsAbs(core) || !filepath.IsAbs(secret) {
		return errors.New("check issuer configuration, database and relay component paths")
	}
	for _, i := range slots {
		for _, r := range i.Relays {
			if r.ID != os.Getenv("SOLOMAST_MESH_RELAY_ID") {
				continue
			}
			pool, err := pgdb.Open(ctx, dsn)
			if err != nil {
				return errors.New("relay database unavailable")
			}
			defer pool.Close()
			proc := &relayProcess{ctx: ctx, issuer: i, slot: r, core: core, secretFile: secret}
			store := &pgstore.Store{Pool: pool}
			if err := store.Supervise(ctx, i, r, proc.apply); err != nil && ctx.Err() == nil {
				return errors.New("relay control session lost or already in use")
			}
			return nil
		}
	}
	return errors.New("unknown managed relay")
}
