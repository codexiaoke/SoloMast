, nodes AS (
    SELECT * FROM inventory ORDER BY id = $3 DESC, kind, id LIMIT 1500
),
bindings (consumer, provider, relation, source, version, verified_at, manual_id) AS (
    SELECT project_id, id, 'usesService', 'projects', revision, updated_at, '' FROM services
    UNION ALL SELECT id, device_id, 'configuredOn', 'drift', version, checked_at, '' FROM enrolled
    UNION ALL SELECT id, device_id, 'runsOn', 'appstore', revision, placement_confirmed_at, '' FROM apps
        WHERE placement_confirmed_at IS NOT NULL
    UNION ALL SELECT project_id, id, 'usesResource', 'ingress', applied, now(), ''
        FROM hosting WHERE applied > 0 AND project_id <> ''
    UNION ALL SELECT h.id, b.provider, b.relation, 'ingress', h.applied, now(), ''
        FROM hosting h
        LEFT JOIN hosting g ON h.kind = 'site' AND g.kind = 'gateway' AND g.device_id = h.device_id AND g.applied > 0
        CROSS JOIN LATERAL (VALUES
            (h.device_id, 'runsOn'),
            (CASE WHEN h.kind = 'site' THEN coalesce(g.id,'') END, 'viaGateway'),
            (CASE WHEN h.site_type = 'app' THEN h.app_id END, 'usesApp'),
            (CASE WHEN h.site_type = 'runtime' THEN h.runtime_id END, 'usesRuntime'),
            (CASE WHEN h.site_type = 'child' THEN h.parent_id END, 'usesParent'),
            (h.certificate_id, 'usesCertificate'),
            (h.template_id, 'usesTemplate')
        ) b(provider, relation)
        WHERE h.applied > 0 AND b.provider IS NOT NULL
    -- Match the hosting domain inventory at label boundaries, once per site and domain.
    UNION ALL SELECT s.id, d.id, 'usesDomain', 'ingress', s.applied, now(), ''
        FROM hosting s JOIN hosting d ON d.kind = 'domain' AND EXISTS (
            SELECT FROM jsonb_array_elements_text(s.hosts) h(name)
            WHERE lower(h.name) = d.label OR right(lower(h.name), length(d.label) + 1) = '.' || d.label
        )
        WHERE s.kind = 'site' AND s.applied > 0
    UNION ALL SELECT consumer_id, provider_id, relation, 'manual', 1, created_at, id
        FROM topology.links WHERE workspace_id = $1
),
edges AS (
    SELECT b.* FROM bindings b JOIN nodes c ON c.id = b.consumer JOIN nodes p ON p.id = b.provider
    ORDER BY b.consumer, b.provider, b.source LIMIT 5000
),
-- A fixed direction and resource ID are the entire recursion key. UNION terminates
-- cycles and merges diamonds without discarding the underlying alternative edges.
arcs AS (
    SELECT d.* FROM edges e CROSS JOIN LATERAL (VALUES
        (true, e.consumer, e.provider), (false, e.provider, e.consumer)
    ) d(forward, src, dst)
    WHERE e.relation NOT IN ('optional', 'related', 'usesTemplate')
),
reach (forward, id) AS (
    SELECT forward, dst FROM arcs WHERE src = $3
    UNION
    SELECT a.forward, a.dst FROM reach r JOIN arcs a ON r.forward = a.forward AND r.id = a.src
)
SELECT
    coalesce((SELECT jsonb_agg(n ORDER BY n.kind, n.label, n.id) FROM nodes n), '[]'),
    coalesce((SELECT jsonb_agg(e ORDER BY e.consumer, e.provider, e.source) FROM edges e), '[]'),
    ARRAY(SELECT id FROM reach WHERE forward AND id <> $3 ORDER BY id),
    ARRAY(SELECT id FROM reach WHERE NOT forward AND id <> $3 ORDER BY id),
    EXISTS(SELECT FROM apps WHERE state NOT IN ('running','stopped','degraded','backup_failed'))
      OR (SELECT count(*) FROM inventory) > 1500 OR (SELECT count(*) FROM bindings) > (SELECT count(*) FROM edges)
