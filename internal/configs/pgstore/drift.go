package pgstore

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	"solomast/internal/appstore"
	"solomast/internal/configs"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// DriftHosts excludes revoked bindings even when old observations are retained.
func (s *Store) DriftHosts(ctx context.Context, a configs.Actor, device string) ([]configs.DriftHost, error) {
	rows, err := s.Pool.Query(ctx, `SELECT d.id,coalesce(nullif(d.snapshot->>'host',''),d.id),
 coalesce(d.snapshot @> '{"apps":true}' AND NOT d.snapshot @> '{"paused":true}',false),
 coalesce(h.enabled_by,''),coalesce(h.generation,0),h.checked_at,coalesce(h.issue,''),coalesce(h.items,'[]'::jsonb),
 EXISTS(SELECT FROM access.workspace_members m JOIN access.users u ON u.id=m.user_id
 WHERE m.workspace_id=$1 AND m.user_id=h.enabled_by AND m.role='owner' AND u.role='super_admin'
 AND u.is_active AND (u.expires_at IS NULL OR u.expires_at>now()))
 FROM devices.hosts d LEFT JOIN configs.drift_hosts h ON h.workspace_id=$1 AND h.device_id=d.id
 WHERE d.workspace_id=$1 AND d.revoked_at IS NULL AND ($2='' OR d.id=$2) ORDER BY d.id`, a.Workspace, device)
	if err != nil {
		return nil, err
	}
	hosts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (configs.DriftHost, error) {
		var h configs.DriftHost
		e := row.Scan(&h.DeviceID, &h.Name, &h.Allowed, &h.EnabledBy, &h.Generation, &h.CheckedAt, &h.Issue, &h.Items, &h.Authorized)
		return h, e
	})
	if err != nil || device != "" {
		return hosts, err
	}
	// Project permission overrides can change between observations. Resolve names for the current viewer.
	projects := map[string][]*configs.DriftItem{}
	var keys []string
	for n := range hosts {
		for j := range hosts[n].Items {
			i := &hosts[n].Items[j]
			if k := i.Source.ProjectID; k != "" {
				if projects[k] == nil {
					keys = append(keys, k)
				}
				projects[k] = append(projects[k], i)
			}
		}
	}
	if len(keys) == 0 {
		return hosts, nil
	}
	rows, err = s.Pool.Query(ctx, `SELECT p.id,p.name FROM projects.projects p
 WHERE p.workspace_id=$1 AND p.id=ANY($2::text[])
 AND NOT EXISTS (SELECT FROM access.project_permission_overrides o WHERE o.workspace_id=$1 AND o.user_id=$3
 AND o.project_id=p.id AND o.permission='project.read' AND o.effect='deny' AND (o.expires_at IS NULL OR o.expires_at>now()))`, a.Workspace, keys, a.User)
	if err != nil {
		return nil, err
	}
	var key, label string
	_, err = pgx.ForEachRow(rows, []any{&key, &label}, func() error {
		for _, i := range projects[key] {
			i.Project = label
		}
		return nil
	})
	return hosts, err
}

// DriftSources resolves device hints through confirmed workspace records. No credential column is selected.
func (s *Store) DriftSources(ctx context.Context, a configs.Actor, device string) (map[string]configs.DriftSource, error) {
	result := make(map[string]configs.DriftSource)
	rows, err := s.Pool.Query(ctx, `SELECT i.id,i.name,i.revision,i.locked OR i.state<>'running',v.release,v.compose,v.params
 FROM appstore.instances i JOIN appstore.revisions v ON v.workspace_id=$1 AND v.instance_id=i.id AND v.revision=i.revision
 WHERE i.workspace_id=$1 AND i.device_id=$2 AND i.placement_confirmed_at IS NOT NULL AND i.state<>'removed'`, a.Workspace, device)
	if err != nil {
		return nil, err
	}
	var key, kind string
	var src configs.DriftSource
	var v appstore.Revision
	_, err = pgx.ForEachRow(rows, []any{&key, &src.Label, &src.Revision, &src.Protected, &v.Release, &v.Compose, &v.Params}, func() error {
		for service, policy := range v.RestartPolicies() {
			src.Kind, src.Expected = "docker", policy
			result[key+"/"+service] = src
		}
		v = appstore.Revision{}
		return nil
	})
	if err != nil {
		return nil, err
	}
	rows, err = s.Pool.Query(ctx, `SELECT r.id,r.kind,r.name,r.applied,r.operation<>'' OR r.state<>'running' OR r.applied<>r.revision,
 r.applied_digest,r.applied_ports,coalesce(v.spec->>'environment',''),coalesce(v.spec->>'projectId','')
 FROM ingress.resources r JOIN ingress.versions v ON v.workspace_id=$1 AND v.id=r.id AND v.revision=r.applied
 WHERE r.workspace_id=$1 AND r.device_id=$2 AND r.kind IN ('site','gateway','runtime') AND r.applied>0 AND r.state<>'removed'`, a.Workspace, device)
	if err != nil {
		return nil, err
	}
	_, err = pgx.ForEachRow(rows, []any{&key, &kind, &src.Label, &src.Revision, &src.Protected, &src.Expected, &src.Ports, &src.Environment, &src.ProjectID}, func() error {
		src.Kind = kind
		if kind != "site" {
			src.Kind = "docker"
			src.Expected = "unless-stopped"
		}
		result[key+"/"] = src
		return nil
	})
	return result, err
}

