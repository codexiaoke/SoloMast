# SoloMast Git 后端开发与运行

本工作区按 Git 方案第一阶段提供独立托管进程、私有收发和仓库生命周期管理。商店通过已安装的固定 systemd 用户单元控制进程，面板经本机 Unix 套接字创建仓库、读取引用和统计、切换默认分支。只重启面板不会终止托管进程。无需 Gitea 或 Docker。

本阶段使用仓库所有者授权和限定到仓库的访问令牌或 SSH 密钥，尚不推断项目成员权限。短操作同步完成，建仓先登记再由托管服务创建裸仓库，失败重试沿用原编号。未引入异步任务或新的队列。公开仅开放匿名读取，写入仍需本仓库的有效写凭证。

## 1. 先用隔离测试验证

需要 Go 1.26、Git、OpenSSH 客户端、`ssh-keygen` 和 PostgreSQL 17 测试库。可在 Linux 或 macOS 开发机运行。进入仓库根目录，按工程规范启动测试库后执行以下命令。

```sh
SOLOMAST_TEST_DATABASE_URL='postgres://solomast:solomast@127.0.0.1:5440/solomast_test?sslmode=disable' \
  go test -race -count=1 -v ./internal/httpapi -run '^TestGit'
```

测试创建并清理独立数据库、临时仓库、SSH 主机密钥和测试 TLS 证书。管理操作从面板 HTTP 路由进入。集成测试构建并运行真实的 `solomast git serve` 子进程，用系统 Git 验证克隆、推送和合并历史，再核对代码浏览、公开撤回和两种源码包的解压内容。停服测试向托管进程发送信号，不依赖本机运行 systemd。使用 `go test -short` 或未配置测试库地址时，跳过依赖数据库的集成测试。

## 2. 运行托管进程

安装前用 `make build-go` 构建，按[工程规范](./开发环境与工程规范.md)用维护账户执行 `solomast migrate up`。面板和 Git 连接同一个已迁移的数据库。托管进程单独读取 `SOLOMAST_GIT_DATABASE_URL`，不会回退到面板的连接串。

建议在目标数据库中预先创建独立、非超级用户的登录角色。以下以 `solomast_git` 为例，由数据库管理员授权。面板运行账户还需新业务表和授权视图的读写权限，迁移账户不用于日常服务。

