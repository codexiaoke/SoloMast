-- +goose Up
CREATE TABLE access.vault_passwords (
  workspace_id TEXT NOT NULL, user_id TEXT NOT NULL, password_hash TEXT NOT NULL,
  PRIMARY KEY (workspace_id,user_id),
  FOREIGN KEY (workspace_id,user_id) REFERENCES access.workspace_members(workspace_id,user_id) ON DELETE CASCADE
);
CREATE TABLE access.vault_unlocks (
  workspace_id TEXT NOT NULL, user_id TEXT NOT NULL, session_id TEXT NOT NULL REFERENCES access.user_sessions(id) ON DELETE CASCADE,
  expires_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (workspace_id,user_id,session_id),
  FOREIGN KEY (workspace_id,user_id) REFERENCES access.vault_passwords(workspace_id,user_id) ON DELETE CASCADE
);
-- Keep interactive passwords unreachable from legacy model and Git secret resolvers.
CREATE TABLE access.vault_items (
  workspace_id TEXT NOT NULL, id TEXT PRIMARY KEY, owner_id TEXT NOT NULL,
  project_id TEXT, revision INTEGER NOT NULL DEFAULT 1, ciphertext TEXT NOT NULL,
  metadata JSONB NOT NULL, updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (workspace_id,id),
  FOREIGN KEY (workspace_id,owner_id) REFERENCES access.workspace_members(workspace_id,user_id),
  FOREIGN KEY (workspace_id,project_id) REFERENCES projects.projects(workspace_id,id)
);
CREATE INDEX vault_item_owners ON access.vault_items(workspace_id,owner_id);
CREATE INDEX vault_event_history ON access.audit_logs(workspace_id,target_id,created_at DESC)
  WHERE target_type IN ('vault','connection');
CREATE SCHEMA connections;
CREATE TABLE connections.links (
  workspace_id TEXT NOT NULL, id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, name TEXT NOT NULL,
  secret_id TEXT NOT NULL, revision INTEGER NOT NULL DEFAULT 1, settings JSONB NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (workspace_id,owner_id,name),
  FOREIGN KEY (workspace_id,owner_id) REFERENCES access.workspace_members(workspace_id,user_id),
  FOREIGN KEY (workspace_id,secret_id) REFERENCES access.vault_items(workspace_id,id)
);
CREATE INDEX links_secret ON connections.links(workspace_id,secret_id);
-- +goose Down
DROP TABLE connections.links;
DROP SCHEMA connections;
DROP INDEX access.vault_event_history;
DROP TABLE access.vault_items;
DROP TABLE access.vault_unlocks;
DROP TABLE access.vault_passwords;
