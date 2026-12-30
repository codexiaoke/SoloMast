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

type taskFields struct {
	Title       *string                    `json:"title"`
	Description *string                    `json:"description"`
	Priority    *projects.WorkItemPriority `json:"priority"`
	Status      *projects.WorkItemStatus   `json:"status"`
	DueDate     *string                    `json:"dueDate"`
	Tags        *[]string                  `json:"tags"`
	Kind        *string                    `json:"kind"`
	ParentID    *string                    `json:"parentId"`
	Criteria    *string                    `json:"criteria"`
	Branch      *string                    `json:"branch"`
	Checklist   *[]projects.ChecklistEntry `json:"checklist"`
}

func (fields taskFields) patch(auth agents.AuthenticatedAgent, projectID id.ProjectID) *projects.AgentWorkItemPatch {
	return &projects.AgentWorkItemPatch{
		ProjectID: projectID, AgentID: auth.Agent.ID, AgentName: auth.Agent.Name,
		Kind: fields.Kind, ParentID: fields.ParentID, Criteria: fields.Criteria, Branch: fields.Branch, Checklist: fields.Checklist,
	}
}

func decodeTask(raw json.RawMessage, args any, fields *taskFields) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(args); err != nil || *fields == (taskFields{}) {
		return apperr.InvalidArgument("INVALID_ARGUMENTS", "Provide supported project task fields.")
	}
	if fields.Status != nil {
		*fields.Status = projects.WorkItemStatus(strings.TrimSpace(string(*fields.Status)))
		if *fields.Status == "" || *fields.Status == projects.WorkItemStatusInbox {
			return apperr.InvalidArgument("INVALID_WORK_ITEM_STATUS", "Use todo, doing, review, done, or canceled.")
		}
	}
	return nil
}

func (g *Gateway) toolCreateTask(ctx context.Context, auth agents.AuthenticatedAgent, raw json.RawMessage) (any, error) {
	if !auth.CanWrite() {
		return nil, apperr.Forbidden("WRITE_PERMISSION_REQUIRED", "Read-only external agents cannot create tasks.")
	}
	var args struct {
		ProjectID string `json:"projectId"`
		taskFields
	}
	if err := decodeTask(raw, &args, &args.taskFields); err != nil {
		return nil, err
	}
	projectID, err := id.ParseProject(args.ProjectID)
	if err != nil || args.Title == nil {
		return nil, apperr.InvalidArgument("INVALID_ARGUMENTS", "A valid projectId and title are required.")
	}
	if !auth.CanAccessProject(projectID, true) {
		return nil, apperr.Forbidden("PROJECT_WRITE_DENIED", "This project is outside the agent's write scope.")
	}
	in := projects.CreateWorkItemInput{
		ActorID: auth.Agent.CreatedBy, WorkspaceID: auth.Agent.WorkspaceID, ProjectID: projectID,
		Agent: args.patch(auth, projectID), Title: *args.Title,
	}
	if args.Description != nil {
		in.Description = *args.Description
	}
	if args.Status != nil {
		in.Status = *args.Status
	}
	if args.Priority != nil {
		in.Priority = projects.WorkItemPriority(strings.TrimSpace(string(*args.Priority)))
	}
	if args.Tags != nil {
		in.Tags = *args.Tags
	}
	if args.DueDate != nil {
		in.DueDate = *args.DueDate
	}
	if in.Agent.Kind == nil {
		in.Agent.Kind = new("task")
	}
	if in.Agent.ParentID == nil {
		in.Agent.ParentID = new("")
	}
	item, err := g.projects.CreateWorkItem(ctx, in)
	if err != nil {
		return nil, err
	}
	return g.changedTask(item), nil
}

