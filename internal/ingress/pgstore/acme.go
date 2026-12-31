package pgstore

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"solomast/internal/appstore"
	"solomast/internal/ingress"
)

// Account returns the winning encrypted account key even after concurrent first use.
func (s *Store) Account(ctx context.Context, a appstore.Actor, email, wrapped string) (string, error) {
	_, err := s.Pool.Exec(ctx, `INSERT INTO ingress.acme_accounts(workspace_id,email,encrypted_key)
        VALUES($1,$2,$3) ON CONFLICT (workspace_id,email) DO NOTHING`, a.Workspace, email, wrapped)
	if err != nil {
		return "", err
	}
	err = s.Pool.QueryRow(ctx, `SELECT encrypted_key FROM ingress.acme_accounts WHERE workspace_id=$1 AND email=$2`, a.Workspace, email).Scan(&wrapped)
	return wrapped, err
}

// Certificate reads only the site's sealed certificate material.
func (s *Store) Certificate(ctx context.Context, a appstore.Actor, key string) (ingress.Certificate, error) {
	var v ingress.Certificate
	err := s.Pool.QueryRow(ctx, `SELECT chain,encrypted_key,renew_after FROM ingress.site_tls WHERE workspace_id=$1 AND site_id=$2`, a.Workspace, key).Scan(&v.Chain, &v.EncryptedKey, &v.RenewAfter)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return v, err
}

// SaveCertificate preserves a completed issuance for safe deployment retries.
func (s *Store) SaveCertificate(ctx context.Context, a appstore.Actor, key string, c ingress.Certificate) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO ingress.site_tls(workspace_id,site_id,chain,encrypted_key,renew_after) VALUES($1,$2,$3,$4,$5)
      ON CONFLICT (workspace_id,site_id) DO UPDATE SET chain=excluded.chain,encrypted_key=excluded.encrypted_key,renew_after=excluded.renew_after`, a.Workspace, key, c.Chain, c.EncryptedKey, c.RenewAfter)
	return err
}
