<p align="center">
  <img src="apps/desktop/resources/icons/app-icon.svg" width="84" height="84" alt="">
</p>

<h1 align="center">SoloMast</h1>

<p align="center"><strong>Switch machines or coding agents and pick up where you left off.</strong></p>

<div align="center">

[![Go](https://img.shields.io/badge/Go-1.26.3-00ADD8?logo=go&logoColor=white)](go.mod)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17-4169E1?logo=postgresql&logoColor=white)](compose.dev.yaml)
[![Agent MCP](https://img.shields.io/badge/Agent-MCP-24292F)](#try-a-project-handoff)
[![Linux](https://img.shields.io/badge/Linux-systemd-245B80?logo=linux&logoColor=white)](#deploy-to-a-server)

**English** · [简体中文](README.zh-CN.md)

[**Run locally**](#run-from-source) · [Try a project handoff](#try-a-project-handoff) · [Projects and operations](#projects-and-operations) · [Deploy to a server](#deploy-to-a-server) · [Documentation](#documentation)

</div>

SoloMast is a self-hosted workbench for independent developers and small teams. You work in Codex, Claude Code, or Cursor on your own machine. Your agent records requirements, work items, decisions, and handoffs in the project. In one place you can look up why a decision was made, check which version shipped, and see how the server is doing.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/handoff-dark.png">
  <img src=".github/assets/handoff.png" width="100%" alt="A photo app handoff showing the working branch, verified fixes, an open Safari bug, and steps to reproduce it">
</picture>

<p align="center"><sub>Sample photo app · A revoked share link no longer opens directly. Why does Safari still show thumbnails when you hit Back?</sub></p>

## Try a project handoff

You can try this with two sessions on one computer. [Start the panel](#run-from-source) and create a project. The screenshots use sample data for a photo app called 拾光相册. The steps below include the Chinese labels you’ll see in the interface.

**1. Connect your agent**

Go to Settings → Agent credentials → New credential (设置 → Agent 凭证 → 新建凭证). Choose your client, select Development access (开发协作), and grant access to this project only. Save the token when it appears. You’ll only see it once.

MCP is the interface your agent uses to read and update the project. Follow the MCP setup instructions (MCP 接入配置) to set `SOLOMAST_AGENT_TOKEN` on the machine running the client and add the configuration to that client. Keep the token out of chat and version control.

**2. Before you stop for the day, ask in your current session**

> In 拾光相册, a revoked share link shows an expired page when opened directly. But when I hit Back in Safari, the thumbnails reappear without a new image request. Log this bug in SoloMast, updating the existing work item if there is one. Write a handoff with the current branch and steps to reproduce it.

Check the steps your agent left under Memory and handoffs (记忆与交接). Then open Work items (工作项) to find the corresponding bug.

**3. Start a fresh session**

> Read the latest handoff and related work items for 拾光相册. Check my local branch, then investigate why Safari still shows thumbnails when I go back. Start with a test that reproduces the bug.

On another machine, sync the code with Git and issue a separate credential for the new client to connect to the same panel. **Git carries your code. The handoff carries your findings and next steps.**

## Projects and operations

<p align="center">
  <a href=".github/assets/work-items.png"><img src=".github/assets/work-items.png" width="48%" alt="The photo app’s work items grouped by status on a Kanban board"></a>
  <a href=".github/assets/host-monitor.png"><img src=".github/assets/host-monitor.png" width="48%" alt="Linux host charts for CPU, memory, swap, traffic, disk I/O, and load"></a>
</p>

<p align="center"><sub>The project board on the left and a test host on the right. Click either screenshot to enlarge it.</sub></p>

| Question                                  | Where to look                                                                                                                                                                            |
| ----------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| What’s left for this release?             | Check the work item hierarchy and compare progress with [iteration goals and milestones](docs/迭代与里程碑.md).                                                                          |
| What acceptance criteria did we agree on? | Search [project documents](docs/项目文档同步.md), compare revisions, and review decisions.                                                                                               |
| Which commit is running in production?    | [Environments and releases](docs/环境与发布.md) shows versions and outcomes reported by your agent after external deployments. This view does not deploy code.                           |
| Where do settings and passwords live?     | Manage [application configuration](docs/应用配置接入.md) separately from [passwords and service credentials](docs/保险库与服务连接.md).                                                  |
| How do I serve an app on my own domain?   | Install a service from the [app store](docs/应用商店与模板规范.md), then configure a reverse proxy, domains, and HTTPS certificates in [website management](docs/网站管理与运行环境.md). |
| What happened when the site slowed down?  | Compare load, memory, disk I/O, and traffic over the same time window, then inspect processes and ports on the host.                                                                     |

Project agents run on your computer. Manage their project access under Agent collaboration (Agent 协作) and their tokens under Agent credentials (Agent 凭证). Project access grants neither server login nor access to plaintext vault secrets. The global AI Center (AI 中心) manages SoloMast’s own agents.

## Run from source

Install Go 1.26.3, Node.js 22 or later, pnpm 10.33.3, and Docker Compose v2. Use Bash or Zsh for the following commands.

**Terminal 1** · Install dependencies, start PostgreSQL 17, and run the panel. The sample configuration uses a public development master key. Use it only for local testing and keep real passwords and service credentials out of this instance.

```bash
git clone https://github.com/codexiaoke/SoloMast.git
cd SoloMast
pnpm install --frozen-lockfile
docker compose -f compose.dev.yaml up -d --wait
set -a
source .env.example
set +a
go run ./cmd/solomast migrate up
go run ./cmd/panel
```

**Terminal 2** · Start the web workbench from the same repository root.

```bash
pnpm dev:web
```

Open [http://127.0.0.1:5188](http://127.0.0.1:5188) and create the first administrator. The web workbench forwards API and MCP requests to the local panel on port `8080`. To try the desktop client, run `pnpm dev:desktop`.

The development database, `solomast_dev`, listens on port `5439` and persists in a Docker volume. The test database, `solomast_test`, listens on port `5440` and loses its data when the container stops. [Self-hosted Git](docs/Git后端开发与运行.md) and managed devices require separate setup.

## Deploy to a server

On your development machine, install the dependencies above and build the package from the repository root. Docker Buildx compiles PostgreSQL 17 for the release. The target server does not need Docker.

```bash
bash deploy/linux/package.sh
```

Copy `dist/quick_start.sh` and the matching archive (`dist/solomast-linux-amd64.tar.gz` or `dist/solomast-linux-arm64.tar.gz`) from the same build to a Linux server with systemd 249 or newer. Panel installations require glibc 2.31 or newer. Run the installer as root in that directory.

```bash
bash quick_start.sh
```

Choose the panel with local host management, the panel alone, or a managed device only. The panel serves HTTPS on port `18080` by default. Restrict access to trusted sources, verify the self-signed certificate fingerprint against the installer output, and use the private setup link to create the first administrator.

[Installation and upgrades](docs/单机安装.md) · [Headless Linux client](docs/Linux无界面客户端.md) · [Client architecture](docs/客户端设计与架构.md)

## Documentation

The linked guides are in Chinese.

- **Product** · [Overview](docs/产品总览.md) · [Requirements](docs/PRD.md) · [Project management research](docs/项目管理调研.md)
- **Architecture** · [System and stack](docs/整体架构与技术栈.md) · [Go services](docs/Go服务架构设计.md) · [Git hosting requirements](docs/Git托管与协作需求.md) · [Git implementation](docs/Git技术架构与实现方案.md)
- **Development** · [Local environment](docs/开发环境与工程规范.md) · [Coding standards](docs/代码规范.md) · [Backend tasks](docs/后端开发任务拆分.md) · [Agent guidelines](AGENTS.md)
