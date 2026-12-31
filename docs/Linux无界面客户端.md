# SoloMast Linux 无界面客户端

面向**云服务器、家庭 Linux 主机、NAS、树莓派及 SSH 远程开发机**的纯 Go 无界面客户端。零图形界面依赖（无需 Electron / X11 / GTK）、零主面板数据库依赖，编译产物仅数 MB，内存占用极低。

---

## 1. 包含组件

- **`solomast`**：纯 Go 命令行客户端（登录与 TOFU 自签证书固定、项目目录自动认主、文档同步、配置拉取、本地临时预览、Agent Skill / MCP 一键同步、`systemd` 后台服务管理）。
- **`solomast-device`**：独立无特权 Go 后台服务（通过 `0600` 私有 Unix Socket 响应本地控制，支持开发机通道与边缘设备节点常驻，重启自动恢复 `~/.config/solomast/connection.json` 中的身份与安全开关）。
- **`install.sh` / `uninstall.sh`**：自动适配普通用户无特权安装（`~/.local/bin` + `systemd --user`）与系统级安装（`/usr/local/bin` + `/etc/systemd/system`）。

---

## 2. 构建双架构安装包（`linux/amd64` & `linux/arm64`）

```bash
bash deploy/linux-client/build.sh
```

构建脚本会使用 `CGO_ENABLED=0` 与 `-tags clientonly -trimpath -ldflags="-s -w"` 交叉编译并生成：
- `dist/linux-client/solomast-linux-client-<version>-linux-amd64.tar.gz`
- `dist/linux-client/solomast-linux-client-<version>-linux-arm64.tar.gz`
- `dist/linux-client/SHA256SUMS`

---

## 3. 在目标 Linux 上一键安装

解压后按机器用途选择对应安装方式：

### 3.1 仅作为终端开发机（默认纯客户端，不启后台节点）

```bash
./install.sh --panel https://panel.example.com
```

如主面板使用自签 HTTPS 证书，可先试连查看 SHA-256 指纹，确认无误后通过 `--fingerprint <SHA256>` 或 `--trust-self-signed` 固定指纹。

安装脚本会自动执行 `solomast agent sync`，为本机已安装的 **Codex / Claude Code / Gemini / Antigravity / Cursor** 自动软链官方 SoloMast Skill。

### 3.2 启用开发机通道（本地开发临时预览 + 共享开发库隧道，拒绝远程运维）

```bash
./install.sh --panel https://panel.example.com --role dev_channel
```

### 3.3 接入成为边缘设备节点（家庭 Linux / NAS / 服务器常驻）

```bash
# 普通用户级无特权受限托管（推荐）
./install.sh --panel https://panel.example.com --role edge_node --hosting restricted

# 或系统级开机自启（需 root）
sudo ./install.sh --system --panel https://panel.example.com --role edge_node --hosting restricted
```

---

## 4. 常用命令速查

```bash
# 查看主面板连接、本机身份、后台状态与当前目录绑定项目
solomast status

# 绑定当前代码目录到 SoloMast 项目（之后 CLI 与 Agent 自动认主，免填 projectId）
solomast link --project prj_...

# 给本机 Codex / Claude Code / Gemini / Cursor 一键同步官方 Skill 与 MCP 配置（自动备份原文件）
solomast agent sync --mcp --token sm_agt_...
# 或使用环境变量 SOLOMAST_AGENT_TOKEN（不落明文令牌）
solomast agent sync --mcp --use-env

# 为本机开发端口开启默认 2 小时自动过期的临时预览
solomast preview 5173 --ttl 2h
solomast preview ls
solomast preview stop <previewId>

# 同步当前 Git 仓库文档 / 拉取配置
solomast docs sync
solomast config pull --out ./release-config

# 本地管理与主面板离线应急控制（无需连上主面板即可生效）
solomast device status
solomast device pause
solomast device resume
solomast device unbind
```
