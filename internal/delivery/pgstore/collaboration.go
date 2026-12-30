package pgstore

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// Grants narrows authorization lookups to unexpired sources for the requesting principal.
func (s *Store) Grants(ctx context.Context, r delivery.Repository, user string) ([]delivery.RepositoryGrant, error) {
	rows, err := s.q.RepositoryGrants(ctx, dbgen.RepositoryGrantsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, Member: user})
	if err != nil {
		return nil, err
	}
	out := make([]delivery.RepositoryGrant, len(rows))
	for i, row := range rows {
		g := delivery.RepositoryGrant{
			ID: row.ID, WorkspaceID: row.WorkspaceID, RepositoryID: row.RepositoryID, UserID: row.UserID,
			SourceKind: delivery.GrantSourceKind(row.SourceKind), SourceID: row.SourceID,
			Role: delivery.RepositoryRole(row.Role), ExpiresAt: row.ExpiresAt, RevokedAt: row.RevokedAt,
		}
		if err := json.Unmarshal(row.ExtraActions, &g.ExtraActions); err != nil {
			return nil, err
		}
		out[i] = g
	}
	return out, nil
}

func (s *Store) changePolicy(ctx context.Context, r delivery.Repository, actor, action string, details map[string]any, apply func(*dbgen.Queries) (int64, error)) error {
	return s.mutate(ctx, r, actor, id.NewOperation().String(), action, details, func(q *dbgen.Queries) (int64, error) {
		if err := lockAuthorized(ctx, q, r, actor, false, delivery.ActionAdmin); err != nil {
			return 0, err
		}
		// The version and the mutation must become visible together to merge admission.
		if err := q.AdvancePolicyVersion(ctx, dbgen.AdvancePolicyVersionParams{WorkspaceID: r.WorkspaceID, ID: r.ID}); err != nil {
			return 0, err
		}
		return apply(q)
	})
}

// CreateGrant checks the recipient's active membership in the insert itself.
func (s *Store) CreateGrant(ctx context.Context, r delivery.Repository, actor string, g delivery.RepositoryGrant) error {
	actions, err := json.Marshal(g.ExtraActions)
	if err != nil {
		return err
	}
	details := map[string]any{"grantId": g.ID, "userId": g.UserID, "sourceKind": g.SourceKind, "sourceId": g.SourceID, "role": g.Role, "extraActions": g.ExtraActions, "expiresAt": g.ExpiresAt}
	return s.changePolicy(ctx, r, actor, "git.grant.create", details, func(q *dbgen.Queries) (int64, error) {
		if err := delivery.CheckGrantDelegation(ctx, &Store{q: q}, r, actor, g); err != nil {
			return 0, err
		}
		n, err := q.CreateGrant(ctx, dbgen.CreateGrantParams{
			ID: g.ID, WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, UserID: g.UserID,
			SourceKind: string(g.SourceKind), SourceID: g.SourceID, Role: string(g.Role), ExtraActions: actions,
			ExpiresAt: g.ExpiresAt, CreatedBy: actor,
		})
		if err == nil && n == 0 {
			return 0, apperr.InvalidArgument("INVALID_GRANT_MEMBER", "Choose an active workspace member.")
		}
		return n, err
	})
}

// RevokeGrant keeps historical grants available to the audit trail.
func (s *Store) RevokeGrant(ctx context.Context, r delivery.Repository, actor, grantID string) error {
	return s.changePolicy(ctx, r, actor, "git.grant.revoke", map[string]any{"grantId": grantID}, func(q *dbgen.Queries) (int64, error) {
		n, err := q.RevokeGrant(ctx, dbgen.RevokeGrantParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: grantID})
		if err == nil && n == 0 {
			return 0, apperr.NotFound("GIT_GRANT_NOT_FOUND", "Grant not found.")
		}
		return n, err
	})
}

func protectionRule(row dbgen.DeliveryProtectionRule) (delivery.ProtectionRule, error) {
	rule := delivery.ProtectionRule{
		ID: row.ID, Pattern: row.Pattern, DenyForcePush: row.DenyForcePush, DenyDelete: row.DenyDelete, RequirePullRequest: row.RequirePullRequest,
		RequiredApprovals: int(row.RequiredApprovals), DismissStaleApprovals: row.DismissStaleApprovals, DisallowSelfApproval: row.DisallowSelfApproval,
		RequireConversationResolution: row.RequireConversationResolution, RequireLinearHistory: row.RequireLinearHistory,
	}
	if err := json.Unmarshal(row.RequiredChecks, &rule.RequiredChecks); err != nil {
		return delivery.ProtectionRule{}, err
	}
	if err := json.Unmarshal(row.BypassUserIds, &rule.BypassUserIDs); err != nil {
		return delivery.ProtectionRule{}, err
	}
	return rule, nil
}

// ProtectionRules never caches a policy across push checks.
func (s *Store) ProtectionRules(ctx context.Context, r delivery.Repository) ([]delivery.ProtectionRule, error) {
	rows, err := s.q.ProtectionRules(ctx, dbgen.ProtectionRulesParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
	if err != nil {
		return nil, err
	}
	out := make([]delivery.ProtectionRule, len(rows))
	for i, row := range rows {
		out[i], err = protectionRule(row)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) saveRule(ctx context.Context, r delivery.Repository, actor, action string, apply func(*dbgen.Queries) (dbgen.DeliveryProtectionRule, error)) (delivery.ProtectionRule, error) {
	var rule delivery.ProtectionRule
	details := map[string]any{}
	err := s.changePolicy(ctx, r, actor, action, details, func(q *dbgen.Queries) (int64, error) {
		row, err := apply(q)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, missingRule()
		}
		if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23505" {
			return 0, apperr.Conflict("PROTECTION_RULE_EXISTS", "A rule for that pattern already exists.")
		}
		if err != nil {
			return 0, err
		}
		rule, err = protectionRule(row)
		details["ruleId"], details["pattern"] = row.ID, row.Pattern
		return 1, err
	})
	return rule, err
}

