package mcp

import (
	"bytes"
	"context"
	"encoding/json"

	"solomast/internal/agents"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
)

const (
	readDocs  = "solomast_read_documents"
	saveDoc   = "solomast_save_document"
	reviewDoc = "solomast_review_document"
)

func documentTool(name string) toolDefinition {
	text := map[string]any{"type": "string"}
	number := map[string]any{"type": "integer", "minimum": 1}
	status := map[string]any{"type": "string", "enum": []string{"draft", "discussion", "review", "confirmed", "archived"}}
	links := map[string]any{"type": "array", "items": text, "description": "Existing work item IDs in this project."}
	props := map[string]any{"projectId": text, "documentId": text}
	required := []string{"projectId"}
	description := "Search current Markdown documents (query), or read one with documentId and optional version. Heading line numbers start at 1."
	switch name {
	case readDocs:
		props["query"], props["version"] = text, number
	case saveDoc:
		description = "Create a hosted Markdown document with path and markdown, or revise with documentId and baseVersion. For Git sources run solomast docs sync from the checkout. Do not invent decisions: confirmed requires the developer's explicit conclusion. New text resets section annotations and confirmation. Never include secrets."
		required = append(required, "summary")
		for _, key := range []string{"summary", "title", "category", "decision", "markdown", "path", "repository", "commit"} {
			props[key] = text
		}
		props["baseVersion"] = map[string]any{"type": "integer", "minimum": 0}
		props["status"], props["workItemIds"] = status, links
		props["sections"] = map[string]any{"type": "array", "description": "Replace annotations. Use 1-based ATX heading lines in this version.",
			"items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"line", "status"}, "properties": map[string]any{
				"line": number, "status": status, "decision": text, "workItemIds": links,
			}}}
	case reviewDoc:
		description = "Add an opinion (body and optional heading line) to the exact version, or record a developer's response with reviewId, status and resolution. Does not change document text."
		required = append(required, "documentId", "version")
		props["version"], props["line"], props["reviewId"], props["body"], props["resolution"] = number, number, text, text, text
		props["status"] = map[string]any{"type": "string", "enum": []string{"accepted", "declined", "deferred"}}
	}
	return toolDefinition{Name: name, Description: description, InputSchema: map[string]any{"type": "object", "additionalProperties": false, "properties": props, "required": required}}
}

func (g *Gateway) documentToolCall(ctx context.Context, auth agents.AuthenticatedAgent, name string, raw json.RawMessage) (any, error) {
	scope, err := agentProjectScope(auth, raw, name != readDocs)
	if err != nil {
		return nil, err
	}
	project := scope.ProjectID
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	invalid := apperr.InvalidArgument("INVALID_ARGUMENTS", "Check the document arguments and version.")
	var result any
	switch name {
	case readDocs:
		var args struct {
			ProjectID  string `json:"projectId"`
			DocumentID string `json:"documentId"`
			Version    int32  `json:"version"`
			Query      string `json:"query"`
		}
		if decoder.Decode(&args) != nil {
			return nil, invalid
		}
		if args.DocumentID == "" {
			if args.Version != 0 {
				return nil, invalid
			}
			items, listErr := g.projects.ListDocuments(ctx, scope, args.Query)
			if listErr != nil {
				return nil, listErr
			}
			repos, repoErr := g.projects.DocumentRepositories(ctx, scope)
			return map[string]any{"items": items, "repositories": repos, "canWrite": auth.CanAccessProject(project, true)}, repoErr
		}
		doc, parseErr := id.ParseDocument(args.DocumentID)
		if parseErr != nil {
			return nil, invalid
		}
		return g.projects.GetDocument(ctx, scope, doc, args.Version)
	case saveDoc:
		var args struct {
			ProjectID string `json:"projectId"`
			projects.DocumentChange
		}
		if decoder.Decode(&args) != nil {
			return nil, invalid
		}
		result, err = g.projects.SaveDocument(ctx, scope, args.DocumentChange)
	case reviewDoc:
		var args struct {
			ProjectID  string `json:"projectId"`
			DocumentID string `json:"documentId"`
			Version    int32  `json:"version"`
			Line       int32  `json:"line"`
			Body       string `json:"body"`
			ReviewID   string `json:"reviewId"`
			Status     string `json:"status"`
			Resolution string `json:"resolution"`
		}
		if decoder.Decode(&args) != nil {
			return nil, invalid
		}
		doc, parseErr := id.ParseDocument(args.DocumentID)
		if parseErr != nil {
			return nil, invalid
		}
		r := projects.DocumentReview{Version: args.Version, Line: args.Line, Body: args.Body, Status: args.Status, Resolution: args.Resolution}
		if args.ReviewID != "" {
			r.ID, err = id.ParseDocumentReview(args.ReviewID)
			if err != nil {
				return nil, invalid
			}
		}
		result, err = g.projects.ReviewDocument(ctx, scope, doc, r)
	}
	if err == nil && g.onDocumentChange != nil {
		g.onDocumentChange(scope.WorkspaceID)
	}
	return result, err
}
