package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"solomast/internal/hostagent"
	"solomast/internal/platform/deviceipc"
	"solomast/internal/platform/id"
)

func daemonSocketClient(socketPath string) *http.Client {
	return &http.Client{
		Timeout: 4 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return deviceipc.Dial(ctx, socketPath)
			},
		},
	}
}

func callLocalDaemon(ctx context.Context, method, path string, body any, out any) (int, error) {
	if !strings.HasPrefix(path, "/v1/") {
		return 0, errors.New("invalid local daemon path")
	}
	socketPath, err := clientDeviceSocketPath()
	if err != nil {
		return 0, err
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}
	//nolint:gosec // G704: Transport dials only the user-private local Unix domain socket.
	req, err := http.NewRequestWithContext(ctx, method, "http://unix"+path, reader)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := daemonSocketClient(socketPath)
	if path == "/v1/pair" || path == "/v1/previews/publish" || strings.HasPrefix(path, "/v1/networks/") {
		// Pairing and HTTPS route verification wait on a remote endpoint.
		client.Timeout = 15 * time.Second
	}
	defer client.CloseIdleConnections()
	//nolint:gosec // G704: Transport dials only the user-private local Unix domain socket.
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if out != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

func runStatus(ctx context.Context, out io.Writer) error {
	cfg, err := readClientConnection()
	if err != nil {
		return err
	}
	panel := cfg.PanelURL
	if panel == "" {
		panel = "(not configured — run `solomast login --panel <url>` or open SoloMast Desktop)"
	}

	var daemonStatus hostagent.LocalControlStatus
	daemonOnline := false
	if code, err := callLocalDaemon(ctx, http.MethodGet, "/v1/status", nil, &daemonStatus); err == nil && code == http.StatusOK {
		daemonOnline = true
	}

	cwd, _ := os.Getwd()
	bound, _ := resolveBoundProject(cwd)

	_, _ = fmt.Fprintf(out, "Panel:        %s\n", panel)
	if daemonOnline {
		_, _ = fmt.Fprintf(out, "Host Role:    %s (daemon online, v%s)\n", daemonStatus.HostRole, daemonStatus.DaemonVersion)
		_, _ = fmt.Fprintf(out, "Remote Ops:   paused=%v, activeShares=%d\n", daemonStatus.RemotePaused, daemonStatus.ActiveShares)
		printGateway(out, daemonStatus)
	} else {
		_, _ = fmt.Fprintf(out, "Host Role:    %s (daemon standby)\n", cfg.HostRole)
	}
	if bound != nil {
		_, _ = fmt.Fprintf(out, "Directory:    bound to %s (%s)\n", bound.ProjectName, bound.ProjectID)
	} else {
		_, _ = fmt.Fprintf(out, "Directory:    not bound (run `solomast link --project <id>`)\n")
	}
	return nil
}

func runLogin(ctx context.Context, args []string, out io.Writer) error {
	return runLoginWithIO(ctx, args, newCLIIO(nil, out, out, false))
}

func runLoginWithIO(ctx context.Context, args []string, ioCtx *cliIO) error {
	flags := flag.NewFlagSet("login", flag.ContinueOnError)
	flags.SetOutput(ioCtx.errOut)
	panel := flags.String("panel", "", "SoloMast panel URL (http:// or https://)")
	fingerprint := flags.String("fingerprint", "", "Trusted SHA-256 TLS fingerprint for a self-signed panel")
	trustSelfSigned := flags.Bool("trust-self-signed", false, "Accept and pin the presented self-signed TLS fingerprint (TOFU)")
	skipProbe := flags.Bool("skip-probe", false, "Save panel URL without probing reachability")
	if err := flags.Parse(args); err != nil {
		return err
	}

	cfg, err := readClientConnection()
	if err != nil {
		return err
	}
	if cfg.TrustedFingerprints == nil {
		cfg.TrustedFingerprints = make(map[string]string)
	}

	target := strings.TrimSpace(*panel)
	if target == "" {
		if !ioCtx.interactive {
			return errors.New("usage: solomast login --panel <http(s)://panel-url> [--fingerprint <sha256> | --trust-self-signed]")
		}
		target, err = ioCtx.promptLine("SoloMast 主面板地址 (例如 https://panel.example.com 或 http://127.0.0.1:8080)", cfg.PanelURL)
		if err != nil {
			return err
		}
	}
	parsed, err := url.Parse(target)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("panel URL must use http:// or https:// with a valid host")
	}
	normalized := strings.TrimRight(parsed.String(), "/")

	pinnedFP := normalizeFingerprint(*fingerprint)
	if pinnedFP == "" {
		pinnedFP = cfg.TrustedFingerprints[parsed.Host]
	}

	if !*skipProbe {
		res, err := probePanel(ctx, normalized, pinnedFP)
		if err != nil {
			return err
		}
		if res.UntrustedCert && res.CertificateInfo != nil {
			accepted := *trustSelfSigned
			if !accepted && ioCtx.interactive {
				_, _ = fmt.Fprintf(ioCtx.out, "\n检测到自签 HTTPS 证书 (%s)\n", res.CertificateInfo.Host)
				_, _ = fmt.Fprintf(ioCtx.out, "  Subject:     %s\n", res.CertificateInfo.Subject)
				_, _ = fmt.Fprintf(ioCtx.out, "  Valid Until: %s\n", res.CertificateInfo.ValidTo)
				_, _ = fmt.Fprintf(ioCtx.out, "  SHA-256:     %s\n", res.CertificateInfo.Fingerprint256)
				accepted, err = ioCtx.promptConfirm("是否信任并固定该证书指纹 (TOFU)？", false)
				if err != nil {
					return err
				}
			}
			if accepted {
				pinnedFP = res.CertificateInfo.Fingerprint256
				res, err = probePanel(ctx, normalized, pinnedFP)
				if err != nil {
					return err
				}
			} else {
				_, _ = fmt.Fprintf(ioCtx.out, "Untrusted TLS certificate from %s\n", res.CertificateInfo.Host)
				_, _ = fmt.Fprintf(ioCtx.out, "  Subject:     %s\n", res.CertificateInfo.Subject)
				_, _ = fmt.Fprintf(ioCtx.out, "  Valid Until: %s\n", res.CertificateInfo.ValidTo)
				_, _ = fmt.Fprintf(ioCtx.out, "  SHA-256:     %s\n", res.CertificateInfo.Fingerprint256)
				_, _ = fmt.Fprintf(ioCtx.out, "Re-run to trust and pin this certificate:\n  solomast login --panel %s --fingerprint %s\n",
					normalized, res.CertificateInfo.Fingerprint256)
				return errors.New("untrusted TLS certificate requires explicit TOFU confirmation")
			}
		}
		if !res.Reachable {
			return fmt.Errorf("panel health check failed: %s", res.Message)
		}
		normalized = res.NormalizedURL
		if res.PanelVersion != "" {
			_, _ = fmt.Fprintf(ioCtx.out, "Connected to SoloMast panel %s (v%s)\n", normalized, res.PanelVersion)
		}
	}

	cfg.PanelURL = normalized
	if pinnedFP != "" {
		cfg.TrustedFingerprints[parsed.Host] = pinnedFP
	}
	cfg.LastConnectedAt = time.Now().UTC().Format(time.RFC3339)
	if err := writeClientConnection(cfg); err != nil {
		return err
	}
	if err := applyDeviceChange(ctx, "/v1/mode", map[string]any{"panelUrl": normalized}); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(ioCtx.out, "Saved SoloMast primary panel: %s\n", normalized)
	return nil
}

