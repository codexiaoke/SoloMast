package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"solomast/internal/hostagent"
	"solomast/internal/platform/id"
)

var errInteractiveCanceled = errors.New("canceled by user")

type cliIO struct {
	in          io.Reader
	out         io.Writer
	errOut      io.Writer
	interactive bool
	reader      *bufio.Reader
}

type selectOption struct {
	value string
	label string
	desc  string
}

func defaultCLIIO(forceInteractive, forceNonInteractive bool) *cliIO {
	interactive := detectInteractiveTTY(os.Stdin, os.Stdout)
	if envDisablesInteractive() || forceNonInteractive {
		interactive = false
	} else if forceInteractive {
		interactive = true
	}
	return newCLIIO(os.Stdin, os.Stdout, os.Stderr, interactive)
}

func newCLIIO(in io.Reader, out, errOut io.Writer, interactive bool) *cliIO {
	if in == nil {
		in = strings.NewReader("")
	}
	if out == nil {
		out = io.Discard
	}
	if errOut == nil {
		errOut = out
	}
	return &cliIO{
		in:          in,
		out:         out,
		errOut:      errOut,
		interactive: interactive,
		reader:      bufio.NewReader(in),
	}
}

func detectInteractiveTTY(in, out *os.File) bool {
	if in == nil || out == nil {
		return false
	}
	inInfo, err := in.Stat()
	if err != nil || (inInfo.Mode()&os.ModeCharDevice) == 0 {
		return false
	}
	outInfo, err := out.Stat()
	if err != nil || (outInfo.Mode()&os.ModeCharDevice) == 0 {
		return false
	}
	return true
}

func envDisablesInteractive() bool {
	for _, key := range []string{"SOLOMAST_NON_INTERACTIVE", "CI"} {
		val := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if val == "1" || val == "true" || val == "yes" {
			return true
		}
	}
	return false
}

func readLineTrimmed(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	trimmed := strings.TrimSpace(line)
	if errors.Is(err, io.EOF) && trimmed == "" {
		return "", io.EOF
	}
	return trimmed, nil
}

func (c *cliIO) promptLine(label, defaultVal string) (string, error) {
	if !c.interactive {
		return "", errors.New("interactive input is disabled in non-interactive mode")
	}
	if defaultVal != "" {
		_, _ = fmt.Fprintf(c.out, "%s [%s]: ", label, defaultVal)
	} else {
		_, _ = fmt.Fprintf(c.out, "%s: ", label)
	}
	val, err := readLineTrimmed(c.reader)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return "", errInteractiveCanceled
		}
		return "", err
	}
	if val == "" {
		return defaultVal, nil
	}
	return val, nil
}

func (c *cliIO) promptSecret(label string) (string, error) {
	if !c.interactive {
		return "", errors.New("interactive input is disabled in non-interactive mode")
	}
	_, _ = fmt.Fprintf(c.out, "%s: ", label)
	val, err := readSecretFromTerminal(c.in, c.reader, c.out)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return "", errInteractiveCanceled
		}
		return "", err
	}
	return val, nil
}

func (c *cliIO) promptConfirm(label string, defaultYes bool) (bool, error) {
	if !c.interactive {
		return false, errors.New("interactive confirmation is disabled in non-interactive mode")
	}
	hint := "y/N"
	if defaultYes {
		hint = "Y/n"
	}
	for {
		_, _ = fmt.Fprintf(c.out, "%s [%s]: ", label, hint)
		val, err := readLineTrimmed(c.reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return false, errInteractiveCanceled
			}
			return false, err
		}
		switch strings.ToLower(val) {
		case "":
			return defaultYes, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		default:
			_, _ = fmt.Fprintln(c.out, "请输入 y 或 n。")
		}
	}
}

