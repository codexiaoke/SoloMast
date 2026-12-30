package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"solomast/internal/agents"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
)

func recordMemoryTool() toolDefinition {
	return toolDefinition{
		Name:        "solomast_record_memory",
		Description: "Append a project decision or durable note from the current conversation. Only report a decision explicitly made by the developer. Use a note for suggestions. Never include secrets. This does not confirm or replace a prior decision.",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"projectId", "kind", "title", "content"},
			"properties": map[string]any{
				"projectId": map[string]any{"type": "string", "description": "Authorized project ID."},
				"kind":      map[string]any{"type": "string", "enum": []string{"decision", "note"}},
				"title":     map[string]any{"type": "string", "description": "Short title, up to 200 UTF-8 bytes."},
				"content":   map[string]any{"type": "string", "description": "Decision rationale and tradeoffs or note in Markdown, up to 12000 UTF-8 bytes."},
				"outcome":   map[string]any{"type": "string", "enum": []string{"adopted", "rejected", "deferred"}, "description": "Required only for decisions. Omit for notes."},
			},
		},
	}
}

func (g *Gateway) toolRecordMemory(ctx context.Context, auth agents.AuthenticatedAgent, raw json.RawMessage) (any, error) {
	if !auth.CanWrite() {
		return nil, apperr.Forbidden("WRITE_PERMISSION_REQUIRED", "Read-only external agents cannot record memories.")
	}
	var args struct {
		ProjectID string                     `json:"projectId"`
		Kind      projects.ProjectMemoryKind `json:"kind"`
		Title     string                     `json:"title"`
		Content   string                     `json:"content"`
		Outcome   string                     `json:"outcome"`
	}
	// Identity, confirmation and source metadata must come from the authenticated session.
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&args); err != nil {
		return nil, apperr.InvalidArgument("INVALID_ARGUMENTS", "Invalid project memory arguments.")
	}
	projectID, err := id.ParseProject(strings.TrimSpace(args.ProjectID))
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid projectId format.")
	}
	if !auth.CanAccessProject(projectID, true) {
		return nil, apperr.Forbidden("PROJECT_WRITE_DENIED", "This agent lacks write permission on the specified project.")
	}
	meta := map[string]any{"agentName": auth.Agent.Name, "deviceLabel": auth.Agent.DeviceLabel}
	switch args.Kind {
	case projects.MemoryKindDecision:
		if args.Outcome != "adopted" && args.Outcome != "rejected" && args.Outcome != "deferred" {
			return nil, apperr.InvalidArgument("INVALID_OUTCOME", "Decisions require an adopted, rejected or deferred outcome.")
		}
		meta["outcome"] = args.Outcome
	case projects.MemoryKindNote:
		if args.Outcome != "" {
			return nil, apperr.InvalidArgument("INVALID_OUTCOME", "Notes have no decision outcome.")
		}
	case projects.MemoryKindHandoff:
		return nil, apperr.InvalidArgument("INVALID_MEMORY_KIND", "Use solomast_report_progress with status handoff.")
	case projects.MemoryKindIdeaOrigin, projects.MemoryKindResearchReport:
		return nil, apperr.InvalidArgument("INVALID_MEMORY_KIND", "Only project conversion can create archived source records.")
	default:
		return nil, apperr.InvalidArgument("INVALID_MEMORY_KIND", "Only decision and note entries are accepted here.")
	}
	created, err := g.projects.CreateProjectMemory(ctx, projects.CreateProjectMemoryInput{
		ActorID: auth.Agent.CreatedBy, AgentID: auth.Agent.ID, WorkspaceID: auth.Agent.WorkspaceID,
		ProjectID: projectID, Kind: args.Kind, Title: args.Title, Content: args.Content, Metadata: meta,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"memoryId": created.ID.String(), "kind": created.Kind, "confirmed": created.Confirmed}, nil
}