func runLink(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("link", flag.ContinueOnError)
	projectID := flags.String("project", "", "SoloMast project ID (e.g. prj_...)")
	name := flags.String("name", "", "Human-readable project name (defaults to folder name)")
	dir := flags.String("dir", "", "Directory to bind (defaults to current working directory)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if _, err := id.ParseProject(strings.TrimSpace(*projectID)); err != nil {
		return errors.New("usage: solomast link --project <prj_...> [--name <name>] [--dir <path>]")
	}
	targetDir := strings.TrimSpace(*dir)
	if targetDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		targetDir = cwd
	}
	absDir, err := filepath.Abs(targetDir)
	if err != nil {
		return err
	}
	projectName := strings.TrimSpace(*name)
	if projectName == "" {
		projectName = filepath.Base(absDir)
	}
	if err := saveProjectBinding(projectBinding{
		ProjectID:     strings.TrimSpace(*projectID),
		ProjectName:   projectName,
		DirectoryPath: absDir,
	}); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "Bound %s -> %s (%s)\n", absDir, projectName, strings.TrimSpace(*projectID))
	return nil
}

func runPreview(ctx context.Context, args []string, out io.Writer) error {
	first := firstArg(args)
	if first == "" {
		return errors.New("usage: solomast preview <port> [--publish] [--ttl 2h] [--label name] | ls | stop <id>")
	}
	switch first {
	case "ls":
		var status hostagent.LocalControlStatus
		code, err := callLocalDaemon(ctx, http.MethodGet, "/v1/status", nil, &status)
		if err != nil || code != http.StatusOK {
			return errors.New("local solomast-device daemon is not running")
		}
		count := 0
		for _, share := range status.Shares {
			if share.Kind != "preview" {
				continue
			}
			count++
			pub := "(local-only)"
			if share.PublicURL != nil && share.VerifiedAt != "" {
				pub = *share.PublicURL
			}
			_, _ = fmt.Fprintf(out, "%s  %s  %s  %s\n", share.ID, share.Label, share.LocalTarget, pub)
		}
		if count == 0 {
			_, _ = fmt.Fprintln(out, "No active local previews.")
		}
		return nil
	case "stop":
		if len(args) < 2 {
			return errors.New("usage: solomast preview stop <shareId>")
		}
		var res struct {
			Stopped bool `json:"stopped"`
		}
		code, err := callLocalDaemon(ctx, http.MethodDelete, "/v1/shares/"+url.PathEscape(args[1]), nil, &res)
		if err != nil || code != http.StatusOK {
			return errors.New("failed to contact local solomast-device daemon")
		}
		_, _ = fmt.Fprintf(out, "Preview %s stopped=%v\n", args[1], res.Stopped)
		return nil
	default:
		port, err := strconv.Atoi(first)
		if err != nil || port < 1 || port > 65535 {
			return errors.New("usage: solomast preview <port> [--publish] [--ttl 2h] [--label name]")
		}
		flags := flag.NewFlagSet("preview", flag.ContinueOnError)
		publish := flags.Bool("publish", false, "Use the approved frp route for this port")
		ttl := flags.Duration("ttl", 2*time.Hour, "Preview lifetime (e.g. 2h, 30m)")
		label := flags.String("label", "", "Preview display label")
		if err := flags.Parse(subArgs(args)); err != nil {
			return err
		}
		path := "/v1/previews"
		if *publish {
			path += "/publish"
			explicit := false
			flags.Visit(func(f *flag.Flag) { explicit = explicit || f.Name == "ttl" })
			if !explicit {
				*ttl = 24 * time.Hour
			}
		}
		if flags.NArg() != 0 || *ttl < time.Minute || *ttl > 7*24*time.Hour || *ttl%time.Minute != 0 {
			return errors.New("preview lifetime must be a whole number of minutes between 1m and 168h")
		}
		ttlMin := int(*ttl / time.Minute)
		var share struct {
			hostagent.LocalShare
			Error string `json:"error"`
		}
		code, err := callLocalDaemon(ctx, http.MethodPost, path, map[string]any{
			"port":       port,
			"label":      *label,
			"ttlMinutes": ttlMin,
			"createdBy":  "cli",
		}, &share)
		if err != nil || code < 200 || code >= 300 {
			if code == http.StatusConflict && share.Error != "" {
				return errors.New(share.Error)
			}
			return errors.New("unable to start preview: check the local device version and status")
		}
		_, _ = fmt.Fprintf(out, "Preview ID: %s\nTarget:     %s\n", share.ID, share.LocalTarget)
		if share.PublicURL != nil && share.VerifiedAt != "" {
			_, _ = fmt.Fprintf(out, "Preview URL: %s\n", *share.PublicURL)
		} else {
			_, _ = fmt.Fprintln(out, "Local only. No public URL was published.")
		}
		if share.ExpiresAt != nil {
			_, _ = fmt.Fprintf(out, "Expires At: %s\n", *share.ExpiresAt)
		}
		return nil
	}
}