func (c *cliIO) promptSelect(title string, options []selectOption, defaultIdx int) (string, error) {
	if !c.interactive {
		return "", errors.New("interactive selection is disabled in non-interactive mode")
	}
	if len(options) == 0 {
		return "", errors.New("no options available")
	}
	if defaultIdx < 0 || defaultIdx >= len(options) {
		defaultIdx = 0
	}
	defaultOption := options[0]
	if defaultIdx > 0 && defaultIdx < len(options) {
		defaultOption = options[defaultIdx]
	}
	_, _ = fmt.Fprintf(c.out, "\n%s\n", title)
	for i, opt := range options {
		marker := " "
		if i == defaultIdx {
			marker = "*"
		}
		if opt.desc != "" {
			_, _ = fmt.Fprintf(c.out, "  %s %d) %s — %s\n", marker, i+1, opt.label, opt.desc)
		} else {
			_, _ = fmt.Fprintf(c.out, "  %s %d) %s\n", marker, i+1, opt.label)
		}
	}
	for {
		_, _ = fmt.Fprintf(c.out, "请选择编号 [默认 %d]: ", defaultIdx+1)
		raw, err := readLineTrimmed(c.reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return "", errInteractiveCanceled
			}
			return "", err
		}
		if raw == "" {
			return defaultOption.value, nil
		}
		for _, opt := range options {
			if strings.EqualFold(raw, opt.value) {
				return opt.value, nil
			}
		}
		idx, convErr := strconv.Atoi(raw)
		if convErr == nil && idx >= 1 && idx <= len(options) {
			return options[idx-1].value, nil
		}
		_, _ = fmt.Fprintf(c.out, "无效输入，请输入 1-%d。\n", len(options))
	}
}

// extractGlobalModeFlags strips global --interactive/-i and --non-interactive/-y/--yes
// flags anywhere in args so both `solomast --non-interactive login ...` and
// `solomast login --non-interactive ...` work consistently.
func extractGlobalModeFlags(args []string) (cleaned []string, forceInteractive bool, forceNonInteractive bool) {
	cleaned = make([]string, 0, len(args))
	for _, arg := range args {
		switch arg {
		case "-i", "--interactive":
			forceInteractive = true
		case "--non-interactive", "-y", "--yes":
			forceNonInteractive = true
		default:
			cleaned = append(cleaned, arg)
		}
	}
	return cleaned, forceInteractive, forceNonInteractive
}

func runInteractiveMenu(ctx context.Context, ioCtx *cliIO) error {
	for {
		_, _ = fmt.Fprintf(ioCtx.out, "\nSoloMast CLI (%s) — 交互模式\n", version)
		_, _ = fmt.Fprintln(ioCtx.out, "────────────────────────────────────────")
		_ = runStatus(ctx, ioCtx.out)
		_, _ = fmt.Fprintln(ioCtx.out, "────────────────────────────────────────")

		choice, err := ioCtx.promptSelect("请选择要执行的操作：", []selectOption{
			{value: "init", label: "首次配置向导 (init)", desc: "连接主面板、选择身份、同步 Agent Skill/MCP"},
			{value: "login", label: "连接 / 切换主面板 (login)", desc: "支持局域网 HTTP 与自签 HTTPS TOFU 确认"},
			{value: "role", label: "切换本机身份模式 (device mode)", desc: "纯客户端 / 开发机通道 / 边缘节点"},
			{value: "agent", label: "同步 Agent Skill 与 MCP (agent sync)", desc: "自动配置 Codex / Claude Code / Gemini / Cursor"},
			{value: "preview", label: "管理本机开发预览 (preview)", desc: "开启、查看或停止临时预览端口"},
			{value: "link", label: "绑定当前目录到项目 (link)", desc: "让 CLI 与 Agent 自动识别所属项目"},
			{value: "device", label: "后台守护进程管理 (device)", desc: "安装/启停 systemd 服务、暂停或应急解绑"},
			{value: "quit", label: "退出", desc: "返回终端"},
		}, 0)
		if err != nil {
			if errors.Is(err, errInteractiveCanceled) {
				_, _ = fmt.Fprintln(ioCtx.out, "\n已退出 SoloMast 交互模式。")
				return nil
			}
			return err
		}

		var actionErr error
		switch choice {
		case "init":
			actionErr = runInit(ctx, nil, ioCtx)
		case "login":
			actionErr = runLoginWithIO(ctx, nil, ioCtx)
		case "role":
			actionErr = runDeviceModeInteractive(ctx, ioCtx)
		case "agent":
			actionErr = runAgentSyncInteractive(ioCtx)
		case "preview":
			actionErr = runPreviewInteractive(ctx, ioCtx)
		case "link":
			actionErr = runLinkInteractive(ioCtx)
		case "device":
			actionErr = runDeviceMenuInteractive(ctx, ioCtx)
		case "quit":
			_, _ = fmt.Fprintln(ioCtx.out, "已退出 SoloMast。")
			return nil
		}

		if actionErr != nil {
			if errors.Is(actionErr, errInteractiveCanceled) {
				_, _ = fmt.Fprintln(ioCtx.out, "已取消当前操作。")
				continue
			}
			_, _ = fmt.Fprintf(ioCtx.errOut, "操作未完成: %v\n", actionErr)
		}
	}
}