func ruleLists(checks, bypass *[]string) ([]byte, []byte, error) {
	var c, b []byte
	var err error
	if checks != nil {
		c, err = json.Marshal(*checks)
		if err != nil {
			return nil, nil, err
		}
	}
	if bypass != nil {
		b, err = json.Marshal(*bypass)
	}
	return c, b, err
}

func approvalCount(n int) (int32, error) {
	if n < 0 || n > 20 {
		return 0, apperr.InvalidArgument("INVALID_PROTECTION_RULE", "Expected 0 to 20 approvals.")
	}
	return int32(n), nil
}

// CreateProtectionRule relies on the workspace-scoped uniqueness constraint for concurrent creation.
func (s *Store) CreateProtectionRule(ctx context.Context, r delivery.Repository, actor string, v delivery.ProtectionRule) (delivery.ProtectionRule, error) {
	approvals, err := approvalCount(v.RequiredApprovals)
	if err != nil {
		return delivery.ProtectionRule{}, err
	}
	checks, bypass, err := ruleLists(&v.RequiredChecks, &v.BypassUserIDs)
	if err != nil {
		return delivery.ProtectionRule{}, err
	}
	return s.saveRule(ctx, r, actor, "git.protection_rule.create", func(q *dbgen.Queries) (dbgen.DeliveryProtectionRule, error) {
		return q.CreateProtectionRule(ctx, dbgen.CreateProtectionRuleParams{
			WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: v.ID, Pattern: v.Pattern, DenyForcePush: v.DenyForcePush, DenyDelete: v.DenyDelete,
			RequirePullRequest: v.RequirePullRequest, RequiredApprovals: approvals, DismissStaleApprovals: v.DismissStaleApprovals,
			DisallowSelfApproval: v.DisallowSelfApproval, RequireConversationResolution: v.RequireConversationResolution,
			RequireLinearHistory: v.RequireLinearHistory, RequiredChecks: checks, BypassUserIds: bypass,
		})
	})
}

// UpdateProtectionRule leaves omitted fields untouched even during concurrent edits.
func (s *Store) UpdateProtectionRule(ctx context.Context, r delivery.Repository, actor, ruleID string, p delivery.ProtectionRulePatch) (delivery.ProtectionRule, error) {
	checks, bypass, err := ruleLists(p.RequiredChecks, p.BypassUserIDs)
	if err != nil {
		return delivery.ProtectionRule{}, err
	}
	var approvals pgtype.Int4
	if p.RequiredApprovals != nil {
		n, err := approvalCount(*p.RequiredApprovals)
		if err != nil {
			return delivery.ProtectionRule{}, err
		}
		approvals = pgtype.Int4{Int32: n, Valid: true}
	}
	return s.saveRule(ctx, r, actor, "git.protection_rule.update", func(q *dbgen.Queries) (dbgen.DeliveryProtectionRule, error) {
		return q.UpdateProtectionRule(ctx, dbgen.UpdateProtectionRuleParams{
			WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: ruleID, Pattern: p.Pattern, DenyForcePush: p.DenyForcePush, DenyDelete: p.DenyDelete,
			RequirePullRequest: p.RequirePullRequest, RequiredApprovals: approvals, DismissStaleApprovals: p.DismissStaleApprovals,
			DisallowSelfApproval: p.DisallowSelfApproval, RequireConversationResolution: p.RequireConversationResolution,
			RequireLinearHistory: p.RequireLinearHistory, RequiredChecks: checks, BypassUserIds: bypass,
		})
	})
}

func missingRule() error {
	return apperr.NotFound("PROTECTION_RULE_NOT_FOUND", "Protection rule not found.")
}

// DeleteProtectionRule cannot remove rules from a different repository.
func (s *Store) DeleteProtectionRule(ctx context.Context, r delivery.Repository, actor, ruleID string) error {
	return s.changePolicy(ctx, r, actor, "git.protection_rule.delete", map[string]any{"ruleId": ruleID}, func(q *dbgen.Queries) (int64, error) {
		n, err := q.DeleteProtectionRule(ctx, dbgen.DeleteProtectionRuleParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: ruleID})
		if err == nil && n == 0 {
			return 0, missingRule()
		}
		return n, err
	})
}

// AuditWrite links the request and result without holding a transaction across Git I/O.
func (s *Store) AuditWrite(ctx context.Context, r delivery.Repository, actor, operation, action, result string, details map[string]any) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if result == "success" {
			switch action {
			case "git.branch.create", "git.branch.delete", "git.tag.create", "git.tag.delete", "git.web_commit", "git.cherry_pick", "git.pr.revert":
				if err := s.enqueueWebhookOutboxTx(ctx, tx, r, delivery.WebhookEvent{ID: operation, Type: "push", RepositoryID: r.ID, Action: action, Data: details}); err != nil {
					return err
				}
			}
		}
		return s.audit(ctx, tx, access.AuditEntry{
			ID: id.NewAudit(), WorkspaceID: id.WorkspaceID(r.WorkspaceID), ActorID: id.UserID(actor),
			OperationID: id.OperationID(operation), Action: action, TargetType: "repository", TargetID: r.ID,
			Result: access.AuditResult(result), Details: details,
		})
	})
}
