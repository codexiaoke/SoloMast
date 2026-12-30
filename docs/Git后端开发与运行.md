# SoloMast Git 后端开发与运行

本工作区按 Git 方案第一阶段先交付独立托管进程和私有收发。商店通过已安装的固定 systemd 用户单元控制进程，面板经本机 Unix 套接字创建仓库和读取引用。只重启面板不会终止托管进程。无需 Gitea 或 Docker。

本阶段使用仓库所有者授权和限定到仓库的访问令牌或 SSH 密钥，尚不推断项目成员权限。短操作同步完成，建仓先登记再由托管服务创建裸仓库，失败重试沿用原编号。未引入异步任务或新的队列。公开仅开放匿名读取，写入仍需本仓库的有效写凭证。

## 1. 先用隔离测试验证

需要 Go 1.26、Git、OpenSSH 客户端、`ssh-keygen` 和 PostgreSQL 17 测试库。可在 Linux 或 macOS 开发机运行。进入仓库根目录，按工程规范启动测试库后执行以下命令。

```sh
SOLOMAST_TEST_DATABASE_URL='postgres://solomast:solomast@127.0.0.1:5440/solomast_test?sslmode=disable' \
  go test -race -count=1 -v ./internal/httpapi -run '^TestGitHosting$'
```

测试创建并清理独立数据库、临时仓库、SSH 主机密钥和测试 TLS 证书。管理操作从面板 HTTP 路由进入。测试会构建和运行真实的 `solomast git serve` 子进程，并使用系统 Git 验证两个本地副本的提交和文件。停服测试向托管进程发送信号，不依赖本机运行 systemd。`go test -short` 或没有测试库地址时跳过这条集成测试。

## 2. 运行托管进程

安装前用 `make build-go` 构建，按[工程规范](./开发环境与工程规范.md)用维护账户执行 `solomast migrate up`。面板和 Git 连接同一个已迁移的数据库。托管进程单独读取 `SOLOMAST_GIT_DATABASE_URL`，不会回退到面板的连接串。

建议在目标数据库中预先创建独立、非超级用户的登录角色。以下以 `solomast_git` 为例，由数据库管理员授权。面板运行账户还需新业务表和授权视图的读写权限，迁移账户不用于日常服务。

```sql
GRANT USAGE ON SCHEMA access, delivery TO solomast_git;
GRANT SELECT ON access.git_principals, delivery.repositories,
    delivery.repository_credentials, delivery.git_pushes TO solomast_git;
GRANT INSERT ON delivery.git_pushes, access.audit_logs TO solomast_git;
GRANT UPDATE (applied, finished_at) ON delivery.git_pushes TO solomast_git;
```

以上授权已包含凭证的 `user_id` 和推送的 `actor_id`。托管进程通过 `access.git_principals` 复核凭证所属账户及其空间成员身份，无需直接读取用户表。补记推送回执时沿用推送登记的操作者。

首次设置时选择一个尚不存在的新目录。面板和托管进程当前在同一普通系统账户下分进程运行，本机通道同时校验私有目录和对端 UID。Git 数据和 SSH 主机私钥放在持久存储，控制套接字的父目录权限用 `0700`。以下仅为本地示例，先通过进程管理器或安全的环境文件提供数据库连接。

```sh
umask 077
mkdir -p "$HOME/.local/share/solomast" "$HOME/.config/solomast"
export SOLOMAST_GIT_ROOT="$HOME/.local/share/solomast/git"
export SOLOMAST_GIT_SOCKET="$HOME/.local/share/solomast/git.sock"
export SOLOMAST_GIT_SSH_ADDR=127.0.0.1:2222
export SOLOMAST_GIT_HOST_KEY="$HOME/.config/solomast/git_host_ed25519"
export SOLOMAST_GIT_HTTP_ADDR=127.0.0.1:8181
ssh-keygen -q -t ed25519 -N '' -f "$SOLOMAST_GIT_HOST_KEY"
./bin/solomast git init
./bin/solomast git serve
```

- `git init` 仅在新位置执行一次。已有存储重启只执行 `git serve`，保留 SSH 主机密钥。目录缺失、标记错误、钩子丢失或已有进程占用时拒绝启动。单仓目录丢失时不会自动建空仓替换。
- 两种访问协议至少配置一种。SSH 用独立端口，用户名为 `git`，仅允许 Git 的上传和接收命令。客户端首次连接前核对主机指纹。HTTPS 可同时设置 `SOLOMAST_GIT_TLS_CERT`、`SOLOMAST_GIT_TLS_KEY` 直接提供 TLS。未配置证书时 HTTP 只允许监听数字回环地址，供本机开发或独立 HTTPS 反向代理使用。外部访问使用 HTTPS，不用明文 HTTP 传送令牌。
- 面板进程设置同一个 `SOLOMAST_GIT_SOCKET`，使用自己的 `SOLOMAST_DATABASE_URL`。不要把 Git 专用密钥和连接信息注入面板、Git 客户端或仓库。控制接口不走公网。

