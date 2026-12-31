package httpapi

import (
	"context"

	"solomast/internal/access"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) vaultActor(ctx context.Context, workspace string, body bool) (access.VaultActor, error) {
	var a access.VaultActor
	if h.vault == nil {
		return a, apperr.Unavailable("VAULT_NOT_CONFIGURED", "Configure a persistent master key.", nil)
	}
	if ctx.Value(secureDeviceRequest{}) != true {
		return a, apperr.Forbidden("VAULT_HTTPS", "Use HTTPS or loopback.")
	}
	ws, err := id.ParseWorkspace(workspace)
	if err != nil || !body {
		return a, apperr.InvalidArgument("VAULT_INVALID", "Invalid request.")
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return a, apperr.Unauthenticated("UNAUTHENTICATED", "Sign in first.")
	}
	return access.VaultActor{Actor: actor, Workspace: ws, IP: requestMetaFromContext(ctx).IPAddr}, nil
}

func sessionDTO(s access.VaultSession) api.VaultSession {
	dto := api.VaultSession{Configured: s.Configured, Unlocked: s.Unlocked}
	if s.Unlocked {
		dto.Expires = &s.Expires
	}
	return dto
}
func historyDTO(events []access.VaultEvent) []api.VaultEvent {
	result := make([]api.VaultEvent, 0, len(events))
	for _, e := range events {
		result = append(result, api.VaultEvent(e))
	}
	return result
}

// GetVault returns only display metadata for the unlocked session.
func (h *apiHandler) GetVault(ctx context.Context, req api.GetVaultRequestObject) (api.GetVaultResponseObject, error) {
	a, err := h.vaultActor(ctx, req.WorkspaceId, true)
	if err != nil {
		return nil, err
	}
	data, err := h.vault.Inventory(ctx, a)
	if err != nil {
		return nil, err
	}
	out := api.GetVault200JSONResponse{Session: sessionDTO(data.Session), Entries: []api.VaultItem{}, Members: []api.VaultMember{}, Targets: []api.VaultTarget{}}
	for _, t := range data.Targets {
		out.Targets = append(out.Targets, api.VaultTarget{Id: t.ID, Name: t.Name, Environments: t.Environments})
	}
	for _, m := range data.Members {
		out.Members = append(out.Members, api.VaultMember{Id: m.ID, Name: m.Name})
	}
	for _, i := range data.Entries {
		dto := api.VaultItem{Id: i.ID, Name: i.Name, Kind: i.Kind, Scope: i.Scope, OwnerId: i.OwnerID, Revision: i.Revision, ProjectId: i.ProjectID,
			Environment: i.Environment, Expires: i.Expires, Folder: i.Folder, Favorite: i.Favorite, Disabled: i.Disabled, Trashed: i.Trashed,
			Provider: i.Provider, Revealable: i.Revealable, CanView: i.CanView, CanManage: i.CanManage, CanUse: i.CanUse, Updated: i.Updated,
			Grants: []api.VaultGrant{}, Usage: i.Usage, History: historyDTO(i.History)}
		for _, g := range i.Grants {
			dto.Grants = append(dto.Grants, api.VaultGrant{UserId: g.UserID, View: g.View, Use: g.Use, Manage: g.Manage})
		}
		out.Entries = append(out.Entries, dto)
	}
	return out, nil
}

// UpdateVaultSession verifies an independent password without changing login authority.
func (h *apiHandler) UpdateVaultSession(ctx context.Context, req api.UpdateVaultSessionRequestObject) (api.UpdateVaultSessionResponseObject, error) {
	b := req.Body
	a, err := h.vaultActor(ctx, req.WorkspaceId, b != nil)
	if err != nil {
		return nil, err
	}
	state, err := h.vault.Session(ctx, a, string(b.Action), derefString(b.Password), derefString(b.CurrentPassword), derefString(b.LoginPassword))
	if err != nil {
		return nil, err
	}
	return api.UpdateVaultSession200JSONResponse(sessionDTO(state)), nil
}

// ChangeVaultEntry does not echo submitted fields.
func (h *apiHandler) ChangeVaultEntry(ctx context.Context, req api.ChangeVaultEntryRequestObject) (api.ChangeVaultEntryResponseObject, error) {
	b := req.Body
	a, err := h.vaultActor(ctx, req.WorkspaceId, b != nil)
	if err != nil {
		return nil, err
	}
	change := access.EntryChange{Action: string(b.Action), ID: derefString(b.Id), Revision: derefInt(b.Revision), ProjectID: derefString(b.ProjectId),
		ItemMetadata: access.ItemMetadata{Name: derefString(b.Name), Kind: derefString(b.Kind), Scope: derefString(b.Scope), Environment: derefString(b.Environment),
			Folder: derefString(b.Folder), Provider: derefString(b.Provider), Expires: derefString(b.Expires), Revealable: derefBool(b.Revealable)}}
	if b.Fields != nil {
		change.Fields = *b.Fields
	}
	if b.Grants != nil {
		for _, g := range *b.Grants {
			change.Grants = append(change.Grants, access.Grant{UserID: g.UserId, View: g.View, Use: g.Use, Manage: g.Manage})
		}
	}
	key, err := h.vault.Change(ctx, a, change)
	if err != nil {
		return nil, err
	}
	return api.ChangeVaultEntry200JSONResponse{Id: key}, nil
}

// RevealVaultEntry is the only interactive plaintext endpoint.
func (h *apiHandler) RevealVaultEntry(ctx context.Context, req api.RevealVaultEntryRequestObject) (api.RevealVaultEntryResponseObject, error) {
	b := req.Body
	a, err := h.vaultActor(ctx, req.WorkspaceId, b != nil)
	if err != nil {
		return nil, err
	}
	fields, err := h.vault.Reveal(ctx, a, b.Id, b.Revision)
	if err != nil {
		return nil, err
	}
	return api.RevealVaultEntry200JSONResponse{Fields: fields}, nil
}
