package mcp

import (
	"bytes"
	"context"
	"encoding/json"

	"solomast/internal/agents"
	"solomast/internal/platform/apperr"
	"solomast/internal/projects"
)

const (
	readIterations = "solomast_read_iterations"
	saveIteration  = "solomast_save_iteration"
	saveMilestone  = "solomast_save_milestone"
)

func planTool(name string) toolDefinition {
	text := map[string]any{"type": "string"}
	ids := map[string]any{"type": "array", "items": text, "uniqueItems": true, "maxItems": 200}
	props := map[string]any{"projectId": text}
	description := "Read all parallel iterations, project and iteration milestones, linked work item IDs and release history before updating."
	if name != readIterations {
		props["iterationId"], props["title"], props["targetDate"] = text, text, text
		props["baseVersion"] = map[string]any{"type": "integer", "minimum": 1}
	}
	switch name {
	case saveIteration:
		description = "Create with title, or patch with iterationId and baseVersion. Use YYYY-MM-DD dates. workItemIds replaces the list of project tasks. Record actual delivery and explicit acceptance separately. Append release only for an already published version. Optional release.workItemIds must be completed linked tasks. Never triggers deployment."
		props["status"] = map[string]any{"type": "string", "enum": []string{"planned", "active", "completed", "canceled"}}
		props["goal"], props["blocker"], props["startDate"] = text, text, text
		props["delivery"], props["acceptance"], props["workItemIds"] = text, text, ids
		props["release"] = map[string]any{"type": "object", "additionalProperties": false, "required": []string{"version", "channel", "publishedOn"}, "properties": map[string]any{
			"version": text, "channel": text, "publishedOn": text, "notes": text, "workItemIds": ids,
		}}
	case saveMilestone:
		description = "Create with title or patch with milestoneId and baseVersion. Provide iterationId to link a checkpoint, empty to make it project-wide. Use YYYY-MM-DD for targetDate and actual reachedOn. Reached status requires reachedOn. Record the result. Cancel instead of deleting."
		props["milestoneId"], props["result"], props["reachedOn"] = text, text, text
		props["status"] = map[string]any{"type": "string", "enum": []string{"planned", "active", "reached", "canceled"}}
	}
	return toolDefinition{Name: name, Description: description, InputSchema: map[string]any{"type": "object", "additionalProperties": false, "properties": props, "required": []string{"projectId"}}}
}

func (g *Gateway) planToolCall(ctx context.Context, auth agents.AuthenticatedAgent, name string, raw json.RawMessage) (any, error) {
	scope, err := agentProjectScope(auth, raw, name != readIterations)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	invalid := apperr.InvalidArgument("INVALID_ARGUMENTS", "Check project plan fields and version.")
	var result any
	switch name {
	case readIterations:
		var args struct {
			ProjectID string `json:"projectId"`
		}
		if decoder.Decode(&args) != nil {
			return nil, invalid
		}
		return g.projects.ReadPlan(ctx, scope)
	case saveIteration:
		var args struct {
			ProjectID string `json:"projectId"`
			projects.IterationChange
		}
		if decoder.Decode(&args) != nil {
			return nil, invalid
		}
		result, err = g.projects.SaveIteration(ctx, scope, args.IterationChange)
	case saveMilestone:
		var args struct {
			ProjectID string `json:"projectId"`
			projects.MilestoneChange
		}
		if decoder.Decode(&args) != nil {
			return nil, invalid
		}
		result, err = g.projects.SaveMilestone(ctx, scope, args.MilestoneChange)
	}
	if err == nil && g.onPlanChange != nil {
		g.onPlanChange(scope.WorkspaceID)
	}
	return result, err
}