```sql
GRANT USAGE ON SCHEMA access, delivery TO solomast_git;
GRANT SELECT ON access.git_principals, delivery.repositories,
    delivery.repository_paths, delivery.repository_credentials, delivery.git_pushes TO solomast_git;
GRANT UPDATE (default_branch, updated_at) ON delivery.repositories TO solomast_git;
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
- 收到停止信号后拒绝新操作，状态查询仍可看到 `draining`。已有克隆、拉取、引用发现和查询最多再运行 5 秒，超时后断开。已受理的推送、建仓和默认分支切换继续执行，等待写入及回执核实完成后才关闭控制通道。面板的启停请求最多等待 45 秒。超时请重新读取状态，不能据此断定已停止。异常重启策略由服务单元控制，管理员主动停止后不会自行拉起。按需单独设置开机自启。

本机套接字使用 `GET /v1/status` 和 `/v1/repos/{workspace}/{repo}` 下的 `POST /prepare`、`POST /default-branch`、`GET /refs`、`GET /stats`。准备仓库时允许旧客户端发送空请求体，模板参数须与登记一致。切换分支时传入 `defaultBranch`、`ownerId` 和 `updatedAt`，校验所有者和资料版本。失败时返回 HTTP 状态码和形如 `{"code":"REPOSITORY_NOT_READY","message":"Repository is not ready."}` 的 JSON。参数错误、仓库不存在、状态冲突和服务不可用分别对应 400、404、409 和 503。

## 4. 建仓与授权

以下管理接口均使用面板会话。以 `W` 表示 `/api/v1/workspaces/{workspaceId}`，以 `R` 表示 `W/repositories/{repositoryId}`。完整字段见[管理契约](../contracts/openapi/v1/paths/git.yaml)。

| 操作               | 请求                                                                                                                                                        |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 创建私有仓库       | `POST W/repositories`，例如 `{"name":"shop","defaultBranch":"main"}`。名称使用小写字母、数字及 `._-`，不能带 `.git` 后缀。默认分支可省略                    |
| 查看仓库           | `GET W/repositories` 默认包含归档仓库，排除已删除仓库，支持 `limit`、`offset`、`includeArchived` 和 `includeDeleted`。`GET R` 返回资料和相对克隆路径。服务不可用时保留 `provisioning`，相同所有者和参数可重试                      |
| 查看远端分支和标签 | `GET R/refs` 从裸仓库取实际完整引用名和 OID                                                                                                                 |
| 创建令牌           | `POST R/credentials`，例如 `{"kind":"token","writable":true,"expiresInHours":24}`。仅本次返回明文，后续用作 HTTPS 密码                                      |
| 登记 SSH 公钥      | `POST R/credentials`，使用 `kind` 为 `ssh`，附 `publicKey`、`expiresInHours`，按需指定 `writable`。不可上传私钥                                             |
| 查询或撤销凭证     | `GET R/credentials` 不返回令牌。`DELETE R/credentials/{credentialId}` 撤销单项。两种凭证默认只读，最长有效期 8760 小时                                      |
| 公开与收回         | `PATCH R` 传 `{"visibility":"public","confirmPublicHistory":true}` 允许匿名读取完整历史。传 `{"visibility":"private"}` 收回后续匿名访问，已下载副本无法撤回 |

### 4.1 初始化和首次推送

创建时可选填 `description`（最多 1000 个字符）、`initReadme`、`gitignoreTemplate`（`go`、`node`、`python`、`rust`、`java`、`generic`）、`licenseTemplate`（`mit`、`apache-2.0`、`bsd-3-clause`、`gpl-3.0`）。只写描述仍为空仓。选择模板时在临时裸仓库中生成一次初始提交，再原子发布。重试须沿用名称、默认分支、描述和模板选项。

`GET R` 的 `setupHints` 提供相对路径及适用于空仓的首次推送命令。已有初始提交时先克隆。将 `clonePath` 拼在服务地址后，例如 `ssh://git@git.example.com:2222/<workspaceId>/shop.git` 或 `https://git.example.com/<workspaceId>/shop.git`。客户端使用 SSH 密钥或凭证管理器，令牌不要写入远端地址。已部署第三方仓库、本地目录和项目来源不因建仓自动变更。

### 4.2 管理与恢复

- `PATCH R` 可同时修改 `name`、`description` 和可见性。改名后原地址停用并永久占位，磁盘目录按编号保持不变。已有副本需更新远端地址。
- 单独发送 `PATCH R`，例如 `{"defaultBranch":"release/1"}`。托管进程在同仓写锁内核实分支、切换裸仓库的 HEAD，再用短事务保存默认分支与审计。升级时需对托管角色补授上文列出的路径读权限和默认分支、更新时间两列的更新权限。
- `POST R/archive` 归档后可查看、克隆和拉取，禁止推送、修改资料、切换默认分支和新发凭证。`POST R/unarchive` 恢复写入。
- `GET R/stats` 实时读取裸仓库文件字节数、对象数和分支、标签数。文件遍历最多检查 1,048,576 个目录项，最多深入 256 层，不跟随符号链接。服务离线或超出统计上限时返回 503。详情和列表不依赖托管进程。
- `GET R/delete-preview` 返回名称、可见性、活跃凭证数和统计。统计不可用时 `statsAvailable` 为 `false`，不把未知值当作零。
- `DELETE R` 传 `{"confirmName":"shop"}` 确认当前名称。删除立即退役路径并撤销全部凭证，保留裸仓库。所有者通过 `includeDeleted=true` 找到编号，`POST R/restore` 重新启用本仓原路径，也可通过查询参数 `name` 指定新名称。恢复为私有，保留归档状态，需重新签发凭证。公开历史须重新确认。

