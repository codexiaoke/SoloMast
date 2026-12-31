package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"solomast/internal/platform/id"
	"solomast/internal/projects"
)

type docsClient struct {
	client                   *http.Client
	endpoint, token, project string
}

func runDocs(ctx context.Context, args []string) error {
	if len(args) < 1 || args[0] != "sync" {
		return errors.New("usage: solomast docs sync --project <id>")
	}
	flags := flag.NewFlagSet("docs sync", flag.ContinueOnError)
	project := flags.String("project", "", "Authorized SoloMast project ID")
	if err := flags.Parse(subArgs(args)); err != nil {
		return err
	}
	projectID := strings.TrimSpace(*project)
	if projectID == "" {
		if cwd, err := os.Getwd(); err == nil {
			if bound, err := resolveBoundProject(cwd); err == nil && bound != nil {
				projectID = bound.ProjectID
			}
		}
	}
	if _, err := id.ParseProject(projectID); err != nil || flags.NArg() != 0 {
		return errors.New("provide --project <projectId> or bind this directory with `solomast link`")
	}
	token := strings.TrimSpace(os.Getenv("SOLOMAST_AGENT_TOKEN"))
	if token == "" {
		return errors.New("SOLOMAST_AGENT_TOKEN is required")
	}
	cfg, err := readClientConnection()
	if err != nil {
		return err
	}
	endpoint := strings.TrimSpace(os.Getenv("SOLOMAST_MCP_URL"))
	if endpoint == "" {
		if cfg.PanelURL != "" {
			endpoint = strings.TrimRight(cfg.PanelURL, "/") + "/mcp"
		} else {
			endpoint = "http://127.0.0.1:8080/mcp"
		}
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil {
		return errors.New("invalid SOLOMAST_MCP_URL")
	}
	localHTTP := u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1")
	if u.Scheme != "https" && !localHTTP {
		return errors.New("use an HTTPS SOLOMAST_MCP_URL or a loopback development server")
	}
	client := docsClient{endpoint: endpoint, token: token, project: projectID, client: &http.Client{
		Transport:     savedPanelTransport(u, cfg),
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	return client.sync(ctx)
}

func (c docsClient) call(ctx context.Context, name string, fields map[string]any, out any) error {
	fields["projectId"] = c.project
	data, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": fields}})
	if err != nil {
		return err
	}
	if len(data) > 1<<20 {
		return errors.New("encoded document exceeds the 1 MiB MCP request limit")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("call panel: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("panel returned HTTP %d", resp.StatusCode)
	}
	var reply struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&reply); err != nil || len(reply.Result.Content) != 1 {
		return errors.New("invalid MCP response")
	}
	raw := reply.Result.Content[0].Text
	if reply.Result.IsError {
		return fmt.Errorf("document operation rejected: %s", raw)
	}
	return json.Unmarshal([]byte(raw), out)
}

func (c docsClient) sync(ctx context.Context) error {
	repo, err := gitRepository(ctx)
	if err != nil {
		return err
	}
	var index struct {
		Items        []projects.DocumentHeader `json:"items"`
		Repositories []string                  `json:"repositories"`
		CanWrite     bool                      `json:"canWrite"`
	}
	if err = c.call(ctx, "solomast_read_documents", map[string]any{}, &index); err != nil {
		return err
	}
	// Check both the grant and registered origin before transmitting any repository content.
	if !index.CanWrite || !repo.registered(index.Repositories) {
		return errors.New("origin is not registered for this project or the agent cannot write")
	}
	prior := make(map[string]projects.DocumentHeader)
	checked := map[string]bool{repo.head: true}
	for _, row := range index.Items {
		if row.Repository != repo.origin || !trackedDoc(row.Path) {
			continue
		}
		// A stale checkout must not publish new files before discovering a conflict on a later path.
		if !checked[row.Commit] {
			if !repo.descendsFrom(ctx, row.Commit) {
				return errors.New("checkout must contain the previous synchronized commits")
			}
			checked[row.Commit] = true
		}
		prior[row.Path] = row
	}
	files, err := repo.files(ctx)
	if err != nil {
		return err
	}
	updated := 0
	for _, file := range files {
		old := prior[file.path]
		delete(prior, file.path)
		change, err := repo.change(ctx, file, old)
		if err != nil {
			return fmt.Errorf("read %q: %w", file.path, err)
		}
		if change == nil {
			continue
		}
		var result projects.DocumentHeader
		if err = c.call(ctx, "solomast_save_document", change, &result); err != nil {
			return fmt.Errorf("sync %q: %w", file.path, err)
		}
		updated++
	}
	for _, old := range prior {
		if old.Status == "archived" {
			continue
		}
		change := map[string]any{"documentId": old.ID, "baseVersion": old.Version, "status": "archived", "commit": repo.head, "summary": "Removed in Git " + repo.head}
		var result projects.DocumentHeader
		if err = c.call(ctx, "solomast_save_document", change, &result); err != nil {
			return err
		}
		updated++
	}
	fmt.Printf("Synced %d changes from %s (%d Markdown files).\n", updated, repo.head[:12], len(files))
	return nil
}
