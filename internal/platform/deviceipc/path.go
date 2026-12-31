// Package deviceipc keeps desktop command clients and the per-user agent on the same transport.
package deviceipc

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ConfigDir resolves the same settings location as the desktop platform adapter.
func ConfigDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("SOLOMAST_CONFIG_DIR")); dir != "" {
		return dir, nil
	}
	if runtime.GOOS == "windows" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "SoloMast"), nil
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "solomast"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "solomast"), nil
}

// Path selects the private command endpoint shared with the desktop shell.
func Path(dir string) string {
	if custom := strings.TrimSpace(os.Getenv("SOLOMAST_DEVICE_SOCKET")); custom != "" {
		return custom
	}
	if runtime.GOOS == "windows" {
		return pipeName(os.Getenv("USERNAME"))
	}
	if runtime.GOOS == "linux" {
		if runtimeDir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); runtimeDir != "" {
			return filepath.Join(runtimeDir, "solomast-device.sock")
		}
	}
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "device.sock")
}

func pipeName(user string) string {
	if user == "" {
		user = "user"
	}
	return `\\.\pipe\solomast-device-` + strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("._-", r) {
			return r
		}
		return '_'
	}, user)
}