func runInit(ctx context.Context, args []string, ioCtx *cliIO) error {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(ioCtx.errOut)
	panel := flags.String("panel", "", "SoloMast panel URL (http:// or https://)")
	fingerprint := flags.String("fingerprint", "", "Trusted SHA-256 TLS fingerprint for a self-signed panel")
	trustSelfSigned := flags.Bool("trust-self-signed", false, "Accept and pin self-signed TLS fingerprint (TOFU)")
	skipProbe := flags.Bool("skip-probe", false, "Save panel URL without probing reachability")
	roleFlag := flags.String("role", "", "Host role: client_only, dev_channel, or edge_node")
	hostingFlag := flags.String("hosting", string(hostagent.HostingModeRestricted), "Hosting mode for edge_node: restricted or full")
	syncSkill := flags.Bool("sync-skill", true, "Sync official SoloMast Skill to detected agents")
	syncMCP := flags.Bool("sync-mcp", false, "Also write SoloMast MCP config to detected agents")
	agentName := flags.String("agent", "all", "Target agent for MCP sync: all, codex, claude_code, gemini, cursor")
	endpoint := flags.String("endpoint", "", "SoloMast MCP URL (defaults to <panelUrl>/mcp)")
	token := flags.String("token", "", "Agent bearer token (omit or use --use-env for SOLOMAST_AGENT_TOKEN)")
	useEnv := flags.Bool("use-env", false, "Reference SOLOMAST_AGENT_TOKEN instead of writing literal token")
	installService := flags.Bool("install-service", false, "Install Linux systemd unit for solomast-device")
	systemWide := flags.Bool("system", false, "Install system-wide systemd unit (requires root)")
	noStart := flags.Bool("no-start", false, "Write systemd unit without starting it")
	if err := flags.Parse(args); err != nil {
		return err
	}

	if !ioCtx.interactive {
		return runInitNonInteractive(ctx, initNonInteractiveOpts{
			panel:           strings.TrimSpace(*panel),
			fingerprint:     strings.TrimSpace(*fingerprint),
			trustSelfSigned: *trustSelfSigned,
			skipProbe:       *skipProbe,
			role:            strings.TrimSpace(*roleFlag),
			hosting:         strings.TrimSpace(*hostingFlag),
			syncSkill:       *syncSkill,
			syncMCP:         *syncMCP,
			agent:           strings.TrimSpace(*agentName),
			endpoint:        strings.TrimSpace(*endpoint),
			token:           strings.TrimSpace(*token),
			useEnv:          *useEnv,
			installService:  *installService,
			systemWide:      *systemWide,
			noStart:         *noStart,
		}, ioCtx)
	}

	_, _ = fmt.Fprintln(ioCtx.out, "\n=== SoloMast 客户端初始化向导 ===")

	// Step 1: Primary panel connection & TOFU confirmation.
	_, _ = fmt.Fprintln(ioCtx.out, "\n[1/4] 连接 SoloMast 主面板")
	loginArgs := make([]string, 0, 6)
	if p := strings.TrimSpace(*panel); p != "" {
		loginArgs = append(loginArgs, "--panel", p)
	}
	if fp := strings.TrimSpace(*fingerprint); fp != "" {
		loginArgs = append(loginArgs, "--fingerprint", fp)
	}
	if *trustSelfSigned {
		loginArgs = append(loginArgs, "--trust-self-signed")
	}
	if *skipProbe {
		loginArgs = append(loginArgs, "--skip-probe")
	}
	if err := runLoginWithIO(ctx, loginArgs, ioCtx); err != nil {
		return err
	}

	// Step 2: Select host role.
	_, _ = fmt.Fprintln(ioCtx.out, "\n[2/4] 选择本机身份模式")
	selectedRole := strings.TrimSpace(*roleFlag)
	if selectedRole == "" {
		var err error
		selectedRole, err = promptHostRole(ioCtx)
		if err != nil {
			return err
		}
	}
	if err := applyHostRole(ctx, hostagent.HostRole(selectedRole), ioCtx.out); err != nil {
		return err
	}

	selectedHosting := strings.TrimSpace(*hostingFlag)
	if selectedRole == string(hostagent.HostRoleEdgeNode) {
		var err error
		selectedHosting, err = ioCtx.promptSelect("边缘节点托管权限：", []selectOption{
			{value: string(hostagent.HostingModeRestricted), label: "受限托管 (restricted)", desc: "推荐：仅允许安全受限的本机能力"},
			{value: string(hostagent.HostingModeFull), label: "完整托管 (full)", desc: "允许完整边缘运维操作"},
		}, 0)
		if err != nil {
			return err
		}
	}

	// Step 3: Agent Skill & optional MCP config.
	_, _ = fmt.Fprintln(ioCtx.out, "\n[3/4] 配置本机 AI Agent（Codex / Claude Code / Gemini / Cursor）")
	wantSkill, err := ioCtx.promptConfirm("同步官方 SoloMast Skill 并自动软链到已安装的 Agent？", true)
	if err != nil {
		return err
	}
	if wantSkill {
		if err := syncAgentSkills(ioCtx.out); err != nil {
			return err
		}
	}
	wantMCP, err := ioCtx.promptConfirm("是否同时自动写入 SoloMast MCP 配置（自动备份旧文件）？", *syncMCP)
	if err != nil {
		return err
	}
	if wantMCP {
		if err := promptAndSyncAgentMCP(ioCtx); err != nil {
			return err
		}
	}

	// Step 4: Optional Linux systemd service install when running a background role.
	_, _ = fmt.Fprintln(ioCtx.out, "\n[4/4] 后台守护进程设置")
	if runtime.GOOS == "linux" && selectedRole != string(hostagent.HostRoleClientOnly) {
		wantSvc, err := ioCtx.promptConfirm("是否在当前 Linux 主机安装并启用 solomast-device systemd 服务？", true)
		if err != nil {
			return err
		}
		if wantSvc {
			scope, err := ioCtx.promptSelect("选择 systemd 服务安装范围：", []selectOption{
				{value: "user", label: "用户级服务 (systemd --user)", desc: "推荐：无需 root 权限"},
				{value: "system", label: "系统级服务 (/etc/systemd/system)", desc: "开机自启，需 root 权限"},
			}, 0)
			if err != nil {
				return err
			}
			svcArgs := []string{"--role", selectedRole, "--hosting", selectedHosting}
			if scope == "system" {
				svcArgs = append(svcArgs, "--system")
			}
			if *noStart {
				svcArgs = append(svcArgs, "--no-start")
			}
			if err := runDeviceServiceInstall(ctx, svcArgs, ioCtx.out); err != nil {
				return err
			}
		}
	} else {
		_, _ = fmt.Fprintln(ioCtx.out, "当前模式或系统无需安装 Linux systemd 服务，已跳过。")
	}

	_, _ = fmt.Fprintln(ioCtx.out, "\n✓ SoloMast 初始化完成！当前状态：")
	return runStatus(ctx, ioCtx.out)
}

