-- The inventory is a projection, so failed operations cannot publish a new binding
-- and removing a resource takes effect without a second event delivery.
WITH RECURSIVE
visible_projects AS (
    SELECT p.id, p.name, p.stage, p.updated_at
    FROM projects.projects p
    WHERE p.workspace_id = $1
      -- This surface is owner-only. Explicit project read denials still take precedence.
      AND NOT EXISTS (
        SELECT 1 FROM access.project_permission_overrides o
        WHERE o.workspace_id = $1 AND o.project_id = p.id AND o.user_id = $2
          AND o.permission = 'project.read' AND o.effect = 'deny'
          AND (o.expires_at IS NULL OR o.expires_at > now())
      )
),
services AS (
    SELECT s.id, s.service, s.environment, s.health, s.updated_at, s.project_id, s.revision
    FROM projects.environment_services s JOIN visible_projects p ON p.id = s.project_id
    WHERE s.workspace_id = $1
),
apps AS (
    SELECT id, name, state, device_id, revision, updated_at, placement_confirmed_at
    FROM appstore.instances WHERE workspace_id = $1 AND state <> 'removed'
),
hosting AS (
    SELECT r.id, r.kind, coalesce(v.spec->>'name', r.name) AS label,
        CASE WHEN r.operation <> '' THEN 'busy' ELSE r.state END AS state,
        r.applied, r.updated_at, r.kind IN ('site','gateway','runtime') AND r.applied <> r.revision AS pending,
        -- Only pinned references may leave the ingress domain. Never expose URLs, files or secrets.
        v.spec->>'environment' AS environment, v.spec->>'projectId' AS project_id,
        v.spec->>'deviceId' AS device_id, v.spec->>'type' AS site_type,
        v.spec->>'appId' AS app_id, v.spec->>'runtimeId' AS runtime_id,
        v.spec->>'parentId' AS parent_id, v.spec->>'templateId' AS template_id,
        CASE WHEN r.kind = 'site' AND jsonb_typeof(v.spec->'hosts') = 'array' THEN v.spec->'hosts' END AS hosts,
        CASE WHEN v.spec->>'tls' = 'certificate' THEN v.spec->>'certificateId' END AS certificate_id
    FROM ingress.resources r
    LEFT JOIN ingress.versions v ON v.workspace_id = $1 AND v.id = r.id AND v.revision = r.applied
    WHERE r.workspace_id = $1 AND r.state <> 'removed'
      AND r.kind IN ('gateway','runtime','site','certificate','domain','template')
),
-- Project only confirmed external resources. Existing app and website identities stay authoritative.
enrolled AS (
    SELECT item->>'ID' AS id, item->'Reading'->>'Name' AS label,
        item->'Reading'->>'Kind' AS kind, h.device_id, (item->>'Version')::int AS version,
        (item->>'CheckedAt')::timestamptz AS checked_at,
        CASE WHEN (item->>'Pending')::boolean OR h.issue='unavailable'
                  OR NOT d.snapshot @> '{"apps":true}' OR d.snapshot @> '{"paused":true}' THEN 'unknown'
             WHEN item->>'Expected'=item->'Reading'->>'Actual' THEN 'configMatched'
             ELSE 'configChanged' END AS state
    FROM configs.drift_hosts h
    JOIN devices.hosts d ON d.workspace_id=$1 AND d.id=h.device_id AND d.revoked_at IS NULL
    CROSS JOIN LATERAL jsonb_array_elements(h.items) item
    WHERE h.workspace_id=$1 AND item->>'Expected'<>'' AND item->'Reading'->>'Owner'=''
),
inventory (id, kind, label, state, environment, updated_at, pending, manual) AS (
    SELECT id, 'project', name, stage, '', updated_at, false, false FROM visible_projects
    UNION ALL SELECT id, 'service', service, health, environment, updated_at, false, false FROM services
    UNION ALL SELECT id, 'device', coalesce(nullif(snapshot->>'host',''),id), 'offline', '', last_seen, false, false
      FROM devices.hosts WHERE workspace_id = $1 AND revoked_at IS NULL
    UNION ALL SELECT id, 'app', name, state, '', updated_at, false, false FROM apps
    UNION ALL SELECT id, kind, label, state, coalesce(environment,''), updated_at, pending, false FROM hosting
    UNION ALL SELECT id, kind, label, state, '', checked_at, false, false FROM enrolled
    UNION ALL SELECT id, kind, label, 'unknown', '', created_at, false, true
      FROM topology.resources WHERE workspace_id = $1
)
