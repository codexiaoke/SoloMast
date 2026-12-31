package pgstore

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"solomast/internal/configs"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// Change rechecks the scope and preview under the same locks as version insertion.
func (s *Store) Change(ctx context.Context, a configs.Actor, c configs.Change) (configs.Preview, error) {
	var plan configs.Preview
	e := c.Entry
	err := pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		index, err := load(ctx, tx, a, e.ProjectID, true)
		if err != nil {
			return err
		}
		if c.ReviewID != "" {
			if !index.CanManage {
				return configs.Denied()
			}
			pos := slices.IndexFunc(index.Pending, func(r configs.Revision) bool { return r.ID == c.ReviewID && r.Entry == e })
			if pos < 0 {
				return configs.Conflict()
			}
			if c.Action == "reject" {
				plan.State = "rejected"
				return s.review(ctx, tx, a, c, plan.State)
			}
			if index.Pending[pos].Revision != c.BaseRevision+1 {
				return configs.Conflict()
			}
		}
		plan, err = configs.Plan(a, c, index)
		if err != nil || c.Action == "preview" {
			return err
		}
		if c.Action != "publish" {
			return configs.Invalid()
		}
		plan.State = "published"
		if c.ReviewID != "" {
			return s.review(ctx, tx, a, c, plan.State)
		}
		if plan.Approval {
			if len(index.Pending) >= 32 {
				return apperr.Conflict("CONFIG_PENDING_LIMIT", "Review existing proposals first.")
			}
			for _, r := range index.Pending {
				if r.Entry == e && r.Revision == c.BaseRevision+1 {
					return configs.Conflict()
				}
			}
			plan.State = "pending"
		}
		key := id.NewConfigChange()
		author := a.Name
		if !a.Agent.IsZero() {
			author = "Agent · " + a.Name
		}
		_, err = tx.Exec(ctx, `INSERT INTO configs.changes (workspace_id,id,project_id,environment,service_id,name,revision,state,format,content,removed,author)
  VALUES($1,$2,NULLIF($3,''),$4,$5,$6,$7,$8,$9,$10,$11,$12)`, a.Workspace, key, e.ProjectID, e.Environment, e.ServiceID, e.Name, c.BaseRevision+1, plan.State, e.Format, e.Content, e.Removed, author)
		if err != nil {
			return err
		}
		return s.audit(ctx, tx, a, plan.State, key)
	})
	return plan, err
}

func (s *Store) review(ctx context.Context, tx pgx.Tx, a configs.Actor, c configs.Change, state string) error {
	tag, err := tx.Exec(ctx, `UPDATE configs.changes SET state=$4,reviewer=$5,created_at=now() WHERE workspace_id=$1 AND project_id=$2 AND id=$3 AND state='pending'`, a.Workspace, c.Entry.ProjectID, c.ReviewID, state, a.Name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return configs.Conflict()
	}
	return s.audit(ctx, tx, a, state, c.ReviewID)
}