type initNonInteractiveOpts struct {
	panel           string
	fingerprint     string
	trustSelfSigned bool
	skipProbe       bool
	role            string
	hosting         string
	syncSkill       bool
	syncMCP         bool
	agent           string
	endpoint        string
	token           string
	useEnv          bool
	installService  bool
	systemWide      bool
	noStart         bool
}

func runInitNonInteractive(ctx context.Context, opts initNonInteractiveOpts, ioCtx *cliIO) error {
	if opts.panel == "" {
		return errors.New("non-interactive init requires --panel <http(s)://panel-url>")
	}
	loginArgs := []string{"--panel", opts.panel}
	if opts.fingerprint != "" {
		loginArgs = append(loginArgs, "--fingerprint", opts.fingerprint)
	}
	if opts.trustSelfSigned {
		loginArgs = append(loginArgs, "--trust-self-signed")
	}
	if opts.skipProbe {
		loginArgs = append(loginArgs, "--skip-probe")
	}
	if err := runLoginWithIO(ctx, loginArgs, ioCtx); err != nil {
		return err
	}

	role := opts.role
	if role == "" {
		role = string(hostagent.HostRoleClientOnly)
	}
	if err := applyHostRole(ctx, hostagent.HostRole(role), ioCtx.out); err != nil {
		return err
	}

	if opts.syncSkill {
		if err := syncAgentSkills(ioCtx.out); err != nil {
			return err
		}
	}
	if opts.syncMCP {
		useEnv := opts.useEnv || opts.token == ""
		if err := syncAgentMCP(opts.agent, opts.endpoint, opts.token, useEnv, ioCtx.out); err != nil {
			return err
		}
	}
	if opts.installService && role != string(hostagent.HostRoleClientOnly) {
		svcArgs := []string{"--role", role, "--hosting", opts.hosting}
		if opts.systemWide {
			svcArgs = append(svcArgs, "--system")
		}
		if opts.noStart {
			svcArgs = append(svcArgs, "--no-start")
		}
		if err := runDeviceServiceInstall(ctx, svcArgs, ioCtx.out); err != nil {
			return err
		}
	}
	return nil
}