func (g *Gateway) toolUpdateTask(ctx context.Context, auth agents.AuthenticatedAgent, raw json.RawMessage, statusOnly bool) (any, error) {
	if !auth.CanWrite() {
		return nil, apperr.Forbidden("WRITE_PERMISSION_REQUIRED", "Read-only external agents cannot modify tasks.")
	}
	var args struct {
		WorkItemID string `json:"workItemId"`
		taskFields
	}
	if err := decodeTask(raw, &args, &args.taskFields); err != nil {
		return nil, err
	}
	if statusOnly && (args.Status == nil || args.taskFields != (taskFields{Status: args.Status})) {
		return nil, apperr.InvalidArgument("INVALID_ARGUMENTS", "Only workItemId and status are supported by this tool.")
	}
	itemID, err := id.ParseWorkItem(args.WorkItemID)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORK_ITEM_ID", "Invalid workItemId format.")
	}
	current, err := g.projects.GetWorkItem(ctx, auth.Agent.CreatedBy, auth.Agent.WorkspaceID, itemID)
	if err != nil {
		return nil, err
	}
	if current.PersonalOnly || current.ProjectID.IsZero() || !auth.CanAccessProject(current.ProjectID, true) {
		return nil, apperr.Forbidden("PROJECT_WRITE_DENIED", "Only tasks in authorized projects can be modified.")
	}
	item, err := g.projects.UpdateWorkItem(ctx, projects.UpdateWorkItemInput{
		ActorID: auth.Agent.CreatedBy, WorkspaceID: auth.Agent.WorkspaceID, WorkItemID: itemID,
		Agent: args.patch(auth, current.ProjectID), Title: args.Title, Description: args.Description,
		Status: args.Status, Priority: args.Priority, Tags: args.Tags, DueDate: args.DueDate,
	})
	if err != nil {
		return nil, err
	}
	return g.changedTask(item), nil
}

func (g *Gateway) changedTask(item projects.WorkItem) map[string]any {
	// Only committed changes should invalidate active workbench queries.
	if g.onWorkItemChange != nil {
		g.onWorkItemChange(item.WorkspaceID)
	}
	return taskResult(item)
}

func taskResult(item projects.WorkItem) map[string]any {
	result := map[string]any{
		"id": item.ID.String(), "projectId": item.ProjectID.String(), "title": item.Title, "description": item.Description,
		"status": item.Status, "priority": item.Priority, "dueDate": item.DueDate, "tags": item.Tags, "parentId": item.ParentID.String(),
		"kind": "task",
	}
	if d := item.Details; d != nil {
		result["agentId"], result["agentName"] = d.AgentID.String(), d.AgentName
		if d.Kind != nil {
			result["kind"] = *d.Kind
		}
		if d.Criteria != nil {
			result["criteria"] = *d.Criteria
		}
		if d.Branch != nil {
			result["branch"] = *d.Branch
		}
		if d.Checklist != nil {
			result["checklist"] = *d.Checklist
		}
	}
	return result
}

func taskTool(create bool) toolDefinition {
	props := map[string]any{
		"title":       map[string]any{"type": "string", "description": "Up to 200 UTF-8 bytes."},
		"description": map[string]any{"type": "string", "description": "Up to 5000 UTF-8 bytes."},
		"kind":        map[string]any{"type": "string", "enum": []string{"epic", "requirement", "task", "bug"}},
		"priority":    map[string]any{"type": "string", "enum": []string{"low", "medium", "high", "urgent"}},
		"status":      map[string]any{"type": "string", "enum": []string{"todo", "doing", "review", "done", "canceled"}},
		"dueDate":     map[string]any{"type": "string", "description": "Deadline YYYY-MM-DD, or empty to clear."},
		"parentId":    map[string]any{"type": "string", "description": "Same-project parent work item ID. Empty moves this item to the top level."},
		"branch":      map[string]any{"type": "string", "description": "Git branch or empty to clear."},
		"criteria":    map[string]any{"type": "string", "description": "Acceptance criteria, up to 5000 UTF-8 bytes."},
		"tags":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"checklist": map[string]any{"type": "array", "maxItems": 50, "description": "Replace the lightweight checklist. Use child tasks for independently tracked work.",
			"items": map[string]any{"type": "object", "required": []string{"title", "done"}, "additionalProperties": false, "properties": map[string]any{
				"title": map[string]any{"type": "string"}, "done": map[string]any{"type": "boolean"},
			}},
		},
	}
	name, description, required := "solomast_update_task", "Patch an existing project task from the work conversation. Send only changed fields. Arrays replace prior values.", []string{"workItemId"}
	if create {
		name, description, required = "solomast_create_task", "Create a project work item after checking existing tasks. Set parentId to split work into sub-items.", []string{"projectId", "title"}
	}
	props[required[0]] = map[string]any{"type": "string"}
	return toolDefinition{Name: name, Description: description, InputSchema: map[string]any{
		"type": "object", "additionalProperties": false, "required": required, "properties": props,
	}}
}