// SaveDrift commits a scan, decision or recovery receipt with its audit evidence.
func (s *Store) SaveDrift(ctx context.Context, a configs.Actor, h *configs.DriftHost, action string, item *configs.DriftItem) error {
	err := pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		// Recheck the original grant for scheduled work, including any local pause since the read.
		var allowed bool
		err := tx.QueryRow(ctx, `SELECT d.snapshot @> '{"apps":true}' AND NOT d.snapshot @> '{"paused":true}'
 FROM devices.hosts d JOIN access.workspace_members m ON m.workspace_id=$1 AND m.user_id=$2
 JOIN access.users u ON u.id=m.user_id WHERE d.workspace_id=$1 AND d.id=$3 AND d.revoked_at IS NULL
 AND m.role='owner' AND u.role='super_admin' AND u.is_active AND (u.expires_at IS NULL OR u.expires_at>now())
 FOR SHARE OF d,m,u`, a.Workspace, a.User, h.DeviceID).Scan(&allowed)
		if err != nil {
			return check(err)
		}
		if !allowed && action != "disable" && action != "scan" && action != "unconfirmed" && action != "verified" {
			return configs.Denied()
		}
		if item != nil && item.Reading.Owner != "" {
			if err = guardSource(ctx, tx, a, h.DeviceID, item); err != nil {
				return err
			}
		}
		var changed int64
		if h.Generation == 0 {
			tag, e := tx.Exec(ctx, `INSERT INTO configs.drift_hosts(workspace_id,device_id,enabled_by,checked_at,issue,items)
 VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, a.Workspace, h.DeviceID, h.EnabledBy, h.CheckedAt, h.Issue, h.Items)
			changed, err = tag.RowsAffected(), e
		} else {
			tag, e := tx.Exec(ctx, `UPDATE configs.drift_hosts SET enabled_by=$3,checked_at=$4,issue=$5,items=$6,generation=generation+1
 WHERE workspace_id=$1 AND device_id=$2 AND generation=$7`, a.Workspace, h.DeviceID, h.EnabledBy, h.CheckedAt, h.Issue, h.Items, h.Generation)
			changed, err = tag.RowsAffected(), e
		}
		if err != nil {
			return err
		}
		if changed != 1 {
			return configs.DriftConflict()
		}
		if len(h.Events) > 0 {
			rows := pgx.CopyFromSlice(len(h.Events), func(n int) ([]any, error) {
				e := h.Events[n]
				return []any{a.Workspace, h.DeviceID, id.NewOperation().String(), e.ItemID, e.Actor, e.Action, e.Version, e.Actual, e.Expected, e.At}, nil
			})
			_, err = tx.CopyFrom(ctx, pgx.Identifier{"configs", "drift_events"}, []string{"workspace_id", "device_id", "id", "item_id", "actor_id", "action", "version", "actual", "expected", "created_at"}, rows)
			if err != nil {
				return err
			}
		}
		if action == "scan" {
			return nil
		}
		result := access.AuditResultSuccess
		if action == "unconfirmed" {
			result = access.AuditResultFailed
		}
		target := h.DeviceID
		if action != "enable" && len(h.Events) > 0 {
			target = h.Events[len(h.Events)-1].ItemID
		}
		return s.Audit(ctx, tx, access.AuditEntry{WorkspaceID: a.Workspace, ActorID: a.User, Action: "drift." + action, TargetType: "drift", TargetID: target, Result: result})
	})
	if err == nil {
		h.Generation++
		h.Events = nil
	}
	return err
}

func guardSource(ctx context.Context, tx pgx.Tx, a configs.Actor, device string, i *configs.DriftItem) error {
	query := `SELECT 1 FROM ingress.resources WHERE workspace_id=$1 AND device_id=$2 AND id=$3 AND applied=$4
 AND applied=revision AND state='running' AND operation='' FOR SHARE`
	if strings.HasPrefix(i.Reading.Owner, "app_") {
		query = `SELECT 1 FROM appstore.instances WHERE workspace_id=$1 AND device_id=$2 AND id=$3 AND revision=$4
 AND NOT locked AND state='running' AND placement_confirmed_at IS NOT NULL FOR SHARE`
	}
	var n int
	err := tx.QueryRow(ctx, query, a.Workspace, device, i.Reading.Owner, i.Source.Revision).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return configs.DriftConflict()
	}
	return err
}