func promptHostRole(ioCtx *cliIO) (string, error) {
	cfg, _ := readClientConnection()
	defaultIdx := 0
	switch cfg.HostRole {
	case string(hostagent.HostRoleDevChannel):
		defaultIdx = 1
	case string(hostagent.HostRoleEdgeNode):
		defaultIdx = 2
	}
	return ioCtx.promptSelect("选择本机在 SoloMast 中的身份模式：", []selectOption{
		{value: string(hostagent.HostRoleClientOnly), label: "纯客户端 (client_only)", desc: "仅连接主面板与本机工具，不启后台服务"},
		{value: string(hostagent.HostRoleDevChannel), label: "开发机通道 (dev_channel)", desc: "支持本机临时预览与共享开发库隧道，拒绝远程运维"},
		{value: string(hostagent.HostRoleEdgeNode), label: "边缘节点 (edge_node)", desc: "作为受管边缘设备接入主面板"},
	}, defaultIdx)
}

func applyHostRole(ctx context.Context, role hostagent.HostRole, out io.Writer) error {
	if role != hostagent.HostRoleClientOnly && role != hostagent.HostRoleDevChannel && role != hostagent.HostRoleEdgeNode {
		return errors.New("role must be client_only, dev_channel, or edge_node")
	}
	cfg, err := readClientConnection()
	if err != nil {
		return err
	}
	cfg.HostRole = string(role)
	if err := writeClientConnection(cfg); err != nil {
		return err
	}
	if err := applyDeviceChange(ctx, "/v1/mode", map[string]any{
		"role":     role,
		"panelUrl": cfg.PanelURL,
	}); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "Local host role updated to %s\n", role)
	return nil
}

func runDeviceModeInteractive(ctx context.Context, ioCtx *cliIO) error {
	role, err := promptHostRole(ioCtx)
	if err != nil {
		return err
	}
	return applyHostRole(ctx, hostagent.HostRole(role), ioCtx.out)
}

func runLinkInteractive(ioCtx *cliIO) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	dir, err := ioCtx.promptLine("要绑定的本地目录", cwd)
	if err != nil {
		return err
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}

	var projID string
	for {
		projID, err = ioCtx.promptLine("SoloMast 项目 ID (例如 prj_...)", "")
		if err != nil {
			return err
		}
		if _, parseErr := id.ParseProject(projID); parseErr == nil {
			break
		}
		_, _ = fmt.Fprintln(ioCtx.out, "项目 ID 格式无效，必须以 prj_ 开头。")
	}

	name, err := ioCtx.promptLine("项目显示名称", filepath.Base(absDir))
	if err != nil {
		return err
	}
	return runLink([]string{"--project", projID, "--name", name, "--dir", absDir}, ioCtx.out)
}

func runAgentSyncInteractive(ioCtx *cliIO) error {
	_, _ = fmt.Fprintln(ioCtx.out, "\n当前本机 Agent 检测结果：")
	_ = runAgent([]string{"detect"}, ioCtx.out)

	mode, err := ioCtx.promptSelect("请选择 Agent 同步范围：", []selectOption{
		{value: "skill", label: "仅同步官方 SoloMast Skill", desc: "自动软链到所有已检测 Agent，不修改 MCP 配置"},
		{value: "mcp", label: "同步 Skill + 写入 SoloMast MCP 配置", desc: "自动备份原配置文件后写入 MCP"},
	}, 0)
	if err != nil {
		return err
	}
	if err := syncAgentSkills(ioCtx.out); err != nil {
		return err
	}
	if mode == "mcp" {
		return promptAndSyncAgentMCP(ioCtx)
	}
	return nil
}

