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

安装后还需配对。主面板先启用[远程设备接入](./单机安装.md)，确认设备可以访问设备网关（默认端口 18443）。在「运维 → 服务器与设备 → 添加设备」生成十分钟内有效的一次性接入码，在安装客户端的同一用户下执行以下命令。

```bash
solomast device pair
solomast device status
```

按提示粘贴接入码并核对网关和托管范围。非交互环境使用 `solomast device pair --stdin` 从标准输入读取一个接入码，网关主机须与已配置的面板一致。不要把接入码写入命令行参数、服务单元或日志。安装服务后，本地进程运行和设备连上面板是两个状态。配对完成后，状态中应显示 `Gateway: connected`。

Linux 客户端在配置目录的 `device-state` 下独立保存设备身份。受限模式只允许在同级的 `device-files` 目录中操作文件，默认是 `~/.config/solomast/device-files`。设备通过心跳向面板上报受限文件区的绝对路径，供文件导航、复制路径和权限页展示。文件操作仍使用相对路径，由设备本地检查授权范围。旧版受管设备没有上报路径时，按原有的 `/srv/solomast` 显示。

切换到其他角色会关闭设备连接，切回边缘节点复用原身份。暂停后继续上报心跳，拒绝远程操作。紧急解绑后必须重新配对。用户级服务若需注销后继续运行，可用 `loginctl enable-linger "$USER"` 开启该用户的后台服务。使用 [Linux 系统安装器](./单机安装.md) 的受管设备沿用向导配对和 `/srv/solomast` 文件区。需要管理员文件管理、系统服务控制或联网 root 终端时，请使用系统安装器的「仅受管设备」模式并在本机明确授权。

用户级客户端不会授予 root 权限。`--hosting full` 在此模式下仅按普通账户权限操作。需要管理员文件管理、系统服务控制或联网 root 终端时，按[迁移说明](./单机安装.md#从已配对的用户级客户端迁移)切换为系统受管设备。

## 4. 交互式与非交互式双模式使用

`solomast` CLI 同时原生支持 **交互模式**（面向人工 SSH 终端）与 **非交互模式**（面向自动化脚本、CI、Ansible 与 AI Agent），按 TTY 与参数自动判断：

### 4.1 交互模式（人工操作推荐）

- 在真实终端（TTY）下直接运行 `solomast`（不带参数），打开**交互式主菜单**（实时展示连接状态、本机身份、后台守护进程与当前目录绑定，按编号选择操作）。
- 运行 `solomast init` 启动**四步初始化向导**：
  1. 输入主面板地址并实时探活（遇到自签 HTTPS 证书直接展示 SHA-256 指纹并交互确认 `y/N` 固定）；
  2. 选择本机身份模式（`client_only` / `dev_channel` / `edge_node`）；
  3. 一键同步官方 Skill，并可选交互写入 MCP 配置（支持引用 `SOLOMAST_AGENT_TOKEN` 环境变量或隐藏回显输入明文令牌）；
  4. Linux 上若启用了后台角色，可交互选择安装 `systemd --user` 或 `--system` 服务。
- 常用子命令省略必填参数或附加 `-i` / `--interactive` 也会进入交互引导：
  - `solomast login`、`solomast device mode`、`solomast device -i`、`solomast agent sync -i`、`solomast preview`、`solomast link`。

### 4.2 非交互模式（脚本 / CI / AI Agent）

传入 `--non-interactive`（或 `-y` / `--yes`），或在非 TTY 管道、`CI=true`、`SOLOMAST_NON_INTERACTIVE=1` 环境下，所有命令严格禁止阻塞等待输入，全部通过参数确定性执行：

```bash
# 一条命令完成非交互初始化（适合 Ansible / cloud-init / CI）
solomast init --non-interactive \
  --panel https://panel.example.com --trust-self-signed \
  --role dev_channel --sync-skill --sync-mcp --use-env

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
