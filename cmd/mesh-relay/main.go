// Command mesh-relay supervises operator-provisioned EasyTier relays independently of the panel.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"solomast/internal/mesh"
	"solomast/internal/mesh/pgstore"
	"solomast/internal/platform/id"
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
	managed := len(os.Args) == 2 && os.Args[1] == "--managed"
	if len(os.Args) > 1 && !managed {
		return errors.New("invalid relay options")
	}
	slots, err := mesh.LoadIssuers(os.Getenv("SOLOMAST_MESH_ISSUERS"))
	core, secret, dsn := os.Getenv("SOLOMAST_EASYTIER_CORE"), os.Getenv("SOLOMAST_MESH_RELAY_SECRET_FILE"), os.Getenv("SOLOMAST_DATABASE_URL")
	node, slot, dir := os.Getenv("SOLOMAST_MESH_NODE"), os.Getenv("SOLOMAST_MESH_RELAY_ID"), os.Getenv("SOLOMAST_MESH_RELAY_SECRETS_DIR")
	if err != nil || dsn == "" || !filepath.IsAbs(core) || (slot == "") == (node == "") {
		return errors.New("check issuer configuration, database and relay component paths")
	}
	if node != "" {
		info, err := os.Lstat(dir) //nolint:gosec // G703: The service unit selects this directory, never the management API.
		if secret != "" || !filepath.IsAbs(dir) || err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return errors.New("expected a private node secret directory")
		}
	} else if !filepath.IsAbs(secret) || dir != "" {
		return errors.New("expected a single relay secret file")
	}
	var workers []pgstore.RelayWorker
	var meter *nodeMeter
	var ws id.WorkspaceID
	for _, i := range slots {
		for _, r := range i.Relays {
			if r.Node != node || slot != "" && slot != r.ID {
				continue
			}
			// A host unit must never reconcile a slot approved for a different machine.
			if managed != (r.DeviceID != "") || managed && (r.DeviceID != os.Getenv("SOLOMAST_MESH_DEVICE_ID") || i.Workspace.String() != os.Getenv("SOLOMAST_MESH_WORKSPACE_ID")) {
				return errors.New("relay host approval mismatch")
			}
			key := secret
			if node != "" {
				key = filepath.Join(dir, i.Instance+".key")
			}
			ws = i.Workspace
			proc := &relayProcess{ctx: ctx, issuer: i, slot: r, core: core, secretFile: key}
			if r.Metered {
				if meter == nil {
					meter = new(nodeMeter)
				}
				proc.meter = meter
			}
			workers = append(workers, pgstore.RelayWorker{Slot: r.ID, Binding: r.Binding(i), Apply: proc.apply})
		}
	}
	if len(workers) == 0 {
		return errors.New("unknown managed relay")
	}
	pool, err := pgdb.Open(ctx, dsn)
	if err != nil {
		return errors.New("relay database unavailable")
	}
	defer pool.Close()
	store := &pgstore.Store{Pool: pool}
	var refresh func(*pgstore.RelaySession) error
	if meter != nil {
		if !supportsMeter(ctx, core) {
			return errors.New("expected a metered EasyTier relay build")
		}
		refresh = meter.refresh
	}
	if managed {
		// A successful exec alone does not prove that this node owns its database session.
		update := refresh
		announced := false
		refresh = func(session *pgstore.RelaySession) error {
			if update != nil {
				if err := update(session); err != nil {
					return err
				}
			}
			if announced {
				return nil
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			announced = true
			return notifyReady(os.Getenv("NOTIFY_SOCKET"))
		}
	}
	if err := store.Supervise(ctx, ws, node, workers, refresh); err != nil && ctx.Err() == nil {
		return errors.New("relay control session lost or already in use")
	}
	return nil
}

func notifyReady(path string) error {
	if path == "" {
		return errors.New("missing system service notification socket")
	}
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_, err = conn.Write([]byte("READY=1"))
	return err
}
