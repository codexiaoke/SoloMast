// Package pgstore builds a workspace topology from confirmed source records and owner annotations.
package pgstore

import (
	"context"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/pgdb"
	"solomast/internal/topology"
)

//go:embed catalog.sql
var catalog string

//go:embed graph.sql
var graph string

// Store reads the snapshot in one statement, without copying the other domains' secrets.
type Store struct {
	Pool  *pgxpool.Pool
	Audit func(context.Context, pgx.Tx, access.AuditEntry) error
}

// Read uses the same visibility rules for the graph, each traversal and both link endpoints.
func (s *Store) Read(ctx context.Context, a topology.Actor, focus string) (topology.Snapshot, error) {
	var g topology.Snapshot
	err := s.Pool.QueryRow(ctx, catalog+graph, a.Workspace, a.User, focus).
		Scan(&g.Nodes, &g.Edges, &g.Dependencies, &g.Dependents, &g.Incomplete)
	return g, err
}

func conflict() error {
	return apperr.Conflict("TOPOLOGY_CHANGED", "Reload the topology and check the manual annotations.")
}

// Write serializes link validation with annotation removal. The immutable link ID
// prevents a delayed removal from deleting a new link between the same resources.
func (s *Store) Write(ctx context.Context, a topology.Actor, c topology.Change) error {
	err := pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		// Lock the workspace before the grant so removal cannot race endpoint validation.
		var owner bool
		err := tx.QueryRow(ctx, `SELECT m.role='owner' AND u.role='super_admin' AND u.is_active
 FROM access.workspaces w JOIN access.workspace_members m ON m.workspace_id=w.id
 JOIN access.users u ON u.id=m.user_id WHERE w.id=$1 AND m.user_id=$2
 FOR UPDATE OF w FOR SHARE OF m,u`, a.Workspace, a.User).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !owner {
			return apperr.Forbidden("TOPOLOGY_OWNER", "Workspace owner required.")
		}
		if err != nil {
			return err
		}
		var tag pgconn.CommandTag
		switch c.Action {
		case "register":
			tag, err = tx.Exec(ctx, `INSERT INTO topology.resources(workspace_id,id,kind,label) VALUES($1,$2,$3,$4)`,
				a.Workspace, c.ID, c.Kind, c.Label)
		case "forget":
			// A revoked host must not pin an annotation forever. Hidden projects still count as live endpoints.
			tag, err = tx.Exec(ctx, catalog+`
 , present AS (
    SELECT id FROM inventory
    UNION ALL SELECT id FROM projects.projects WHERE workspace_id=$1
    UNION ALL SELECT id FROM projects.environment_services WHERE workspace_id=$1
 ), removed AS (
    DELETE FROM topology.resources WHERE workspace_id=$1 AND id=$3
      AND NOT EXISTS (SELECT FROM topology.links l JOIN present p
        ON p.id=CASE WHEN l.consumer_id=$3 THEN l.provider_id ELSE l.consumer_id END
        WHERE l.workspace_id=$1 AND (l.consumer_id=$3 OR l.provider_id=$3))
    RETURNING id
 ), orphaned AS (
    DELETE FROM topology.links WHERE workspace_id=$1 AND (consumer_id=$3 OR provider_id=$3)
      AND EXISTS (SELECT FROM removed)
 )
 SELECT id FROM removed`, a.Workspace, a.User, c.ID)
		case "link":
			tag, err = tx.Exec(ctx, catalog+`
 INSERT INTO topology.links(workspace_id,id,consumer_id,provider_id,relation)
 SELECT $1,$3,$4,$5,$6 WHERE EXISTS (SELECT FROM inventory WHERE id=$4)
 AND EXISTS (SELECT FROM inventory WHERE id=$5)`, a.Workspace, a.User, c.ID, c.Consumer, c.Provider, c.Relation)
		case "unlink":
			tag, err = tx.Exec(ctx, catalog+`
 DELETE FROM topology.links WHERE workspace_id=$1 AND id=$3
 AND consumer_id IN (SELECT id FROM inventory) AND provider_id IN (SELECT id FROM inventory)`, a.Workspace, a.User, c.ID)
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return conflict()
		}
		return s.Audit(ctx, tx, access.AuditEntry{WorkspaceID: a.Workspace, ActorID: a.User,
			Action: "topology." + c.Action, TargetType: "topology", TargetID: c.ID, Result: access.AuditResultSuccess})
	})
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "23505" {
		return conflict()
	}
	return err
}
