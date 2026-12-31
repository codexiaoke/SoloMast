<p align="center">
  <img src="apps/desktop/resources/icons/app-icon.svg" width="84" height="84" alt="">
</p>

<h1 align="center">SoloMast</h1>

<p align="center"><strong>换台电脑，换个 Agent，接着上次的工作。</strong></p>

<div align="center">

[![Go](https://img.shields.io/badge/Go-1.26.3-00ADD8?logo=go&logoColor=white)](go.mod)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17-4169E1?logo=postgresql&logoColor=white)](compose.dev.yaml)
[![Agent MCP](https://img.shields.io/badge/Agent-MCP-24292F)](#试一次项目交接)
[![Linux](https://img.shields.io/badge/Linux-systemd-245B80?logo=linux&logoColor=white)](#部署到服务器)

[English](README.md) · **简体中文**

[**本地运行**](#从源码运行) · [试一次项目交接](#试一次项目交接) · [从项目到运维](#从项目到运维) · [部署到服务器](#部署到服务器) · [项目文档](#项目文档)

</div>

SoloMast 是为独立开发者和小团队设计的自托管工作台。你在电脑上用 Codex、Claude Code 或 Cursor 开发，Agent 把需求、工作项、决策和交接记录写回项目。在同一个面板里，你还能查到哪个版本上了线、部署在哪台服务器上，以及它现在运行得怎么样。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/handoff-dark.png">
  <img src=".github/assets/handoff.png" width="100%" alt="拾光相册的记忆与交接页，展示当前分支、已完成的修复、Safari 中尚未解决的问题和下一步复现方法">
</picture>

<p align="center"><sub>示例项目「拾光相册」 · 分享链接撤回后，直接访问已失效，为什么在 Safari 里点后退还能看到缩略图？</sub></p>

## 试一次项目交接

用一台电脑、两个会话就能试。先[启动面板](#从源码运行)，创建一个项目。下面以「拾光相册」为例，截图使用示例数据。

**1. 让 Agent 连上项目**

打开「设置 → Agent 凭证 → 新建凭证」，选择客户端和「开发协作」，只授权这个项目。令牌只显示一次，请及时保存。

MCP 是 Agent 读写项目的接口。按「MCP 接入配置」里的说明，在运行客户端的电脑上设置 `SOLOMAST_AGENT_TOKEN`，并将对应的配置添加到客户端。请勿把令牌发进对话或提交到仓库。

**2. 收工前，在原来的对话里说**

> 「拾光相册」的分享链接撤回后，直接打开会显示失效页，但在 Safari 里点后退还能看到缩略图，没发出新的图片请求。请在 SoloMast 里记录这个缺陷，已有工作项就更新它。再写一份交接，记下当前分支和复现步骤。

打开项目的「记忆与交接」，检查 Agent 留下的复现步骤。再打开「工作项」，就能看到对应的缺陷。

**3. 换一个会话，接着做**

> 先读「拾光相册」最近的交接和相关工作项，核对本地分支。接着查 Safari 后退时还能看到缩略图的问题，先补一条能复现它的测试。

换电脑时，先用 Git 同步代码，再给新客户端单独签发凭证，连接到同一个面板。**Git 同步代码，交接记录保留进度、判断和下一步。**

## 从项目到运维

<p align="center">
  <a href=".github/assets/work-items.png"><img src=".github/assets/work-items.png" width="48%" alt="拾光相册的工作项看板，按状态查看需求、任务和缺陷"></a>
  <a href=".github/assets/host-monitor.png"><img src=".github/assets/host-monitor.png" width="48%" alt="Linux 主机监控，显示处理器、内存、交换空间、网络、磁盘和系统负载趋势"></a>
</p>

<p align="center"><sub>左图为项目工作项看板，右图为测试主机的监控数据。点击图片可放大。</sub></p>

| 你想知道                     | 在哪里看                                                                                                                        |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| 这个版本还有什么没做完？     | 在工作项列表展开子任务，对照[迭代目标和里程碑](docs/迭代与里程碑.md)查看进度。                                                  |
| 当初怎么定的验收标准？       | 在[文档与需求](docs/项目文档同步.md)里搜索原文，对比版本，查看评审结论。                                                        |
| 线上跑的是哪次提交？         | 在[环境与发布](docs/环境与发布.md)查看 Agent 回报的版本和发布结果。这里记录外部发布，不会触发部署。                             |
| 配置和密码放在哪里？         | 在[配置中心](docs/应用配置接入.md)管理应用配置，在[密钥管理与服务连接](docs/保险库与服务连接.md)管理密码和服务授权。            |
| 怎么把服务放到自己的域名下？ | 从[应用商店](docs/应用商店与模板规范.md)安装服务，在[网站管理](docs/网站管理与运行环境.md)配置反向代理、多个域名和 HTTPS 证书。 |
| 网站变慢时主机发生了什么？   | 在主机监控里对照同一时段的负载、内存、磁盘读写和网络流量，再到「服务器与设备」检查进程和端口。                                  |

项目里的 Agent 运行在你自己的电脑上。「项目 → Agent 协作」管理它对当前项目的权限，「设置 → Agent 凭证」管理令牌。项目授权不会授予服务器登录权限或保险库明文读取权限。全局「AI 中心」管理的是 SoloMast 自己运行的 Agent。

## 从源码运行

准备 Go 1.26.3、Node.js 22 或更高版本、pnpm 10.33.3 和 Docker Compose v2。以下命令适用于 Bash 或 Zsh。

**终端一** · 安装依赖，启动 PostgreSQL 17 和面板。示例配置中的主密钥是公开的，仅供本机试用，请勿存放真实密码或服务凭证。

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

**终端二** · 在同一仓库根目录启动 Web 工作台。

```bash
pnpm dev:web
```

打开 [http://127.0.0.1:5188](http://127.0.0.1:5188)，首次访问时创建管理员。Web 工作台会把 API 和 MCP 请求转发到本机面板的 `8080` 端口。也可以用 `pnpm dev:desktop` 启动桌面端。

开发库 `solomast_dev` 使用端口 `5439`，数据保存在 Docker 卷中。测试库 `solomast_test` 使用端口 `5440`，容器停止后数据会清空。[自托管 Git 服务](docs/Git后端开发与运行.md)和受管设备需要单独配置。

## 部署到服务器

在装好上述依赖的开发机上，从仓库根目录构建含 Web 工作台的安装包。

```bash
bash deploy/linux/package.sh
```

构建机使用 Docker Buildx 编译 PostgreSQL 17，目标机无需 Docker。将同一次构建的 `dist/quick_start.sh` 和对应架构的 `dist/solomast-linux-amd64.tar.gz` 或 `dist/solomast-linux-arm64.tar.gz` 放到 Linux 服务器上。需要 systemd 249 或更高版本，面板还需要 glibc 2.31 或更高版本。两个文件要在同一目录。进入该目录，以 root 身份启动安装程序。

```bash
bash quick_start.sh
```

按提示选择「主面板 + 管理本机」「仅主面板」或「仅受管设备」。安装面板后，默认通过 HTTPS 端口 `18080` 访问。只向可信来源开放端口，核对终端显示的自签名证书指纹，再用专属初始化链接创建管理员。

[安装与升级](docs/单机安装.md) · [Linux 无界面客户端](docs/Linux无界面客户端.md) · [客户端架构](docs/客户端设计与架构.md)

## 项目文档

- **产品**　[产品总览](docs/产品总览.md) · [需求大纲](docs/PRD.md) · [项目管理调研](docs/项目管理调研.md)
- **架构**　[整体架构与技术栈](docs/整体架构与技术栈.md) · [Go 服务设计](docs/Go服务架构设计.md) · [Git 托管需求](docs/Git托管与协作需求.md) · [Git 实现方案](docs/Git技术架构与实现方案.md)
- **开发**　[开发环境与工程规范](docs/开发环境与工程规范.md) · [代码规范](docs/代码规范.md) · [后端任务拆分](docs/后端开发任务拆分.md) · [Agent 协作规则](AGENTS.md)