func runDeviceWithIO(ctx context.Context, args []string, ioCtx *cliIO) error {
	out := ioCtx.out
	subcmd := firstArg(args)
	if subcmd == "" || subcmd == "status" {
		var status hostagent.LocalControlStatus
		code, err := callLocalDaemon(ctx, http.MethodGet, "/v1/status", nil, &status)
		if err != nil || code != http.StatusOK {
			cfg, cfgErr := readClientConnection()
			if cfgErr != nil {
				return cfgErr
			}
			_, _ = fmt.Fprintf(out, "solomast-device: standby (configured role: %s)\n", cfg.HostRole)
			return nil
		}
		_, _ = fmt.Fprintf(out, "solomast-device: online v%s\nRole:            %s (%s)\nRemote Paused:   %v\nActive Shares:   %d\n",
			status.DaemonVersion, status.HostRole, status.HostingMode, status.RemotePaused, status.ActiveShares)
		printGateway(out, status)
		return nil
	}

	rest := subArgs(args)
	switch subcmd {
	case "pair":
		return runDevicePair(ctx, rest, ioCtx)
	case "install":
		if len(rest) == 0 && ioCtx.interactive {
			return runDeviceInstallInteractive(ctx, ioCtx)
		}
		return runDeviceServiceInstall(ctx, rest, out)
	case "uninstall":
		return runDeviceServiceUninstall(ctx, rest, out)
	case "start":
		systemWide := len(args) > 1 && args[1] == "--system"
		if err := runSystemctl(ctx, systemWide, "start", "solomast-device.service"); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(out, "solomast-device service started.")
		return nil
	case "stop":
		systemWide := len(args) > 1 && args[1] == "--system"
		if err := runSystemctl(ctx, systemWide, "stop", "solomast-device.service"); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(out, "solomast-device service stopped.")
		return nil
	case "mode":
		if len(args) < 2 {
			if ioCtx.interactive {
				return runDeviceModeInteractive(ctx, ioCtx)
			}
			return errors.New("usage: solomast device mode <client_only|dev_channel|edge_node>")
		}
		return applyHostRole(ctx, hostagent.HostRole(args[1]), out)
	case "pause", "resume":
		paused := subcmd == "pause"
		cfg, err := readClientConnection()
		if err != nil {
			return err
		}
		cfg.RemotePaused = paused
		if err := writeClientConnection(cfg); err != nil {
			return err
		}
		if err := applyDeviceChange(ctx, "/v1/mode", map[string]any{"remotePaused": paused}); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(out, "Remote management paused=%v\n", paused)
		return nil
	case "unbind":
		cfg, err := readClientConnection()
		if err != nil {
			return err
		}
		cfg.HostRole = string(hostagent.HostRoleClientOnly)
		cfg.RemotePaused = true
		if err := writeClientConnection(cfg); err != nil {
			return err
		}
		if err := applyDeviceChange(ctx, "/v1/emergency/unbind", map[string]any{}); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(out, "Emergency unbind completed: local shares stopped and host reset to client_only.")
		return nil
	default:
		return errors.New("usage: solomast device [status|pair [--stdin]|mode <role>|install|uninstall|start|stop|pause|resume|unbind]")
	}
}

