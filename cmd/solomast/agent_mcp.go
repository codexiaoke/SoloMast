package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var codexSolomastSection = regexp.MustCompile(`(?m)^\[mcp_servers\.solomast\]\r?\n(?:[^\[]*(?:\r?\n|$))*`)

func upsertCodexTomlMCP(existing, endpoint, token string, useEnv bool) string {
	var lines []string
	lines = append(lines, "[mcp_servers.solomast]")
	lines = append(lines, fmt.Sprintf("url = %q", endpoint))
	if !useEnv && token != "" {
		lines = append(lines, fmt.Sprintf("http_headers = { Authorization = %q }", "Bearer "+token))
	} else {
		lines = append(lines, `bearer_token_env_var = "SOLOMAST_AGENT_TOKEN"`)
	}
	block := strings.Join(lines, "\n") + "\n"

	if strings.TrimSpace(existing) == "" {
		return block
	}
	if codexSolomastSection.MatchString(existing) {
		replaced := codexSolomastSection.ReplaceAllString(existing, block)
		if !strings.HasSuffix(replaced, "\n") {
			replaced += "\n"
		}
		return replaced
	}
	return strings.TrimRight(existing, "\r\n") + "\n\n" + block
}

func upsertJSONAgentMCP(existing string, entry map[string]any) (string, error) {
	root := make(map[string]any)
	if strings.TrimSpace(existing) != "" {
		if err := json.Unmarshal([]byte(existing), &root); err != nil {
			return "", fmt.Errorf("parse existing json config: %w", err)
		}
	}
	servers, ok := root["mcpServers"].(map[string]any)
	if !ok || servers == nil {
		servers = make(map[string]any)
	}
	servers["solomast"] = entry
	root["mcpServers"] = servers

	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}

func writeAgentConfigWithBackup(targetPath, nextContent string) (string, bool, error) {
	existingBytes, err := os.ReadFile(targetPath) //nolint:gosec // G304: Path is strictly constructed from the user's home directory allowlist.
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", false, err
	}
	existing := string(existingBytes)
	if existing == nextContent {
		return "", false, nil
	}

	if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
		return "", false, err
	}

	var backupPath string
	if len(existingBytes) > 0 {
		stamp := time.Now().UTC().Format("2006-01-02T15-04-05Z")
		backupPath = targetPath + ".solomast-backup-" + stamp
		//nolint:gosec // G703: Path is strictly constructed from the allowlisted agent config directory under HOME.
		if err := os.WriteFile(backupPath, existingBytes, 0o600); err != nil {
			return "", false, fmt.Errorf("write config backup: %w", err)
		}
	}

	tmp := fmt.Sprintf("%s.solomast-tmp-%d", targetPath, time.Now().UnixNano())
	//nolint:gosec // G703: Path is strictly constructed from the allowlisted agent config directory under HOME.
	if err := os.WriteFile(tmp, []byte(nextContent), 0o600); err != nil {
		return backupPath, false, err
	}
	if err := os.Rename(tmp, targetPath); err != nil {
		_ = os.Remove(tmp)
		return backupPath, false, err
	}
	return backupPath, true, nil
}

func syncAgentMCP(agentFilter, endpoint, token string, useEnv bool, out io.Writer) error {
	if strings.TrimSpace(endpoint) == "" {
		cfg, err := readClientConnection()
		if err == nil && cfg.PanelURL != "" {
			endpoint = strings.TrimRight(cfg.PanelURL, "/") + "/mcp"
		}
	}
	if strings.TrimSpace(endpoint) == "" {
		return errors.New("provide --endpoint <panel-url/mcp> or run `solomast login --panel <url>` first")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	type target struct {
		id         string
		parentDir  string
		configPath string
	}
	allTargets := []target{
		{"codex", filepath.Join(home, ".codex"), filepath.Join(home, ".codex", "config.toml")},
		{"claude_code", filepath.Join(home, ".claude"), filepath.Join(home, ".claude.json")},
		{"gemini", filepath.Join(home, ".gemini"), filepath.Join(home, ".gemini", "settings.json")},
		{"cursor", filepath.Join(home, ".cursor"), filepath.Join(home, ".cursor", "mcp.json")},
	}

	selected := strings.TrimSpace(agentFilter)
	if selected == "" {
		selected = "all"
	}

	updated := 0
	for _, item := range allTargets {
		if selected != "all" && selected != item.id {
			continue
		}
		if selected == "all" {
			if _, statErr := os.Stat(item.parentDir); statErr != nil {
				continue
			}
		}

		raw, readErr := os.ReadFile(item.configPath) //nolint:gosec // G304: Path is strictly constructed from the allowlisted agent home directory.
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			return readErr
		}
		existing := string(raw)

		var next string
		switch item.id {
		case "codex":
			next = upsertCodexTomlMCP(existing, endpoint, token, useEnv)
		case "claude_code":
			auth := "Bearer ${SOLOMAST_AGENT_TOKEN}"
			if !useEnv && token != "" {
				auth = "Bearer " + token
			}
			next, err = upsertJSONAgentMCP(existing, map[string]any{
				"type":    "http",
				"url":     endpoint,
				"headers": map[string]any{"Authorization": auth},
			})
		case "gemini":
			auth := "Bearer $SOLOMAST_AGENT_TOKEN"
			if !useEnv && token != "" {
				auth = "Bearer " + token
			}
			next, err = upsertJSONAgentMCP(existing, map[string]any{
				"httpUrl": endpoint,
				"url":     endpoint,
				"headers": map[string]any{"Authorization": auth},
			})
		case "cursor":
			auth := "Bearer ${env:SOLOMAST_AGENT_TOKEN}"
			if !useEnv && token != "" {
				auth = "Bearer " + token
			}
			next, err = upsertJSONAgentMCP(existing, map[string]any{
				"url":     endpoint,
				"headers": map[string]any{"Authorization": auth},
			})
		}
		if err != nil {
			return fmt.Errorf("prepare %s config: %w", item.id, err)
		}

		backup, changed, writeErr := writeAgentConfigWithBackup(item.configPath, next)
		if writeErr != nil {
			return fmt.Errorf("write %s config: %w", item.id, writeErr)
		}
		if changed {
			updated++
			if backup != "" {
				_, _ = fmt.Fprintf(out, "%-12s updated %s (backup: %s)\n", item.id, item.configPath, backup)
			} else {
				_, _ = fmt.Fprintf(out, "%-12s created %s\n", item.id, item.configPath)
			}
		} else {
			_, _ = fmt.Fprintf(out, "%-12s already up to date (%s)\n", item.id, item.configPath)
		}
	}

	_, _ = fmt.Fprintf(out, "MCP sync finished (%d updated, endpoint: %s)\n", updated, endpoint)
	return nil
}
