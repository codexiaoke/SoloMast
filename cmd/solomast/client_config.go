package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type cliConnectionConfig struct {
	PanelURL            string            `json:"panelUrl,omitempty"`
	TrustedFingerprints map[string]string `json:"trustedFingerprints,omitempty"`
	HostRole            string            `json:"hostRole,omitempty"`
	HostingMode         string            `json:"hostingMode,omitempty"`
	RemotePaused        bool              `json:"remotePaused,omitempty"`
	LastConnectedAt     string            `json:"lastConnectedAt,omitempty"`
}

type projectBinding struct {
	ProjectID     string `json:"projectId"`
	ProjectName   string `json:"projectName"`
	DirectoryPath string `json:"directoryPath"`
	UpdatedAt     string `json:"updatedAt"`
}

type projectBindingsFile struct {
	Bindings []projectBinding `json:"bindings"`
}

func clientConfigDir() (string, error) {
	if custom := strings.TrimSpace(os.Getenv("SOLOMAST_CONFIG_DIR")); custom != "" {
		return custom, nil
	}
	if runtime.GOOS == "windows" {
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			return filepath.Join(appData, "SoloMast"), nil
		}
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "solomast"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home: %w", err)
	}
	return filepath.Join(home, ".config", "solomast"), nil
}

func clientDeviceSocketPath() (string, error) {
	if custom := strings.TrimSpace(os.Getenv("SOLOMAST_DEVICE_SOCKET")); custom != "" {
		return custom, nil
	}
	if runtime.GOOS == "linux" {
		if runtimeDir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); runtimeDir != "" {
			return filepath.Join(runtimeDir, "solomast-device.sock"), nil
		}
	}
	dir, err := clientConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "device.sock"), nil
}

func readClientConnection() (cliConnectionConfig, error) {
	dir, err := clientConfigDir()
	if err != nil {
		return cliConnectionConfig{}, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "connection.json")) //nolint:gosec // G304: Path is scoped to the user-owned SoloMast config directory.
	if errors.Is(err, os.ErrNotExist) {
		return cliConnectionConfig{HostRole: "client_only", HostingMode: "restricted"}, nil
	}
	if err != nil {
		return cliConnectionConfig{}, err
	}
	var cfg cliConnectionConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cliConnectionConfig{}, fmt.Errorf("parse connection.json: %w", err)
	}
	if cfg.HostRole == "" {
		cfg.HostRole = "client_only"
	}
	return cfg, nil
}

func writeClientConnection(cfg cliConnectionConfig) error {
	dir, err := clientConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(dir, "connection.json")
	tmp := fmt.Sprintf("%s.%d.tmp", target, time.Now().UnixNano())
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

func readProjectBindings() ([]projectBinding, error) {
	dir, err := clientConfigDir()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "projects.json")) //nolint:gosec // G304: Path is scoped to the user-owned SoloMast config directory.
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc projectBindingsFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse projects.json: %w", err)
	}
	return doc.Bindings, nil
}

func saveProjectBinding(binding projectBinding) error {
	dir, err := clientConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	existing, err := readProjectBindings()
	if err != nil {
		return err
	}
	cleanDir, err := filepath.Abs(binding.DirectoryPath)
	if err != nil {
		return err
	}
	binding.DirectoryPath = cleanDir
	binding.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	next := make([]projectBinding, 0, len(existing)+1)
	for _, item := range existing {
		absItem, _ := filepath.Abs(item.DirectoryPath)
		if item.ProjectID == binding.ProjectID || absItem == cleanDir {
			continue
		}
		next = append(next, item)
	}
	next = append(next, binding)

	data, err := json.MarshalIndent(projectBindingsFile{Bindings: next}, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(dir, "projects.json")
	tmp := fmt.Sprintf("%s.%d.tmp", target, time.Now().UnixNano())
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

// resolveBoundProject walks upward from startDir to match the nearest bound project directory.
func resolveBoundProject(startDir string) (*projectBinding, error) {
	bindings, err := readProjectBindings()
	if err != nil || len(bindings) == 0 {
		return nil, err
	}
	current, err := filepath.Abs(startDir)
	if err != nil {
		return nil, err
	}

	byPath := make(map[string]projectBinding, len(bindings))
	for _, item := range bindings {
		if abs, err := filepath.Abs(item.DirectoryPath); err == nil {
			byPath[abs] = item
		}
	}

	for {
		if found, ok := byPath[current]; ok {
			copyItem := found
			return &copyItem, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil, nil
		}
		current = parent
	}
}
