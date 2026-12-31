-- Rotate UTC day slots without granting the runtime user partition DDL privileges.
-- +goose Up
CREATE TABLE devices.metrics (
    workspace_id TEXT NOT NULL,
    device_id TEXT NOT NULL,
    sampled_at TIMESTAMPTZ NOT NULL,
    day_slot SMALLINT NOT NULL CHECK (day_slot = mod(floor(extract(epoch FROM sampled_at)/86400),8)),
    cpu REAL,
    memory REAL,
    disk REAL,
    swap REAL,
    rx DOUBLE PRECISION,
    tx DOUBLE PRECISION,
    read_rate DOUBLE PRECISION,
    write_rate DOUBLE PRECISION,
    load1 DOUBLE PRECISION,
    load5 DOUBLE PRECISION,
    load15 DOUBLE PRECISION,
    PRIMARY KEY (workspace_id,device_id,sampled_at,day_slot),
    FOREIGN KEY (workspace_id,device_id) REFERENCES devices.hosts(workspace_id,id) ON DELETE CASCADE
) PARTITION BY LIST(day_slot);
-- +goose StatementBegin
DO $$
BEGIN
    FOR slot IN 0..7 LOOP
        EXECUTE format('CREATE TABLE devices.metrics_%s PARTITION OF devices.metrics FOR VALUES IN (%s)',slot,slot);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE devices.metrics;