func promptAndSyncAgentMCP(ioCtx *cliIO) error {
	agentTarget, err := ioCtx.promptSelect("选择要写入 MCP 的 Agent：", []selectOption{
		{value: "all", label: "全部已检测 Agent (all)", desc: "Codex / Claude Code / Gemini / Cursor"},
		{value: "codex", label: "Codex", desc: "~/.codex/config.toml"},
		{value: "claude_code", label: "Claude Code", desc: "~/.claude.json"},
		{value: "gemini", label: "Gemini", desc: "~/.gemini/settings.json"},
		{value: "cursor", label: "Cursor", desc: "~/.cursor/mcp.json"},
	}, 0)
	if err != nil {
		return err
	}

	cfg, _ := readClientConnection()
	defaultEndpoint := ""
	if cfg.PanelURL != "" {
		defaultEndpoint = strings.TrimRight(cfg.PanelURL, "/") + "/mcp"
	}
	endpoint, err := ioCtx.promptLine("SoloMast MCP 地址", defaultEndpoint)
	if err != nil {
		return err
	}

	credMode, err := ioCtx.promptSelect("选择 MCP 凭证写入方式：", []selectOption{
		{value: "env", label: "环境变量引用 (推荐)", desc: "引用 SOLOMAST_AGENT_TOKEN，配置文件不落明文"},
		{value: "token", label: "直接写入 Agent Token", desc: "从面板「设置 -> Agent 凭证」复制的 sm_agt_... 令牌"},
	}, 0)
	if err != nil {
		return err
	}
	if credMode == "env" {
		return syncAgentMCP(agentTarget, endpoint, "", true, ioCtx.out)
	}
	token, err := ioCtx.promptSecret("输入 Agent Token（输入时隐藏回显）")
	if err != nil {
		return err
	}
	if token == "" {
		return errors.New("agent token cannot be empty")
	}
	return syncAgentMCP(agentTarget, endpoint, token, false, ioCtx.out)
}

func runPreviewInteractive(ctx context.Context, ioCtx *cliIO) error {
	var status hostagent.LocalControlStatus
	code, err := callLocalDaemon(ctx, http.MethodGet, "/v1/status", nil, &status)
	if err != nil || code != http.StatusOK {
		return errors.New("本地 solomast-device 守护进程未运行，请先切换为 dev_channel 并启动守护进程")
	}

	var active []hostagent.LocalShare
	for _, share := range status.Shares {
		if share.Kind == "preview" {
			active = append(active, share)
		}
	}
	if len(active) > 0 {
		_, _ = fmt.Fprintln(ioCtx.out, "\n当前运行中的本机预览：")
		for _, s := range active {
			pub := "(local-only)"
			if s.PublicURL != nil {
				pub = *s.PublicURL
			}
			_, _ = fmt.Fprintf(ioCtx.out, "  - %s  %s  %s  %s\n", s.ID, s.Label, s.LocalTarget, pub)
		}
	} else {
		_, _ = fmt.Fprintln(ioCtx.out, "\n当前没有运行中的本机预览。")
	}

	options := []selectOption{
		{value: "create", label: "开启新的本机端口预览", desc: "指定本机端口、名称和过期时长"},
	}
	if len(active) > 0 {
		options = append(options, selectOption{value: "stop", label: "停止已有预览", desc: "从列表选择要关闭的预览"})
	}
	options = append(options, selectOption{value: "back", label: "返回", desc: ""})

	action, err := ioCtx.promptSelect("本机预览操作：", options, 0)
	if err != nil || action == "back" {
		return err
	}
	if action == "stop" {
		stopOpts := make([]selectOption, 0, len(active))
		for _, s := range active {
			stopOpts = append(stopOpts, selectOption{
				value: s.ID,
				label: fmt.Sprintf("%s (%s)", s.Label, s.LocalTarget),
				desc:  s.ID,
			})
		}
		targetID, err := ioCtx.promptSelect("选择要停止的预览：", stopOpts, 0)
		if err != nil {
			return err
		}
		return runPreview(ctx, []string{"stop", targetID}, ioCtx.out)
	}

	portStr, err := ioCtx.promptLine("本机开发端口 (例如 5173)", "5173")
	if err != nil {
		return err
	}
	label, err := ioCtx.promptLine("预览名称 (可选)", "")
	if err != nil {
		return err
	}
	ttl, err := ioCtx.promptLine("有效期 (例如 2h / 30m)", "2h")
	if err != nil {
		return err
	}
	args := []string{portStr, "--ttl", ttl}
	if label != "" {
		args = append(args, "--label", label)
	}
	return runPreview(ctx, args, ioCtx.out)
}

