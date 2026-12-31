package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"solomast/internal/agents"
	"solomast/internal/configs"
)

const (
	readConfigs  = "solomast_read_configs"
	changeConfig = "solomast_change_config"
)

func configTool(name string) toolDefinition {
	text := map[string]any{"type": "string"}
	props := map[string]any{"projectId": text, "serviceId": text}
	required := []string{"projectId"}
	desc := "Read scoped configuration templates, target IDs, versions and pending proposals. Supply serviceId for just the effective files and variables. No tokens or resolved secrets."
	if name == changeConfig {
		desc = "Preview one project configuration change, then publish with the returned preview and identical input. Use baseRevision 0 for a new override. Include environment with serviceId. Set removed=true and content empty to restore inheritance. A pending result requires panel approval. Never send plaintext credentials."
		props["action"] = map[string]any{"type": "string", "enum": []string{"preview", "publish"}}
		props["format"] = map[string]any{"type": "string", "enum": []string{"variable", "env", "yaml", "json", "toml", "properties"}}
		props["baseRevision"] = map[string]any{"type": "integer", "minimum": 0}
		props["removed"] = map[string]any{"type": "boolean"}
		for _, k := range []string{"environment", "name", "content", "preview"} {
			props[k] = text
		}
		required = append(required, "action", "name", "format", "content", "baseRevision")
	}
	return toolDefinition{Name: name, Description: desc, InputSchema: map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}}
}

func (g *Gateway) configCall(ctx context.Context, auth agents.AuthenticatedAgent, name string, raw json.RawMessage) (any, error) {
	scope, err := agentProjectScope(auth, raw, name == changeConfig)
	if err != nil {
		return nil, err
	}
	if g.configs == nil {
		return nil, configs.Denied()
	}
	a := configs.Actor{Workspace: scope.WorkspaceID, User: scope.ActorID, Agent: scope.AgentID, Name: scope.AgentName}
	var v struct {
		configs.Entry
		Action       string `json:"action"`
		BaseRevision *int   `json:"baseRevision"`
		Preview      string `json:"preview"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || v.ProjectID != scope.ProjectID.String() {
		return nil, configs.Invalid()
	}
	if name == changeConfig {
		if v.BaseRevision == nil {
			return nil, configs.Invalid()
		}
		return g.configs.Change(ctx, a, configs.Change{Action: v.Action, Entry: v.Entry, BaseRevision: *v.BaseRevision, Preview: v.Preview})
	}
	idx, err := g.configs.List(ctx, a, v.ProjectID)
	if err != nil {
		return nil, err
	}
	if v.ServiceID == "" {
		idx.Entries = slices.DeleteFunc(idx.Entries, func(r configs.Revision) bool { return r.Entry.Format == "policy" })
		return idx, nil
	}
	for _, t := range idx.Targets {
		if t.ID == v.ServiceID {
			resolved, files := configs.Resolve(t, idx.Entries)
			return map[string]any{"target": resolved, "files": files}, nil
		}
	}
	return nil, configs.Denied()
}
