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
	readEnvironments = "solomast_read_environments"
	saveEnvironment  = "solomast_save_environment"
	recordDeployment = "solomast_record_deployment"
)

func environmentTool(name string) toolDefinition {
	text := map[string]any{"type": "string"}
	timestamp := map[string]any{"type": "string", "format": "date-time"}
	props := map[string]any{"projectId": text, "serviceId": text}
	required := []string{"projectId"}
	description := "Read all services and the 25 most recent deployment results. Use a service id as serviceId to filter history. Increment offset by 25 when hasMore is true."
	if name != readEnvironments {
		props["health"] = map[string]any{"type": "string", "enum": []string{"unknown", "healthy", "degraded", "unavailable"}}
		props["checkedAt"] = timestamp
		props["baseVersion"] = map[string]any{"type": "integer", "minimum": 1}
		props["commit"] = map[string]any{"type": "string", "description": "Git hash of the reported version (7-64 hex digits)."}
	}
	switch name {
	case readEnvironments:
		props["offset"] = map[string]any{"type": "integer", "minimum": 0, "maximum": 1000000}
	case saveEnvironment:
		description = "Register an existing service with environment and service names or patch by serviceId (id) and baseVersion (revision) from solomast_read_environments. Use currentVersion for observed inventory. Include checkedAt for an actual health observation. Use a credential-free HTTP(S) URL without query or fragment. Never upload secrets. Does not probe or deploy."
		for _, field := range []string{"environment", "service", "device", "url", "method", "repository", "branch", "currentVersion"} {
			props[field] = text
		}
		props["port"] = map[string]any{"type": "integer", "minimum": 0, "maximum": 65535}
	case recordDeployment:
		description = "Record an already completed deploy or rollback in chronological order, using the current service revision as baseVersion. Include failureReason only for failures. Success changes the running version. Only include health with a real checkedAt at or after occurredAt. Never upload secrets or raw logs. Does not execute a deployment."
		required = append(required, "serviceId", "baseVersion", "action", "result", "targetVersion", "occurredAt")
		props["action"] = map[string]any{"type": "string", "enum": []string{"deploy", "rollback"}}
		props["result"] = map[string]any{"type": "string", "enum": []string{"succeeded", "failed"}}
		props["occurredAt"] = timestamp
		props["workItemIds"] = map[string]any{"type": "array", "items": text, "maxItems": 200, "uniqueItems": true}
		for _, field := range []string{"targetVersion", "notes", "failureReason", "iterationId", "milestoneId"} {
			props[field] = text
		}
	}
	return toolDefinition{Name: name, Description: description, InputSchema: map[string]any{"type": "object", "additionalProperties": false, "properties": props, "required": required}}
}

func (g *Gateway) environmentToolCall(ctx context.Context, auth agents.AuthenticatedAgent, name string, raw json.RawMessage) (any, error) {
	scope, err := agentProjectScope(auth, raw, name != readEnvironments)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	invalid := apperr.InvalidArgument("INVALID_ARGUMENTS", "Check environment fields, timestamps and service revision.")
	var result any
	switch name {
	case readEnvironments:
		var args struct {
			ProjectID string `json:"projectId"`
			ServiceID string `json:"serviceId"`
			Offset    int32  `json:"offset"`
		}
		if decoder.Decode(&args) != nil {
			return nil, invalid
		}
		return g.projects.ReadEnvironments(ctx, scope, args.ServiceID, args.Offset)
	case saveEnvironment:
		var args struct {
			ProjectID string `json:"projectId"`
			projects.EnvironmentChange
		}
		if decoder.Decode(&args) != nil {
			return nil, invalid
		}
		result, err = g.projects.SaveEnvironment(ctx, scope, args.EnvironmentChange)
	case recordDeployment:
		var args struct {
			ProjectID string `json:"projectId"`
			projects.DeploymentReport
		}
		if decoder.Decode(&args) != nil {
			return nil, invalid
		}
		result, err = g.projects.RecordDeployment(ctx, scope, args.DeploymentReport)
	}
	if err == nil && g.onEnvironmentChange != nil {
		g.onEnvironmentChange(scope.WorkspaceID)
	}
	return result, err
}