## 5. 浏览代码与下载源码包

面板提供两组只读入口，详见[浏览契约](../contracts/openapi/v1/paths/git-browse.yaml)。以下用 `B` 表示其中任一入口。

- 工作空间入口沿用 `R`。每次请求检查当前登录会话、空间读取权限和仓库所有权。仓库仍在准备时返回 409。
- 公开入口为 `P = /api/v1/public/repositories/{workspaceId}/{name}`。匿名访问 `GET P` 只返回仓库和空间编号、名称、描述、默认分支、归档标记、克隆路径及创建和更新时间。公开历史包含提交作者和提交者信息。
- 两组入口均允许读取已归档仓库。公开入口逐次查询当前路径和可见性，所有响应均带 `Cache-Control: no-store`。私库、未就绪仓库、改名前的旧路径和已删除仓库统一返回 404。转回私有后，旧的提交编号、分页游标和下载链接都不能用于新的匿名读取。已下载的副本无法收回。

| GET 路径 | 查询与结果 |
| --- | --- |
| `B/branches`、`B/tags` | 分支列出相对默认分支的领先和落后提交数。标签区分标签对象与目标对象，保留注释 |
| `B/tree`、`B/blobs` | `ref` 选择版本，`path` 指定相对路径。目录默认取根目录，文件必须提供路径。文件预览 `maxBytes` 默认 1 MiB，最多 4 MiB。二进制文件只返回元数据 |
| `B/commits`、`B/commits/{ref}` | 历史支持 `ref`、`path`、`author` 和 `limit`（默认 30，最多 100）。保持筛选条件，将 `nextCursor` 原样传给 `cursor` 以固定起点，空字符串表示末页。详情返回全部父提交和相对第一父提交的差异 |
| `B/compare` | 必填 `base` 和 `head`。默认 `mode=two-dot` 比较两端快照，`mode=three-dot` 比较共同祖先与目标版本，无共同祖先时返回 409。可用 `path` 选择单个文件的补丁，文件统计仍覆盖全部变更 |
| `B/search`、`B/blame` | 搜索按 `q` 匹配字面文本，可指定 `ref`、`path`、`ignoreCase` 和 `limit`（默认 100，最多 500）。逐行追溯要求文本文件的 `path`，可指定 `ref` |
| `B/archives` | 指定 `format=zip` 或 `format=tar.gz`，可选 `ref`。面板直接转发压缩包数据。下载中断时丢弃不完整的文件，重新请求会再次核权 |

查询参数 `ref` 默认指向 HEAD，可传分支、标签或当前分支和标签可达的提交。提交详情路径中的分支名若带斜杠，需将斜杠编码为 `%2F`。空仓、找不到版本或路径分别返回 404 和 `EMPTY_REPOSITORY`、`REF_NOT_FOUND`、`PATH_NOT_FOUND`。文件类型不符、参数无效或数据超出读取限制时面板返回 400，其中 `FILE_TOO_LARGE` 对应本机控制通道的 413。托管不可用时返回 503。

## 6. 本阶段的边界

- 同仓写入互斥，客户端可新建分支和标签、正常推送及删除非默认分支。禁止非快进、改写或删除已有标签和直接删除默认分支。单次更新最多 1024 个引用，推送包上限 1 GiB。管理接口读取的引用清单上限 4 MiB。
- 收发使用原生 `upload-pack` 和 `receive-pack`。托管进程在接收前和实际提交前复核授权。写入意图与最终回执分开保存。如果 Git 已更新但审计落库中断，下一次写入前按真实引用补记，不能确定时阻止后续写入。禁止直接在服务器目录运行写操作。
- 暂未接入工作台 UI、自动安装配置、完整停服影响预演、成员细粒度授权、导入、镜像、LFS、PR、在线编辑和备份恢复。生产使用前需要按实际主机验证服务单元、运行权限、TLS、存储和独立备份。