func runDeviceMenuInteractive(ctx context.Context, ioCtx *cliIO) error {
	_ = runDeviceWithIO(ctx, []string{"status"}, ioCtx)
	options := []selectOption{
		{value: "mode", label: "切换本机身份模式 (mode)", desc: "client_only / dev_channel / edge_node"},
		{value: "pause", label: "暂停远程运维 (pause)", desc: "立即阻止云端远程运维指令"},
		{value: "resume", label: "恢复远程运维 (resume)", desc: "恢复云端远程管理"},
	}
	if runtime.GOOS == "linux" {
		options = append(options,
			selectOption{value: "pair", label: "配对边缘节点 (pair)", desc: "使用主面板生成的一次性接入码"},
			selectOption{value: "install", label: "安装 Linux systemd 服务 (install)", desc: "生成并启用 solomast-device.service"},
			selectOption{value: "start", label: "启动 systemd 服务 (start)", desc: ""},
			selectOption{value: "stop", label: "停止 systemd 服务 (stop)", desc: ""},
			selectOption{value: "uninstall", label: "卸载 systemd 服务 (uninstall)", desc: ""},
		)
	}
	options = append(options,
		selectOption{value: "unbind", label: "紧急解绑本机 (unbind)", desc: "停止全部共享并重置为 client_only"},
		selectOption{value: "back", label: "返回", desc: ""},
	)

	choice, err := ioCtx.promptSelect("后台守护进程操作：", options, 0)
	if err != nil || choice == "back" {
		return err
	}
	switch choice {
	case "mode":
		return runDeviceModeInteractive(ctx, ioCtx)
	case "install":
		return runDeviceInstallInteractive(ctx, ioCtx)
	case "unbind":
		ok, err := ioCtx.promptConfirm("确认执行紧急解绑？将立即停止所有共享并重置为纯客户端", false)
		if err != nil || !ok {
			return err
		}
		return runDeviceWithIO(ctx, []string{"unbind"}, ioCtx)
	default:
		return runDeviceWithIO(ctx, []string{choice}, ioCtx)
	}
}

func runDeviceInstallInteractive(ctx context.Context, ioCtx *cliIO) error {
	role, err := ioCtx.promptSelect("选择守护进程运行身份：", []selectOption{
		{value: string(hostagent.HostRoleDevChannel), label: "开发机通道 (dev_channel)", desc: "仅本机临时预览与共享开发库隧道"},
		{value: string(hostagent.HostRoleEdgeNode), label: "边缘节点 (edge_node)", desc: "作为受管设备接入主面板"},
	}, 0)
	if err != nil {
		return err
	}
	hosting := string(hostagent.HostingModeRestricted)
	if role == string(hostagent.HostRoleEdgeNode) {
		hosting, err = ioCtx.promptSelect("边缘节点托管级别：", []selectOption{
			{value: string(hostagent.HostingModeRestricted), label: "受限托管 (restricted)", desc: "推荐"},
			{value: string(hostagent.HostingModeFull), label: "完整托管 (full)", desc: ""},
		}, 0)
		if err != nil {
			return err
		}
	}
	scope, err := ioCtx.promptSelect("安装范围：", []selectOption{
		{value: "user", label: "用户级 systemd --user", desc: "无需 root"},
		{value: "system", label: "系统级 /etc/systemd/system", desc: "需 root"},
	}, 0)
	if err != nil {
		return err
	}
	startNow, err := ioCtx.promptConfirm("安装后立即启动并设为开机自启？", true)
	if err != nil {
		return err
	}
	args := []string{"--role", role, "--hosting", hosting}
	if scope == "system" {
		args = append(args, "--system")
	}
	if !startNow {
		args = append(args, "--no-start")
	}
	return runDeviceServiceInstall(ctx, args, ioCtx.out)
}