## 3. 应用商店后台

Linux 主机可将[用户服务单元](../deploy/systemd/solomast-git.service)安装在 `~/.config/systemd/user/`。此单元使用 `~/.local/bin/solomast`，环境文件 `~/.config/solomast/git.env` 权限为 `0600`。逐行填写上节配置的 `KEY=value`，使用绝对路径，不写 `export` 或依赖 Shell 展开。安装后执行 `systemctl --user daemon-reload`。面板须能访问同一用户的 systemd 管理器。首次建目录、配置连接与安装单元仍由管理员负责。

- `GET /api/v1/apps/solomast-git` 读取进程状态及启用的协议。活动传输数只对主机管理员展示。未配通道为 `unconfigured`，无法核实为 `unknown`。只有管理器确认单元未运行才显示 `stopped`。
- `POST /api/v1/apps/solomast-git/operations` 仅限 `super_admin`，请求体的 `action` 取 `start`、`stop`、`restart`。停止和重启还须 `confirmInterruption: true`，影响主机全部仓库。只执行固定服务的固定动作，面板重启不改变服务状态。
- 收到停止信号后拒绝新操作，状态查询仍可看到 `draining`。已有克隆、拉取、引用发现和查询最多再运行 5 秒，超时后断开。已受理的推送和建仓继续执行，等待写入及回执核实完成后才关闭控制通道。面板的启停请求最多等待 45 秒。超时请重新读取状态，不能据此断定已停止。异常重启策略由服务单元控制，管理员主动停止后不会自行拉起。按需单独设置开机自启。

本机套接字使用 `GET /v1/status`、`POST /v1/repos/{workspace}/{repo}/prepare` 和 `GET /v1/repos/{workspace}/{repo}/refs`。失败时返回 HTTP 状态码和形如 `{"code":"REPOSITORY_NOT_READY","message":"Repository is not ready."}` 的 JSON。参数错误、仓库不存在、状态冲突和服务不可用分别对应 400、404、409 和 503。

## 4. 建仓与授权

以下管理接口均使用面板会话。以 `W` 表示 `/api/v1/workspaces/{workspaceId}`，以 `R` 表示 `W/repositories/{repositoryId}`。完整字段见[管理契约](../contracts/openapi/v1/paths/git.yaml)。

| 操作               | 请求                                                                                                                                                        |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 创建私有仓库       | `POST W/repositories`，例如 `{"name":"shop","defaultBranch":"main"}`。名称使用小写字母、数字及 `._-`，不能带 `.git` 后缀。默认分支可省略                    |
| 查看仓库           | `GET W/repositories` 支持 `limit` 和 `offset`。`GET R` 返回资料和相对克隆路径。服务不可用时保留 `provisioning`，相同所有者和参数可重试                      |
| 查看远端分支和标签 | `GET R/refs` 从裸仓库取实际完整引用名和 OID                                                                                                                 |
| 创建令牌           | `POST R/credentials`，例如 `{"kind":"token","writable":true,"expiresInHours":24}`。仅本次返回明文，后续用作 HTTPS 密码                                      |
| 登记 SSH 公钥      | `POST R/credentials`，使用 `kind` 为 `ssh`，附 `publicKey`、`expiresInHours`，按需指定 `writable`。不可上传私钥                                             |
| 查询或撤销凭证     | `GET R/credentials` 不返回令牌。`DELETE R/credentials/{credentialId}` 撤销单项。两种凭证默认只读，最长有效期 8760 小时                                      |
| 公开与收回         | `PATCH R` 传 `{"visibility":"public","confirmPublicHistory":true}` 允许匿名读取完整历史。传 `{"visibility":"private"}` 收回后续匿名访问，已下载副本无法撤回 |

将 `clonePath` 拼在服务地址后，例如 `ssh://git@git.example.com:2222/<workspaceId>/shop.git` 或 `https://git.example.com/<workspaceId>/shop.git`。客户端使用 SSH 密钥或凭证管理器，令牌不要写入远端地址。已部署第三方仓库、本地目录和项目来源不因建仓自动变更。

## 5. 本阶段的边界

- 同仓写入互斥，客户端可新建分支和标签、正常推送及删除非默认分支。禁止非快进、改写或删除已有标签和直接删除默认分支。单次更新最多 1024 个引用，推送包上限 1 GiB。管理接口读取的引用清单上限 4 MiB。
- 收发使用原生 `upload-pack` 和 `receive-pack`。托管进程在接收前和实际提交前复核授权。写入意图与最终回执分开保存。如果 Git 已更新但审计落库中断，下一次写入前按真实引用补记，不能确定时阻止后续写入。禁止直接在服务器目录运行写操作。
- 暂未接入工作台 UI、自动安装配置、完整停服影响预演、成员细粒度授权、导入、镜像、LFS、PR、在线编辑和备份恢复。生产使用前需要按实际主机验证服务单元、运行权限、TLS、存储和独立备份。
