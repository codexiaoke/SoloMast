-- +goose Up
ALTER TABLE mesh.members ADD COLUMN allow_tun BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE mesh.members DROP COLUMN allow_tun;