func runAgent(args []string, out io.Writer) error {
	if len(args) > 0 && args[0] == "sync" {
		flags := flag.NewFlagSet("agent sync", flag.ContinueOnError)
		withMcp := flags.Bool("mcp", false, "Also write SoloMast MCP config into detected agent config files")
		agentName := flags.String("agent", "all", "Target agent for MCP sync: codex, claude_code, gemini, cursor, or all")
		endpoint := flags.String("endpoint", "", "SoloMast MCP URL (defaults to <panelUrl>/mcp)")
		token := flags.String("token", "", "Agent bearer token (omit or use --use-env to reference SOLOMAST_AGENT_TOKEN)")
		useEnv := flags.Bool("use-env", false, "Reference SOLOMAST_AGENT_TOKEN environment variable instead of writing literal token")
		if err := flags.Parse(subArgs(args)); err != nil {
			return err
		}
		if err := syncAgentSkills(out); err != nil {
			return err
		}
		if *withMcp {
			return syncAgentMCP(*agentName, *endpoint, strings.TrimSpace(*token), *useEnv || strings.TrimSpace(*token) == "", out)
		}
		return nil
	}
	if len(args) == 0 || args[0] == "detect" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		targets := []struct {
			id        string
			path      string
			skillPath string
		}{
			{"codex", filepath.Join(home, ".codex", "config.toml"), filepath.Join(home, ".codex", "skills", "solomast", "SKILL.md")},
			{"claude_code", filepath.Join(home, ".claude.json"), filepath.Join(home, ".claude", "skills", "solomast", "SKILL.md")},
			{"gemini", filepath.Join(home, ".gemini", "settings.json"), filepath.Join(home, ".gemini", "config", "skills", "solomast", "SKILL.md")},
			{"antigravity", filepath.Join(home, ".gemini", "antigravity-cli"), filepath.Join(home, ".gemini", "antigravity-cli", "skills", "solomast", "SKILL.md")},
			{"cursor", filepath.Join(home, ".cursor", "mcp.json"), filepath.Join(home, ".cursor", "skills", "solomast", "SKILL.md")},
		}
		for _, target := range targets {
			_, cfgErr := os.Stat(target.path)
			cfgState := "not-found"
			if cfgErr == nil {
				cfgState = "config-present"
			}
			_, skillErr := os.Stat(target.skillPath)
			skillState := "skill-missing"
			if skillErr == nil {
				skillState = "skill-ready"
			}
			_, _ = fmt.Fprintf(out, "%-12s %-15s %-14s %s\n", target.id, cfgState, skillState, target.path)
		}
		return nil
	}
	return errors.New("usage: solomast agent [detect|sync]")
}
