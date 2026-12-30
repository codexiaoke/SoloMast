package httpapi

import (
	"context"
	"encoding/base64"

	"solomast/internal/delivery"
	"solomast/internal/httpapi/generated"
)

func grantDTO(g delivery.RepositoryGrant) generated.GitGrant {
	actions := make([]generated.GitGrantAction, len(g.ExtraActions))
	for i, action := range g.ExtraActions {
		actions[i] = generated.GitGrantAction(action)
	}
	return generated.GitGrant{
		Id: g.ID, UserId: g.UserID, Role: generated.GitGrantRole(g.Role), ExtraActions: actions,
		SourceKind: generated.GitGrantSource(g.SourceKind), SourceId: g.SourceID, ExpiresAt: g.ExpiresAt,
	}
}

// ListGitGrants lists independent grants for repository administrators.
func (h *apiHandler) ListGitGrants(ctx context.Context, req generated.ListGitGrantsRequestObject) (generated.ListGitGrantsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	list, err := h.git.ListGrants(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	items := make([]generated.GitGrant, len(list))
	for i, g := range list {
		items[i] = grantDTO(g)
	}
	return generated.ListGitGrants200JSONResponse{Items: items}, nil
}

// CreateGitGrant accepts an explicit project source or defaults to a direct grant.
func (h *apiHandler) CreateGitGrant(ctx context.Context, req generated.CreateGitGrantRequestObject) (generated.CreateGitGrantResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil || b.SourceKind != nil && !b.SourceKind.Valid() {
		return nil, invalidGitBody()
	}
	input := delivery.RepositoryGrant{
		UserID: b.UserId, Role: delivery.RepositoryRole(derefString((*string)(b.Role))),
		SourceKind: delivery.GrantSourceKind(derefString((*string)(b.SourceKind))), SourceID: derefString(b.SourceId), ExpiresAt: b.ExpiresAt,
	}
	if b.ExtraActions != nil {
		for _, action := range *b.ExtraActions {
			input.ExtraActions = append(input.ExtraActions, delivery.RepositoryAction(action))
		}
	}
	g, err := h.git.CreateGrant(ctx, a, req.RepositoryId, input)
	if err != nil {
		return nil, err
	}
	return generated.CreateGitGrant201JSONResponse(grantDTO(g)), nil
}

// RevokeGitGrant invalidates only the identified source.
func (h *apiHandler) RevokeGitGrant(ctx context.Context, req generated.RevokeGitGrantRequestObject) (generated.RevokeGitGrantResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if err := h.git.RevokeGrant(ctx, a, req.RepositoryId, req.GrantId); err != nil {
		return nil, err
	}
	return generated.RevokeGitGrant204Response{}, nil
}

func ruleDTO(r delivery.ProtectionRule) generated.GitProtectionRule {
	return generated.GitProtectionRule{
		Id: r.ID, Pattern: r.Pattern, DenyForcePush: r.DenyForcePush, DenyDelete: r.DenyDelete, RequirePullRequest: r.RequirePullRequest,
		RequiredApprovals: r.RequiredApprovals, DismissStaleApprovals: r.DismissStaleApprovals, DisallowSelfApproval: r.DisallowSelfApproval,
		RequireConversationResolution: r.RequireConversationResolution, RequireLinearHistory: r.RequireLinearHistory,
		RequiredChecks: r.RequiredChecks, BypassUserIds: r.BypassUserIDs,
	}
}

// ListGitProtectionRules exposes restrictions to readers before a push.
func (h *apiHandler) ListGitProtectionRules(ctx context.Context, req generated.ListGitProtectionRulesRequestObject) (generated.ListGitProtectionRulesResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	list, err := h.git.ListProtectionRules(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	items := make([]generated.GitProtectionRule, len(list))
	for i, r := range list {
		items[i] = ruleDTO(r)
	}
	return generated.ListGitProtectionRules200JSONResponse{Items: items}, nil
}

// CreateGitProtectionRule distinguishes optional flags from explicit false.
func (h *apiHandler) CreateGitProtectionRule(ctx context.Context, req generated.CreateGitProtectionRuleRequestObject) (generated.CreateGitProtectionRuleResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	r, err := h.git.CreateProtectionRule(ctx, a, req.RepositoryId, delivery.ProtectionRulePatch{
		Pattern: &b.Pattern, DenyForcePush: b.DenyForcePush, DenyDelete: b.DenyDelete, RequirePullRequest: b.RequirePullRequest,
		RequiredApprovals: b.RequiredApprovals, DismissStaleApprovals: b.DismissStaleApprovals, DisallowSelfApproval: b.DisallowSelfApproval,
		RequireConversationResolution: b.RequireConversationResolution, RequireLinearHistory: b.RequireLinearHistory,
		RequiredChecks: b.RequiredChecks, BypassUserIDs: b.BypassUserIds,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateGitProtectionRule201JSONResponse(ruleDTO(r)), nil
}

// UpdateGitProtectionRule preserves fields omitted from a patch.
func (h *apiHandler) UpdateGitProtectionRule(ctx context.Context, req generated.UpdateGitProtectionRuleRequestObject) (generated.UpdateGitProtectionRuleResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	r, err := h.git.UpdateProtectionRule(ctx, a, req.RepositoryId, req.RuleId, delivery.ProtectionRulePatch{
		Pattern: b.Pattern, DenyForcePush: b.DenyForcePush, DenyDelete: b.DenyDelete, RequirePullRequest: b.RequirePullRequest,
		RequiredApprovals: b.RequiredApprovals, DismissStaleApprovals: b.DismissStaleApprovals, DisallowSelfApproval: b.DisallowSelfApproval,
		RequireConversationResolution: b.RequireConversationResolution, RequireLinearHistory: b.RequireLinearHistory,
		RequiredChecks: b.RequiredChecks, BypassUserIDs: b.BypassUserIds,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateGitProtectionRule200JSONResponse(ruleDTO(r)), nil
}

// DeleteGitProtectionRule removes a rule by its stable identifier.
func (h *apiHandler) DeleteGitProtectionRule(ctx context.Context, req generated.DeleteGitProtectionRuleRequestObject) (generated.DeleteGitProtectionRuleResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if err := h.git.DeleteProtectionRule(ctx, a, req.RepositoryId, req.RuleId); err != nil {
		return nil, err
	}
	return generated.DeleteGitProtectionRule204Response{}, nil
}

// CreateGitBranch keeps slash-containing names in the request body.
func (h *apiHandler) CreateGitBranch(ctx context.Context, req generated.CreateGitBranchRequestObject) (generated.CreateGitBranchResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	if err := h.git.CreateBranch(ctx, a, req.RepositoryId, req.Body.Name, derefString(req.Body.StartRef)); err != nil {
		return nil, err
	}
	return generated.CreateGitBranch204Response{}, nil
}

// DeleteGitBranch deletes only the expected tip.
func (h *apiHandler) DeleteGitBranch(ctx context.Context, req generated.DeleteGitBranchRequestObject) (generated.DeleteGitBranchResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	if err := h.git.DeleteBranch(ctx, a, req.RepositoryId, req.Body.Name, req.Body.ExpectedOid); err != nil {
		return nil, err
	}
	return generated.DeleteGitBranch204Response{}, nil
}

// CreateGitTag leaves the tagger identity to the authenticated service.
func (h *apiHandler) CreateGitTag(ctx context.Context, req generated.CreateGitTagRequestObject) (generated.CreateGitTagResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	if err := h.git.CreateTag(ctx, a, req.RepositoryId, delivery.TagMutation{
		Name: b.Name, TargetRef: derefString(b.TargetRef), Annotated: derefBool(b.Annotated), Message: derefString(b.Message),
	}); err != nil {
		return nil, err
	}
	return generated.CreateGitTag204Response{}, nil
}

// DeleteGitTag requires the exact tag object.
func (h *apiHandler) DeleteGitTag(ctx context.Context, req generated.DeleteGitTagRequestObject) (generated.DeleteGitTagResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	if err := h.git.DeleteTag(ctx, a, req.RepositoryId, req.Body.Name, req.Body.ExpectedOid); err != nil {
		return nil, err
	}
	return generated.DeleteGitTag204Response{}, nil
}

func webOperation(in generated.GitFileOperation) (delivery.FileOperation, error) {
	op := delivery.FileOperation{Kind: delivery.FileOperationKind(in.Kind), Path: in.Path, ExpectedBlobOID: derefString(in.ExpectedBlobOid), Mode: derefString((*string)(in.Mode))}
	if !in.Kind.Valid() || in.Mode != nil && !in.Mode.Valid() || in.Encoding != nil && !in.Encoding.Valid() {
		return op, invalidGitBody()
	}
	if in.Kind == generated.GitFileDelete {
		if in.Content != nil || in.Encoding != nil || in.Mode != nil {
			return op, invalidGitBody()
		}
		return op, nil
	}
	if in.Content == nil {
		return op, invalidGitBody()
	}
	if in.Encoding != nil && *in.Encoding == generated.GitBase64 {
		data, err := base64.StdEncoding.Strict().DecodeString(*in.Content)
		if err != nil {
			return op, invalidGitBody()
		}
		op.Content = data
	} else {
		op.Content = []byte(*in.Content)
	}
	return op, nil
}

// ApplyGitWebCommit decodes the entire file batch before publishing any changes.
func (h *apiHandler) ApplyGitWebCommit(ctx context.Context, req generated.ApplyGitWebCommitRequestObject) (generated.ApplyGitWebCommitResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	in := delivery.WebCommitRequest{
		Branch: b.Branch, ExpectedHeadOID: derefString(b.ExpectedHeadOid), Message: b.Message,
		CreateBranch: derefBool(b.CreateBranch), BaseRef: derefString(b.BaseRef), Operations: make([]delivery.FileOperation, len(b.Operations)),
	}
	for i, op := range b.Operations {
		in.Operations[i], err = webOperation(op)
		if err != nil {
			return nil, err
		}
	}
	out, err := h.git.ApplyWebCommit(ctx, a, req.RepositoryId, in)
	if err != nil {
		return nil, err
	}
	return generated.ApplyGitWebCommit201JSONResponse{Branch: out.Branch, BaseOid: out.BaseOID, CommitOid: out.CommitOID, TreeOid: out.TreeOID}, nil
}

// CherryPickGitCommit returns conflicting paths through the standard error details.
func (h *apiHandler) CherryPickGitCommit(ctx context.Context, req generated.CherryPickGitCommitRequestObject) (generated.CherryPickGitCommitResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil || b.MainlineParent != nil && *b.MainlineParent < 1 {
		return nil, invalidGitBody()
	}
	out, err := h.git.CherryPick(ctx, a, req.RepositoryId, delivery.CherryPickRequest{
		TargetBranch: b.TargetBranch, ExpectedHeadOID: b.ExpectedHeadOid, CommitRef: b.CommitRef,
		MainlineParent: derefInt(b.MainlineParent), MessageOverride: derefString(b.MessageOverride),
	})
	if err != nil {
		return nil, err
	}
	return generated.CherryPickGitCommit201JSONResponse{Branch: out.Branch, SourceCommitOid: out.SourceCommitOID, NewCommitOid: out.NewCommitOID, TreeOid: out.TreeOID}, nil
}
