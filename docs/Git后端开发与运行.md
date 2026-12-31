# SoloMast Git 后端开发与运行

本工作区提供独立托管进程、私有收发、仓库生命周期管理、Fork、同仓与跨仓 PR 评审合并、一次性迁入、单向镜像、Git LFS、版本发布、仓库 Webhook、仓库备份恢复与标准迁出。商店通过已安装的固定 systemd 用户单元控制进程，面板经本机 Unix 套接字创建仓库、读取引用和统计、切换默认分支。只重启面板不会终止托管进程。无需 Gitea 或 Docker。

仓库所有者与获授权的空间成员可使用限定到仓库的访问令牌或 SSH 密钥。短操作同步完成，建仓先登记再由托管服务创建裸仓库，失败重试沿用原编号。第三方仓库迁入由面板通过独立的 River 队列执行。公开仅开放匿名读取，通过 Git 客户端推送仍需本仓库的有效写凭证。

## 1. 先用隔离测试验证

需要 Go 1.26、Git、OpenSSH 客户端、`ssh-keygen` 和 PostgreSQL 17 测试库。可在 Linux 或 macOS 开发机运行。进入仓库根目录，按工程规范启动测试库后执行以下命令。

```sh
SOLOMAST_TEST_DATABASE_URL='postgres://solomast:solomast@127.0.0.1:5440/solomast_test?sslmode=disable' \
  go test -race -count=1 -v ./internal/httpapi -run '^TestGit'
```

测试创建并清理独立数据库、临时仓库、SSH 主机密钥和测试 TLS 证书。管理操作从面板 HTTP 路由进入。集成测试构建并运行真实的 `solomast git serve` 子进程，用系统 Git 验证克隆、推送和合并历史，再核对代码浏览、公开撤回和两种源码包的解压内容。`TestGitCollaboration` 使用三个会话验证授权、保护、网页编辑和挑选提交，并分别在推送上传中及登记推送意图后撤权。`TestGitPullRequests` 和 `TestGitPullLifecycle` 验证多成员评审、分支变化、三种合并、撤销和公开访问撤回。`TestGitCrossWorkspaceFork`、`TestGitCrossRepoRebaseAndAuthorizedCleanup` 和 `TestGitPrivateForkRevocation` 验证跨空间贡献、匿名差异和讨论、上游同步、私有来源撤权和旧凭证失效。`TestGitOutboundRevocation` 控制队列执行时机，验证配置变更、撤权和仓库生命周期切换后的拒发。`TestGitReleaseDraftPin` 验证标签删除与漂移，`TestGitJSONRequestLimits` 检查请求体边界。`TestGitReleasesAndWebhooks` 连接本地 HTTPS 接收端和真实 River 队列，验证附件可见性、标签偏差、验签、重试和删密钥后的拒发。`TestGitMirrors` 使用同一真实托管进程中的三个仓库，验证 SSH 镜像收发、删除审批、外发分歧、只读和解除只读、密钥删除、SSH 换票、HTTPS 大文件传输以及历史对象保护。`TestGitNativePushWebhook` 从 HTTPS 推送验证发件箱、队列和接收方验签。`TestGitRestoreFencingAndReconciliation` 模拟交换完成后丢失回执，验证恢复期间拒写和重复对账。`TestGitRestrictedExportAndPublicRestore` 验证草稿、已删附件、不可达对象和公开仓权限。`TestGitPullMirrorBackupReceipts` 覆盖只读镜像的手动和定时备份，以及回执前变更仓库说明和撤权。停服测试向托管进程发送信号，不依赖本机运行 systemd。使用 `go test -short` 或未配置测试库地址时，跳过依赖数据库的集成测试。

## 2. 运行托管进程

安装前用 `make build-go` 构建，按[工程规范](./开发环境与工程规范.md)用维护账户执行 `solomast migrate up`。面板和 Git 连接同一个已迁移的数据库。托管进程单独读取 `SOLOMAST_GIT_DATABASE_URL`，不会回退到面板的连接串。

建议在目标数据库中预先创建独立、非超级用户的登录角色。以下以 `solomast_git` 为例，由数据库管理员授权。面板运行账户还需新业务表和授权视图的读写权限，迁移账户不用于日常服务。

```sql
GRANT USAGE ON SCHEMA access, delivery TO solomast_git;
GRANT SELECT ON access.git_principals, delivery.repositories,
    delivery.repository_paths, delivery.repository_credentials, delivery.git_pushes,
    delivery.repository_grants, delivery.protection_rules, delivery.repository_mirrors,
    delivery.repository_backup_metadata TO solomast_git;
GRANT SELECT (workspace_id, repository_id, operation_id, status, verification)
    ON delivery.repository_imports TO solomast_git;
GRANT SELECT (workspace_id, repository_id, id, merge_operation_id, merge_actor_id, merge_strategy,
    head_oid, base_oid, target_branch, source_branch, merge_candidate, source_workspace_id,
    source_repository_id, author_id, confirm_public_contribution) ON delivery.pull_requests TO solomast_git;
GRANT UPDATE (merge_candidate) ON delivery.pull_requests TO solomast_git;
GRANT EXECUTE ON FUNCTION delivery.can_read_repository(TEXT, TEXT, TEXT) TO solomast_git;
GRANT UPDATE (default_branch, updated_at) ON delivery.repositories TO solomast_git;
GRANT INSERT ON delivery.git_pushes, delivery.webhook_outbox, access.audit_logs TO solomast_git;
GRANT SELECT (workspace_id, repository_id, event_id) ON delivery.webhook_outbox TO solomast_git;
GRANT UPDATE (applied, finished_at) ON delivery.git_pushes TO solomast_git;
```

升级到 `000028` 后，面板账户需能读取 `access.workspaces.id` 并读写 `delivery.webhooks.effective_at`。该迁移按原更新时间回填订阅生效时间，并将历史非空响应摘要统一脱敏。回退只恢复表结构和索引，无法还原已清理的摘要。托管账户无需读取订阅。

面板账户需要读写 `delivery.webhook_outbox`、`delivery.repositories.restore_operation_id` 和 `delivery.repository_backups.restore_source_id`。托管账户只向发件箱插入事件，并读取去重键，不读取事件正文或管理队列。回退 `000027` 前先暂停所有写入，确认发件箱已派发完毕且无待核实的恢复，否则降级会删除未派发记录和恢复占用信息。

以上授权已包含凭证的 `user_id` 和推送的 `actor_id`。托管进程通过 `access.git_principals` 复核凭证所属账户及其空间成员身份，无需直接读取用户表。补记推送回执时沿用推送登记的操作者。

升级前暂停队列并执行迁移至 `000028`，补齐上述列权限。仓库、保护规则和镜像已有整表读取授权，无需为新列增加写权限。升级前的投递未绑定配置版本，升级后不能重发，需重新触发事件。已有双向配置会停用推送方向，私有上游副本的推送镜像也会停用。升级前已删除的仓库会停用订阅和推送镜像。回滚表结构不会重新启用这些外发配置。旧的强制覆盖批准失效，需重新核对。面板和托管进程须同时升级。迁移按仓库和指纹保留最新有效 SSH 登记，其余重复记录标记为已撤销。同一仓库的 SSH 指纹只能有一条未撤销登记，重复登记返回 409 `SSH_KEY_ALREADY_REGISTERED`。过期后仍须先撤销才能重新登记。不同仓库可以使用同一把公钥。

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

### Debian 单机安装的面板接入

单机安装使用无登录主目录的 `solomast` 账户。`ProtectHome=true` 会隐藏 `/run/user`，仅设置 `XDG_RUNTIME_DIR` 时，诊断可以成功，但面板无法启停 Git 服务。先配置好该账户的用户服务、持久存储和数据库权限，确认 `systemctl --user` 在该账户下能找到 `solomast-git.service`。如需无人登录时保持用户管理器运行，执行 `loginctl enable-linger solomast`。

以 `id -u solomast` 返回 `999` 为例，在 `/etc/systemd/system/solomast-panel.service.d/git.conf` 中写入以下配置。将两处单元名和套接字路径中的数字替换为实际 UID，将 Git 控制套接字路径改成托管进程的配置值。

```ini
[Unit]
Wants=user@999.service
After=user@999.service

[Service]
Environment=SOLOMAST_GIT_SOCKET=/var/lib/solomast/git-host/git.sock
Environment=XDG_RUNTIME_DIR=/run/solomast-git-control
BindReadOnlyPaths=-/run/user/999/systemd/private:/run/solomast-git-control/systemd/private
```

执行 `systemctl daemon-reload` 和 `systemctl restart solomast-panel`。面板保留主目录隔离，只额外挂入同账户的 systemd 控制套接字。此套接字允许控制该用户管理器中的服务，应使用专用系统账户。若用户管理器重建了套接字，需要重启面板以重新挂载。

### 验证与启停

- `GET /api/v1/apps/solomast-git` 读取进程状态及启用的协议。活动传输数只对主机管理员展示。未配通道为 `unconfigured`，无法核实为 `unknown`。只有管理器确认单元未运行才显示 `stopped`。
- `POST /api/v1/apps/solomast-git/operations` 仅限 `super_admin`，请求体的 `action` 取 `start`、`stop`、`restart`。停止和重启还须 `confirmInterruption: true`，影响主机全部仓库。只执行固定服务的固定动作，面板重启不改变服务状态。
- 收到停止信号后拒绝新操作，状态查询仍可看到 `draining`。已有克隆、拉取、引用发现和查询最多再运行 5 秒，超时后断开。已受理的推送、建仓和默认分支切换继续执行，等待写入及回执核实完成后才关闭控制通道。面板的启停请求最多等待 45 秒。超时请重新读取状态，不能据此断定已停止。异常重启策略由服务单元控制，管理员主动停止后不会自行拉起。按需单独设置开机自启。

本机套接字使用 `GET /v1/status` 和 `/v1/repos/{workspace}/{repo}` 下的 `POST /prepare`、`POST /default-branch`、`GET /refs`、`GET /stats`。准备仓库时允许旧客户端发送空请求体，模板参数须与登记一致。切换分支时传入 `defaultBranch`、`ownerId` 和 `updatedAt`，沿用本机字段名 `ownerId` 传递本次操作者，托管进程复核仓库管理权限和资料版本。失败时返回 HTTP 状态码和形如 `{"code":"REPOSITORY_NOT_READY","message":"Repository is not ready."}` 的 JSON。参数错误、仓库不存在、状态冲突和服务不可用分别对应 400、404、409 和 503。

## 4. 建仓与授权

以下管理接口均使用面板会话。以 `W` 表示 `/api/v1/workspaces/{workspaceId}`，以 `R` 表示 `W/repositories/{repositoryId}`。完整字段见[管理契约](../contracts/openapi/v1/paths/git.yaml)。

| 操作               | 请求                                                                                                                                                                                                          |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 创建私有仓库       | `POST W/repositories`，例如 `{"name":"shop","defaultBranch":"main"}`。名称使用小写字母、数字及 `._-`，不能带 `.git` 后缀。默认分支可省略                                                                      |
| 查看仓库           | `GET W/repositories` 默认包含归档仓库，排除已删除仓库，支持 `limit`、`offset`、`includeArchived` 和 `includeDeleted`。`GET R` 返回资料和相对克隆路径。服务不可用时保留 `provisioning`，相同所有者和参数可重试 |
| 查看远端分支和标签 | `GET R/refs` 从裸仓库取实际完整引用名和 OID                                                                                                                                                                   |
| 创建令牌           | `POST R/credentials`，例如 `{"kind":"token","writable":true,"expiresInHours":24}`。仅本次返回明文，后续用作 HTTPS 密码                                                                                        |
| 登记 SSH 公钥      | `POST R/credentials`，使用 `kind` 为 `ssh`，附 `publicKey`、`expiresInHours`，按需指定 `writable`。不可上传私钥                                                                                               |
| 查询或撤销凭证     | `GET R/credentials` 不返回令牌。`DELETE R/credentials/{credentialId}` 撤销单项。两种凭证默认只读，最长有效期 8760 小时                                                                                        |
| 公开与收回         | `PATCH R` 传 `{"visibility":"public","confirmPublicHistory":true}` 允许匿名读取完整历史。传 `{"visibility":"private"}` 收回后续匿名访问，已下载副本无法撤回                                                   |

### 4.1 初始化和首次推送

创建时可选填 `description`（最多 1000 个字符）、`initReadme`、`gitignoreTemplate`（`go`、`node`、`python`、`rust`、`java`、`generic`）、`licenseTemplate`（`mit`、`apache-2.0`、`bsd-3-clause`、`gpl-3.0`）。只写描述仍为空仓。选择模板时在临时裸仓库中生成一次初始提交，再原子发布。重试须沿用名称、默认分支、描述和模板选项。

`GET R` 的 `setupHints` 提供相对路径及适用于空仓的首次推送命令。已有初始提交时先克隆。将 `clonePath` 拼在服务地址后，例如 `ssh://git@git.example.com:2222/<workspaceId>/shop.git` 或 `https://git.example.com/<workspaceId>/shop.git`。客户端使用 SSH 密钥或凭证管理器，令牌不要写入远端地址。已部署第三方仓库、本地目录和项目来源不因建仓自动变更。

### 4.2 管理与恢复

- `PATCH R` 可同时修改 `name`、`description` 和可见性。改名后原地址停用并永久占位，磁盘目录按编号保持不变。已有副本需更新远端地址。
- 单独发送 `PATCH R`，例如 `{"defaultBranch":"release/1"}`。托管进程在同仓写锁内核实分支、切换裸仓库的 HEAD，再用短事务保存默认分支与审计。升级时需对托管角色补授上文列出的路径读权限和默认分支、更新时间两列的更新权限。
- `POST R/archive` 归档后可查看、克隆和拉取，禁止推送、修改资料、切换默认分支和新发凭证。`POST R/unarchive` 恢复写入。
- `GET R/stats` 实时读取裸仓库文件字节数、对象数和分支、标签数。文件遍历最多检查 1,048,576 个目录项，最多深入 256 层，不跟随符号链接。服务离线或超出统计上限时返回 503。详情和列表不依赖托管进程。
- `GET R/delete-preview` 返回名称、可见性、活跃凭证数和统计。统计不可用时 `statsAvailable` 为 `false`，不把未知值当作零。
- `DELETE R` 传 `{"confirmName":"shop"}` 确认当前名称。删除立即退役路径并撤销全部凭证，保留裸仓库。管理员通过 `includeDeleted=true` 找到编号，`POST R/restore` 重新启用本仓原路径，也可通过查询参数 `name` 指定新名称。恢复为私有，保留归档状态，需重新签发凭证。公开历史须重新确认。

### 4.3 成员与分支保护

- 管理员通过 `POST R/grants` 给活跃空间成员授权，例如 `{"userId":"<成员编号>","role":"developer","sourceKind":"direct"}`。`project` 来源需提供项目编号 `sourceId`，由管理员明确登记，不自动同步项目成员。可用 `expiresAt` 限时。`GET R/grants` 列出未撤销的授权，`DELETE R/grants/{grantId}` 仅撤销该来源。各条有效授权的权限取并集，所有者拥有全部权限。委托管理员不能给自己授权，只能授出自己当前持有的动作。如果每条有效管理授权都有期限，转授权也必须设置到期时间，且不能超过其中最晚的到期时间。
- `viewer` 可读，`contributor` 增加提议，`developer` 增加写入和评审，`maintainer` 增加合并和发布版本，`admin` 增加管理仓库和改变公开状态。可通过 `extraActions` 单独补充动作。调整名称、说明、默认分支与生命周期需要 `admin`，修改公开状态需要 `publish`。仓库列表在分页前按读权限过滤。空间成员看不到的私库返回 404，有读权但缺相应动作时返回 403。
- 成员用读权限签发本人的只读凭证，写凭证需要写权限。普通成员仅能列出、撤销自己的凭证，管理员可处理全仓凭证。每次拉取、推送以及推送接收和提交前均复核成员身份、实时仓库权限和凭证范围。
- 读者可用 `GET R/protection-rules` 查看规则。管理员以 `POST R/protection-rules` 创建，例如 `{"pattern":"main","requirePullRequest":true}`，通过 `PATCH` 或 `DELETE R/protection-rules/{ruleId}` 修改或删除。模式按分支短名匹配，`*` 不跨目录，`**` 可跨目录。所有匹配规则叠加，只有每条规则的 `bypassUserIds` 都包含当前成员时才允许绕过 PR 限制。每项必需检查名最多 255 个字符。网页写入在托管进程取得写锁后再次核对操作者和目标分支的限制。默认分支不可删除，非快进推送始终禁止。审批、检查、未解决讨论和线性历史要求在合并时一起核对。

### 4.4 在线写入

详见[协作契约](../contracts/openapi/v1/paths/git-collaboration.yaml)。以下操作均需写权限，仓库须已就绪且未归档。

- `POST R/branches` 传 `name` 和起点 `startRef`，`POST R/tags` 传 `name` 和 `targetRef`。附注标签设置 `annotated: true` 并提供 `message`。删除使用同一路径的 `DELETE`，JSON 请求体传 `name` 和 `expectedOid`，名称可含斜杠，附注标签需传标签对象编号。
- `POST R/commits` 传 `branch`、`expectedHeadOid`、`message` 和 `operations`。文件操作包含 `kind`（`create`、`update` 或 `delete`）与 `path`。写文件时 `content` 默认是 UTF-8 文本，二进制内容设 `encoding: base64`。可用 `expectedBlobOid` 复核文件版本。收到 409 `PULL_REQUEST_REQUIRED` 时改用新分支，传 `createBranch: true`、新分支名及 `baseRef`。网页提交使用登录名和基于用户编号的代用邮箱。
- `POST R/cherry-pick` 传 `targetBranch`、`expectedHeadOid` 与 `commitRef`，挑选合并提交时指定从 1 开始的 `mainlineParent`。冲突返回 409 `MERGE_CONFLICT`，文件路径见 `details.conflictFiles`。

### 4.5 同仓 PR

归档仓库读取已记录的 PR 版本，差异和预检不会刷新版本或产生刷新审计。以下用 `Q` 表示 `R/pull-requests`，`D` 表示 `Q/{number}`。字段和响应见 [PR 契约](../contracts/openapi/v1/paths/git-pulls.yaml)。

1. 有提议权限的成员使用 `POST Q` 提交 `{"sourceBranch":"topic","targetBranch":"main","title":"修改说明"}`，加 `"draft":true` 可先保存为草稿。两条分支须有共同祖先。编号在仓库内从 1 连续分配，同一方向的分支对只能有一条开放或草稿 PR。
2. `GET Q` 按编号倒序，支持 `state`、`sourceBranch`、`targetBranch`、`limit` 和 `offset`。默认每页 30 条，最多 100 条。`GET D` 返回当前版本、评审汇总、未解决讨论数和当前源提交的检查。作者或有合并、管理权限的成员使用 `PATCH D` 修改标题、说明和活跃成员 `reviewerIds`，用 `state` 将草稿转开放、关闭或重新开放。重开时重新确认源分支和分支对唯一性。
3. `POST D/refresh` 核实两端真实提交。任一端改变就生成新版本。源分支删除后标记 `sourceMissing` 并保留历史。`GET D/diff` 默认先刷新活动 PR，再比较共同祖先与源端，传 `revisionNumber` 可指定旧版本，传 `path` 可选单文件补丁。提交仍须从当前分支或标签可达，删除 Squash 或 Rebase 的源分支后，原提交若已不可达，旧差异会返回 404。
4. `GET/POST D/threads` 查询或创建讨论。全局讨论仅传 `body`，行级讨论另传变更文件的 `path`、`side`（`left` 或 `right`）以及从 1 开始的 `line`。回复使用 `POST D/threads/{threadId}/comments`，解决或重开使用 `POST D/threads/{threadId}/resolve` 和 `{"resolved":true}` 或 `false`。旧源提交的讨论显示 `outdated: true`，仍要手动解决。
5. `GET/POST D/reviews` 查询或提交评审，状态为 `commented`、`approved` 或 `changes_requested`。批准或要求修改必须传入实际评审的完整 `expectedHeadOid`。缺失或格式错误返回 400，源端已改变返回 409 `REF_CHANGED`。普通评论和创建讨论可选传。评审人或管理员可用 `POST D/reviews/{reviewId}/dismiss` 撤回。每人每个源提交取最后一次批准或要求修改，普通评论不替换决定。作者自批不计数，保护规则 `dismissStaleApprovals` 控制旧源提交的批准能否计数。
6. `GET D/checks` 显示当前源提交的检查。有写入、合并或管理权限的成员使用 `PUT D/checks` 提交 `headOid`、`name`、`status`（`pending`、`passed` 或 `failed`），可附 `summary` 和 HTTPS 链接 `detailsUrl`。同名检查只覆盖同一源提交的结果。

### 4.6 合并与撤销

- `GET D/mergeability?strategy=merge` 列出冲突文件及所有未满足的 `policyDecision.violations`。使用 `POST D/merge` 传 `expectedHeadOid`、`expectedBaseOid` 和 `strategy`。可选 `merge`（双亲合并提交）、`squash`（单提交）或 `rebase`（逐个重放并记录新旧提交映射）。预检使用 `merge-tree`，重放期间仍可能遇到冲突。Rebase 预检会拒绝超过 200 个提交或包含合并节点的源端独有历史。
- 管理操作在写事务中锁定仓库并复核当前权限。授权和保护规则变化都会推进策略版本。合并登记时若预检版本已失效，返回 409 `POLICY_CHANGED` 或 403，需重新预检。保护条件不满足返回 409 `PR_MERGE_BLOCKED`。同仓合并时，托管进程在同一引用事务里核对源端并更新目标端。任一端变化会拒绝旧请求，遇到 409 `REF_CHANGED` 时刷新后重新确认。只有显式传 `deleteSourceBranch: true` 才会另行核对写权限、删除保护和源提交。清理失败返回 `sourceBranchDeleted: false`，已合并结果保留。
- 面板先短事务登记 `git.pr.merge.requested` 和操作编号，阻止并发关闭、换版或修改评审依据。托管端在更新引用前按操作编号记录候选提交及 Rebase 映射。回执丢失返回 503 `GIT_MERGE_RECEIPT_PENDING` 并保留登记。调用 `POST D/refresh` 或重试合并即可在写锁下核对目标分支。仍为原目标时释放登记，精确匹配候选提交时按原操作者补记合并，其他情况保留登记并返回 409 `MERGE_RECONCILIATION_REQUIRED`，需人工核查。补记不会自动删除源分支。升级前已挂起的合并没有候选提交记录，需按操作编号人工核对审计和引用。
- `POST D/revert` 需要写权限。受保护目标分支建议传 `{"createPullRequest":true}`，可指定新分支 `revertBranch`。返回反向提交和新 PR，新 PR 仍须通过同一套门禁。直接撤销传 `{"createPullRequest":false}`，受目标分支直接写入规则约束。两种方式都可用 `expectedHeadOid` 指定当前目标提交。Merge 以第一父提交为主线，Squash 和单提交 Rebase 撤销实际落地的提交。多提交 Rebase 返回 409 `REVERT_MULTI_COMMIT_UNSUPPORTED`，需按逆序逐个撤销。

### 4.7 Fork、同步与跨仓 PR

先执行迁移 `000021`，再升级面板和托管进程。旧 PR 的来源回填为本仓。已有 Fork 或跨仓 PR 时，降级会被拒绝，以免丢失来源和权限限制。

- 在上游调用 `POST R/forks`，传 `{"name":"my-copy"}`。可选 `targetWorkspaceId` 指定另一个有建仓权的空间。公开上游允许已登录用户跨空间复制，私有上游默认拒绝 Fork，需要管理员用 `PATCH R` 开启 `{"allowPrivateFork":true}` 且申请者有当前读权。`GET R/forks` 只列出当前用户可见的直接 Fork，支持 `limit` 和 `offset`。
- 新副本默认私有，仓库响应含 `forkParentWorkspaceId`、`forkParentRepositoryId` 和 `forkPrivateUpstream`。私有来源标记会保留，上游后来公开也不能公开该副本。面板和 Git 都会复核每层私有上游的读权。上游删除或撤权后，旧凭证也不能继续使用。原本公开的上游转为私有后，已有普通 Fork 不再同步新的私有历史。
- 裸仓按上游实际对象格式在 `staging/<operationId>` 初始化，复制分支、标签和历史引用的 LFS 实体。建仓、同步和跨仓合并均先复制所需实体，缺件时拒绝更新目标引用。校验后原子改名，不依赖上游对象文件或硬链接。复制中断后用相同名称和参数重试。
- 在副本调用 `POST R/fork-sync/preview`，传 `{"branch":"main"}`。返回 `forkOid`、`upstreamOid`、`mergeBaseOid` 和状态。用 `POST R/fork-sync` 传相同的 `branch` 和预演得到的 `expectedForkOid`，成功时 `resultOid` 是实际分支头。同步遵守副本的分支保护，旧版本返回 409 `REF_CHANGED`。

| 预演状态         | 执行结果                                                               |
| ---------------- | ---------------------------------------------------------------------- |
| `up_to_date`     | 副本已包含上游提交，保留本地进度                                       |
| `fast_forward`   | 将副本分支快进到上游                                                   |
| `diverged`       | 返回 409 `FORK_DIVERGED`，保留双方历史                                 |
| `branch_missing` | 仅副本缺少分支时，传空字符串作为期望值即可新建。上游缺少分支时返回 404 |

在上游调用 `POST Q`，例如从私有副本向公开上游贡献同名分支。

```json
{
  "sourceWorkspaceId": "<forkWorkspaceId>",
  "sourceRepositoryId": "<forkRepositoryId>",
  "sourceBranch": "main",
  "targetBranch": "main",
  "title": "更新说明",
  "confirmPublicContribution": true
}
```

来源须为目标的直接 Fork。同空间可省略 `sourceWorkspaceId`。省略两个来源编号沿用同仓流程。向公开上游发起跨仓 PR 前，调用方应提示所选分支贡献、后续刷新版本及讨论会公开，未确认返回 400 `CONFIRM_PUBLIC_CONTRIBUTION`。上游后来改为公开时，未经确认的旧跨仓 PR 不进入匿名列表和详情。私有来源向公开上游提交和刷新时，作者须持有来源仓的 `publish` 权限，向私有上游贡献须持有来源仓的 `write` 权限。公开来源沿用读取检查。没有目标仓成员读权的外部作者不能指定或查看评审人，可用 `GET D/threads` 取得自己 PR 的讨论编号并回复。提交 PR 不会获得上游推送权。

评审时将关联的 LFS 实体独立保存在 `reviews/<targetRepoId>/lfs/`，不通过普通下载入口公开。每条跨仓 PR 在 `reviews/<targetRepoId>/<pullRequestId>.git` 独立保存评审历史，目录不提供 SSH 或 HTTPS 克隆。只取目标和贡献分支两个提交可达的对象。匿名差异只读已发布的版本。源端推送后，可调用 `POST D/refresh`，面板读取最新差异、评审和合并时也会核对两端。贡献者丧失所需来源权限后，保留历史并标记 `sourceMissing`，拒绝合并。仅源分支被删除时，若目标未移动且作者仍获授权，可按已固定的最后一对提交继续评审和合并。

跨仓合并沿用同仓审批、检查、讨论和保护规则。托管进程按仓库编号升序同时占用两端，复核源和目标提交，仅从隔离快照导入已确认的源提交可达对象，以原目标提交为条件更新目标分支。默认保留源分支。显式指定 `deleteSourceBranch` 时，按源空间、源仓库重新核权并检查分支保护和版本。

## 5. 浏览代码与下载源码包

面板提供两组只读入口，详见[浏览契约](../contracts/openapi/v1/paths/git-browse.yaml)。以下用 `B` 表示其中任一入口。

- 工作空间入口沿用 `R`。每次请求检查当前登录会话、空间成员身份和仓库读取权限。仓库仍在准备时返回 409。
- 公开入口为 `P = /api/v1/public/repositories/{workspaceId}/{name}`。匿名访问 `GET P` 只返回仓库和空间编号、名称、描述、默认分支、归档标记、克隆路径及创建和更新时间。公开历史包含提交作者和提交者信息。
- 两组入口均允许读取已归档仓库。公开入口逐次查询当前路径和可见性，所有响应均带 `Cache-Control: no-store`。私库、未就绪仓库、改名前的旧路径和已删除仓库统一返回 404。转回私有后，旧的提交编号、分页游标和下载链接都不能用于新的匿名读取。已下载的副本无法收回。

| GET 路径                       | 查询与结果                                                                                                                                                                               |
| ------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `B/branches`、`B/tags`         | 分支列出相对默认分支的领先和落后提交数。标签区分标签对象与目标对象，保留注释                                                                                                             |
| `B/tree`、`B/blobs`            | `ref` 选择版本，`path` 指定相对路径。目录默认取根目录，文件必须提供路径。文件预览 `maxBytes` 默认 1 MiB，最多 4 MiB。二进制文件只返回元数据                                              |
| `B/commits`、`B/commits/{ref}` | 历史支持 `ref`、`path`、`author` 和 `limit`（默认 30，最多 100）。保持筛选条件，将 `nextCursor` 原样传给 `cursor` 以固定起点，空字符串表示末页。详情返回全部父提交和相对第一父提交的差异 |
| `B/compare`                    | 必填 `base` 和 `head`。默认 `mode=two-dot` 比较两端快照，`mode=three-dot` 比较共同祖先与目标版本，无共同祖先时返回 409。可用 `path` 选择单个文件的补丁，文件统计仍覆盖全部变更           |
| `B/search`、`B/blame`          | 搜索按 `q` 匹配字面文本，可指定 `ref`、`path`、`ignoreCase` 和 `limit`（默认 100，最多 500）。逐行追溯要求文本文件的 `path`，可指定 `ref`                                                |
| `B/archives`                   | 指定 `format=zip` 或 `format=tar.gz`，可选 `ref`。面板直接转发压缩包数据。下载中断时丢弃不完整的文件，重新请求会再次核权                                                                 |

公开仓库另开放 `GET P/pull-requests`、`GET P/pull-requests/{number}` 及详情下的 `/diff`、`/threads`、`/reviews`。匿名请求只读已记录的版本，包含旧 PR、评审和评论正文。公开前请确认这些文字适合公开。公开响应不含成员编号、指定评审人、检查详情和后台操作编号。

查询参数 `ref` 默认指向 HEAD，可传分支、标签或当前分支和标签可达的提交。提交详情路径中的分支名若带斜杠，需将斜杠编码为 `%2F`。空仓、找不到版本或路径分别返回 404 和 `EMPTY_REPOSITORY`、`REF_NOT_FOUND`、`PATH_NOT_FOUND`。文件类型不符、参数无效或数据超出读取限制时面板返回 400，其中 `FILE_TOO_LARGE` 对应本机控制通道的 413。托管不可用时返回 503。

## 6. 第三方仓库一次性迁入

升级时先执行迁移 `000018`，按第 2 节给托管角色补授导入表的五列读取权限，再升级 Git 服务和面板。托管角色无需读取密钥库。面板配置密钥库加密主密钥，并保持原有密钥可解密。一次迁入只创建一个私有仓库，不关联项目，也不定时同步。

### 6.1 来源与凭据

- 迁入和镜像仅可使用操作者本人拥有的个人 `generic` 密钥，拒绝空间共享密钥和模型密钥。定时同步按创建者身份复核。
- 使用无密码的 HTTPS、SSH 地址或 `git@host:owner/repo.git`。HTTPS 可匿名读取。需要认证时使用密钥库中的 `secretId`，令牌作为密码，`authUsername` 缺省为 `git`。SSH 使用密钥库中的私钥，并提供经核对的 `sshKnownHost` 或 `sshHostFingerprint`。私钥需支持非交互认证。
- 托管进程默认拒绝未授权的内网、回环和特殊网段。确需访问自建服务时，由管理员在托管进程环境中设置 `SOLOMAST_GIT_ALLOWED_IMPORT_HOSTS`（精确主机或主机加端口）或 `SOLOMAST_GIT_ALLOWED_IMPORT_CIDRS`（网段），多个条目用逗号分隔。两者任一匹配即放行。主机名授权覆盖该名称解析出的地址，优先使用可信主机和明确端口。修改后重启托管进程。TLS 证书仍须受信。
- 面板仅通过校验对端 UID 的私有套接字调用 `POST /v1/imports/probe`、`POST /v1/repos/{workspace}/{repo}/imports/stage`，两者按次传递解析出的凭据，最长分别等待 60 秒和 30 分钟。发布和清理使用 `POST /v1/repos/{workspace}/{repo}/imports/publish` 和 `POST /v1/imports/cleanup`，各自最长等待 30 秒，无需传凭据。控制通道不记录凭据。底层 SSH 客户端目前在私有临时目录使用权限为 `0600` 的临时私钥文件，命令退出时删除。
- 导入记录只存规范化的来源地址和密钥编号。任务与 River 参数仅含编号。排队后会重新核验空间和密钥权限。密钥删除后，原任务不能退回匿名访问，也不能用原凭据重试。

### 6.2 管理接口

用 `I` 表示 `W/repository-imports`。单条请求和批量请求都使用 `items`，每批 1 至 20 项，响应按原顺序返回。单项失败查看 `errorCode`、`errorMessage`，其余项继续执行。完整字段见[迁入契约](../contracts/openapi/v1/paths/git-imports.yaml)。

1. 向 `POST I/preview` 提交来源，例如 `{"items":[{"sourceUrl":"https://git.example.org/team/shop.git"}]}`。读取 `items[0].preview` 的 `previewId`、默认分支、对象格式、分支、标签和被过滤的内部引用数。带注释标签同时给出标签对象与最终目标的 OID。
2. 向 `POST I` 确认，例如 `{"items":[{"sourceUrl":"https://git.example.org/team/shop.git","targetName":"shop","previewId":"<上一步的编号>","selectedBranches":["main"],"selectedTags":["v1"]}]}`。认证来源须再次传相同的连接选项。确认时重新探测，携带 `previewId` 可拒绝已经变化的快照，返回 `REF_CHANGED` 时重新预览。省略该编号时以确认时的探测为准。分支和标签都未选时迁入全部普通引用。指定任一类时只迁入列出的引用。省略默认分支时优先采用已选的源默认分支，再选第一个已选分支。空仓允许没有引用。
3. 响应为 `202`。成功入队的项包含 `importId`、`operationId`、`repositoryId`、`taskId`、`status` 和 `statusUrl`。仓名、私有仓库、导入记录、任务、审计、时间线和 River 作业在同一事务中提交。已有仓库不会被覆盖。面板的 `git` 队列同时执行最多两个任务。
4. 使用 `GET I?limit=20&offset=0` 或 `GET I/{importId}` 查看本人的导入。通过 `currentStep` 区分等待、获取与校验、发布和终态。成功时 `verification` 包含已导入的引用、完整性检查和子模块清单。子模块仅登记，不递归获取。通过 `GET R` 读取新仓库的克隆路径，为目标私库另发凭证。
5. 发现缺少 LFS 实体或确认后的源端引用变化时，状态为 `partial`。查看 `verification.missingLfs` 和 `verification.driftedRefs`。原始提交、文件路径、对象编号和大小可用于核对缺件。任务中心用 `GIT_IMPORT_PARTIAL` 提示需处理，仓库保持 `provisioning`，暂存区保留在 `staging/<operationId>`。本阶段仅检测 LFS 指针，不下载实体。
6. `POST I/{importId}/cancel` 可取消等待中、获取中或部分完成的任务，清理本次暂存。校验结果被确认用于发布后进入不可取消阶段，已发布的仓库也返回 409。磁盘发布采用同卷原子改名，数据库事务同时开放仓库、写入结果和审计。改名后回执中断时，工作进程可重新核对仓库身份和引用，再补记结果。
7. 对 `failed`、`canceled` 或 `partial` 使用 `POST I/{importId}/retry`。先清理旧暂存，保留原仓名和仓库编号，生成新操作编号和任务编号。重试沿用原始快照。若想改用源端的新提交，需重新预览并以可用的新仓名确认。取消仅清理暂存，保留预留仓名供重试。

`TestGitImports` 以构建覆盖文件只向测试用的 `solomast git serve` 注入回环许可和测试 CA。它通过真实 HTTPS 源站、Unix 套接字、独立测试数据库和 River 验证迁入，还会模拟改名后的审计写入失败。生产构建没有用于指定测试 CA 的配置开关。

## 7. 版本发布和附件

升级到迁移 `000023` 后一起升级面板和托管进程。面板账户需要读写 `delivery.releases`、`delivery.release_attachments`、`delivery.webhooks`、`delivery.webhook_deliveries` 和 `delivery.webhook_attempts`。托管进程沿用第 2 节授权，无需访问密钥库或上述五张表。详见[发布与订阅契约](../contracts/openapi/v1/paths/git-releases-webhooks.yaml)。

- `POST R/releases` 提交 `{"tagName":"v1.0","targetRef":"main","title":"首版","body":"发布说明","prerelease":false}`，默认创建草稿。需要仓库的 `release` 权限。标签存在时使用实际标签，缺少标签时可用 `targetRef` 指定可见的分支或提交，由具备 `write` 权限的调用者创建轻量标签。创建标签是独立的 Git 写入，删除版本会保留标签。
- 使用 `PATCH R/releases/{releaseId}` 编辑。创建时传 `draft: false` 或把草稿改为 `draft: false` 即正式发布。草稿已固定标签时，发布必须与原 `tagOid` 一致。标签删除或移动返回 409 `RELEASE_TAG_MISSING` 或 `RELEASE_TAG_DRIFTED`，先单独更新草稿标签再发布。增删附件会使并发的旧发布请求失效。发布后固定标签和实际提交 `commitOid`，之后可以改说明，不能改目标或退回草稿。用 `DELETE R/releases/{releaseId}` 同时删除版本和附件。
- `GET B/releases` 和 `GET B/releases/{releaseId}` 返回当前标签状态。相符为 `matched`，对象变化为 `drifted`，已删为 `missing`，无法取得实时引用为 `unknown`。标签变化不改写快照和下载内容。列表按编号倒序，默认 `limit=30&offset=0`，每页最多 100 条。
- 上传使用 `POST R/releases/{releaseId}/attachments?filename=demo.zip&sizeBytes=字节数&sha256=小写十六进制摘要&public=true`，请求体直接发送 `application/octet-stream` 二进制数据。单件上限 256 MiB，文件名在版本内唯一。托管进程以私有权限写入临时文件，校验后原子移动到 `attachments/<repoId>/<attachmentId>`。上传期间版本发生变化会返回 409，重新检查版本后再传。
- `GET B/releases/{releaseId}/attachments/{attachmentId}` 强制按二进制附件下载，禁用缓存和类型嗅探。使用 `DELETE R/releases/{releaseId}/attachments/{attachmentId}` 删除单个附件。面板经本机 `/v1/repos/{workspace}/{repo}/attachments/{attachmentId}` 流式传输，上传和删除时托管进程复核操作者。删除先撤销元数据再清理文件，清理失败时磁盘可能保留无法下载的文件。
- 草稿只对有发布权限的成员可见。附件参数 `public` 默认关闭。上传公开附件或发布含公开附件的草稿需要同时具备 `release` 和 `publish` 权限。只有仓库公开、版本已发布且附件允许公开时才能匿名下载。公开前须检查已发布说明和所有公开附件。撤回仓库公开或软删除后，匿名入口返回 404，已有副本无法收回。

## 8. 仓库 Webhook

仓库管理员使用 `GET/POST R/webhooks` 列表和创建订阅，使用 `PATCH/DELETE R/webhooks/{webhookId}` 修改或删除。创建示例为 `{"targetUrl":"https://hooks.example.org/git","events":["push","pull_request","release"],"secretId":"sec_…","active":true}`。只接受 HTTPS 地址，不可携带用户名、密码和片段。管理接口省略查询串，投递摘要不会回显目标路径和查询凭据。签名密钥须为 `generic` 类型。生产投递逐次执行出站地址检查，固定已校验的目标 IP 并禁止跟随重定向。

- 改变地址、事件或启用状态会更新配置版本和生效时间。单独轮换签名密钥不会改变订阅生效时间。解密和地址校验完成后、发送前再次核对任务、配置、仓库状态和创建者权限。超过 4096 字节的响应仅记录 `[TRUNCATED]`。历史投递不能发往新配置，手动重试返回 409 `WEBHOOK_CONFIG_CHANGED`。发送前会复核创建者管理权限，失权记为 `WEBHOOK_ACTOR_REVOKED` 并停止自动重试。仓库转私有或删除时自动停用所有订阅和推送镜像，恢复仓库不会重新启用。
- `push` 来自面板的网页提交、挑选提交、分支和标签创建或删除、PR 合并。`pull_request` 包括创建、关闭、重开和合并。`release` 只在正式发布时产生。原生 SSH 和 HTTPS 推送回执仅在引用实际改变时生成 `push`，以推送操作编号去重，记录协议和各引用变更前后的对象编号。业务记录、审计和事件在同一事务写入发件箱。面板同时安排派发任务，周期扫描补发原生推送和遗漏的任务，每 3 秒按空间扫描，每个空间最多取 100 条待派发记录。派发时只匹配事件发生前已生效且仍启用的订阅，按空间、订阅和事件编号去重。派发标记、各订阅的投递记录和投递任务一并提交。
- 目标收到 JSON 和 `X-SoloMast-Event`、`X-SoloMast-Delivery`。使用密钥时，`X-SoloMast-Signature-256` 为 `sha256=` 加原始请求体的 HMAC-SHA256 小写十六进制值。接收端应先按原始字节验签，再按投递编号去重。密钥只通过密钥库的 `secretId` 绑定，发送前按订阅创建者权限临时解密。删除密钥后仍要求签名，后续投递记为 `SECRET_NOT_FOUND` 并拒绝发送。更新时省略 `secretId` 保持原配置，明确传空字符串会关闭签名。
- `POST R/webhooks/{webhookId}/ping` 发送测试事件。`GET R/webhooks/{webhookId}/deliveries` 分页查看每个投递的尝试次数、最近状态码、脱敏摘要、错误码和耗时。数据库另存各次结果。River 的 `notify` 队列用空间和发件箱编号触发单条派发，周期扫描无需参数。实际投递任务只携带空间和投递编号，首次发送后最多自动重试三次。`POST R/webhooks/{webhookId}/deliveries/{deliveryId}/retry` 沿用原编号和正文，已在排队或发送的任务不会重复入队。停用订阅会阻止后续外发，删除订阅同时删除投递历史。

## 9. 本阶段的边界

- 管理接口请求体默认上限为 2 MiB，含仓库、公开仓库和迁入。发布与订阅写入为 1 MiB，备份、备份策略和诊断为 4096 字节。二进制附件上传单独限制为 256 MiB。
- 同仓写入互斥，客户端可新建分支和标签、正常推送及删除非默认分支。禁止非快进、改写或删除已有标签和直接删除默认分支。单次更新最多 1024 个引用，推送包上限 1 GiB。管理接口读取的引用清单上限 4 MiB。
- 收发使用原生 `upload-pack` 和 `receive-pack`。托管进程在接收前和实际提交前复核授权。客户端推送的写入意图与最终回执分开保存。如果 Git 已更新但审计落库中断，下一次写入前按真实引用补记，不能确定时阻止后续写入。禁止直接在服务器目录运行写操作。
- 暂未接入工作台 UI、自动安装配置和完整停服影响预演。生产使用前需要按实际主机验证服务单元、运行权限、TLS、存储和独立备份。

## 单向镜像与大文件

仓库管理员在 `/api/v1/workspaces/{workspaceId}/repositories/{repositoryId}/mirrors` 查看和创建镜像。来源或目标只接受迁入功能支持的 Git 地址，复用托管进程的出站限制和 SSH 主机校验。私有仓库通过 `secretId` 引用密钥。同步执行时重新检查管理员权限和密钥使用权。删除密钥后同步失败，不能自动降级为匿名访问。

- `direction=pull` 会将整个仓库锁为只读副本，即使只同步某个分支、同步暂停或失败也继续限制写入。普通客户端仍可克隆和拉取。管理员用 `POST /mirrors/{mirrorId}/detach` 转为自主托管，默认停用并保留最后基准，传 `deleteMirror: true` 可移除关系。删除关系不删除任一端的代码。同一仓库只能启用一个拉取镜像，同一仓库不能同时启用两个方向，即使远端地址不同。启用中的拉取镜像不能直接停用或删除，需调用 `detach`。拉取还需写权限，受保护分支的直接写入、强推或删除被拦截时，结果为 `protection_rule` 并暂停，强制覆盖审批不能绕过保护。
- `direction=push` 可能将代码发送到公开仓库。推送还需 `publish` 权限，私有上游的副本禁止推送镜像。创建及变更同步范围时须明确传 `confirmExternalPublish: true`。用 `allowedBranches` 和 `allowedTags` 选择引用，两个列表都为空表示全部分支和标签。支持短名、完整引用名、通配符及以斜杠结尾的子树。
- `syncIntervalMinutes` 为 0 时只手动同步，5 到 10080 表示定时间隔。调用 `POST /mirrors/{mirrorId}/sync` 后轮询列表中的状态和 `lastResult`。队列只携带空间、镜像和操作编号。定时任务以镜像创建者的身份执行，手动任务使用触发人的身份。正常完成后按间隔安排下一次，暂停或失败需人工检查。对已阻断的引用，用 `approvedForceRefs` 将完整引用名映射到已复核的目标旧 OID，并同时提交所审阅的 `lastResult.reportDigest` 作为 `approvedReportDigest`，仅本次操作生效。报告变化返回 409 `MIRROR_APPROVAL_CHANGED`，需重新审阅。审批绑定引用、操作类型、来源和目标的对象编号，任一改变时重新暂停。定时任务提前唤醒会延后重试。镜像只同步 Git 引用与历史，不在两个服务器间复制 LFS 实体。
- 为托管进程配置 `SOLOMAST_GIT_LFS_BASE_URL=https://git.example.com`，指向客户端可用的 Git HTTPS 入口，同时启用 HTTP 监听。SSH 客户端通过 `git-lfs-authenticate` 获取五分钟有效的授权，实际传输走 HTTPS。可用正整数 `SOLOMAST_GIT_LFS_MAX_OBJECT_BYTES` 调整默认 2 GiB 单对象上限。未配置地址时普通 Git 仍可用，LFS 接口返回 503。下载仅允许分支和标签历史引用的对象。原生推送、网页提交和拉取镜像在更新引用前检查新增历史中的指针及实体大小和 SHA-256，缺件时先上传提示的对象再重推。拉取镜像缺件时暂停同步，保留原有引用。在 `lastResult.missingLfs` 核对缺件。只读期间无法上传，先暂停其他写入并备份，调用 `POST R/mirrors/{mirrorId}/detach` 保留镜像配置并解除只读，再用有写权限的凭证通过 LFS 上传补齐缺件，核对大小和 SHA-256 后按需用 `PATCH R/mirrors/{mirrorId}` 提交 `{"enabled":true}` 并重新同步。解除期间其他写入可能导致分歧，尚未被引用的对象也可能被回收。重新同步前核对两端引用，切勿直接批准覆盖。
- LFS 上传完成大小及 SHA-256 校验后、文件改名前，托管端再次检查可写状态和凭证。凭证撤销、过期或切到只读时丢弃临时文件。PR 合并也在算出候选提交后、更新引用前，复核权限、保护策略、仓库版本、拉取镜像及恢复占用，再锁定仓库行登记候选。
- 有读取权限的成员可以通过仓库下的 `GET /lfs/status` 查看启用状态、已存对象统计和缺失清单。管理员通过 `POST /lfs/gc` 清理孤儿，默认保留 24 小时，`graceHours` 取 1 到 8760，独立评审仓引用的对象一并保留。回收时与推送、上传及镜像同步互斥。

## 仓库备份与恢复

升级至迁移 `000027` 后，面板账户需要读写 `delivery.repository_backups` 和 `delivery.repository_backup_schedules`，面板和托管账户都需要读取 `delivery.repository_backup_metadata` 视图。托管账户只读脱敏后的协作摘要，沿用第 2 节的其他授权。下面所有 `R` 接口均要求本仓库的管理权限。完整请求和响应见[备份与运维契约](../contracts/openapi/v1/paths/git-backups-ops.yaml)。

- `POST R/backups` 同步创建手动备份，成功返回 201。用 `GET R/backups?limit=30&offset=0` 从新到旧查询，用 `GET R/backups/{backupId}` 查询单条记录、清单和最近的校验报告。列表每页最多 100 条。`sizeBytes` 统计 Git 包、LFS 和附件的有效载荷。
- 面板用一条查询取得保护规则、开放和历史 PR、评审状态、讨论数量、发布与附件摘要。托管端排除并发写入，核实待定推送并复核协作摘要。期间若摘要已变，重新请求。备份和迁出均不打包凭证、密钥库引用、外发配置、PR 评论正文或发布正文。仓库历史和附件本身可能含敏感内容，下载后仍需妥善保管。
- `POST R/backups/{backupId}/verify` 核对登记的清单、文件校验和、引用和对象，在临时目录恢复，执行 `git fsck --full --strict` 并抽查历史文件。请检查响应里的 `valid`、`fsckPassed` 和 `checksumMatches`。损坏时记录为 `corrupted`，修复文件并重新通过校验后才能恢复。归档仓库仍可备份、验证和迁出。拉取镜像支持手动和定时备份。手动备份回执落库后会再次检查管理员权限，失权返回 403，其他管理员仍可查询。已受理的备份按空间、仓库、备份和操作编号补记终态，仓库说明变更或发起人随后失权不影响记账。
- 创建和校验都从冻结的 Git 包恢复历史，独立扫描可达的 LFS 指针，按路径、大小和 SHA-256 核实对象。同时按协作摘要中全部有效附件的编号、大小和 SHA-256 查验文件。缺件或内容不符时不能作为可用恢复点。
- `GET R/backup-schedule` 返回当前策略，初始关闭。用 `PUT R/backup-schedule` 提交 `{"enabled":true,"intervalHours":24,"retainCount":7}`。间隔为 1 到 720 小时，保留数为 1 到 100。任务在 River 的 `git` 队列运行，只传空间、仓库和操作编号。每次重设都会替换定时操作编号。删除仓库或任务执行时发现策略负责人已失权，会停用对应定时器。
- 新定时备份校验成功后，超过保留数的旧定时恢复点会标记过期并从 API 隐藏。手动备份和覆盖前快照单独保留。标记过期不会释放磁盘空间。请按实际容量管理独立介质和过期目录，勿在任务运行时移动文件。

### 演练和覆盖

1. 先向 `POST R/backups/{backupId}/restore-preview` 提交 `{"targetName":"shop-drill"}`，查看引用清单。再向同一备份的 `POST /restore` 提交相同参数。预演不占用名称，执行时在本空间分配新的私有仓库编号和路径，重名将返回 409。成功后用返回的 `clonePath` 克隆，需为新仓另发凭证。
2. 私有上游的副本恢复到新仓后仍继承原父仓和读取限制，禁止转公开。新仓恢复分支、标签、默认分支、Git 历史和 LFS。附件只留在备份中。协作摘要留作核对，不自动写回 PR、保护规则、发布或附件登记，也不会带回旧授权、令牌、SSH 公钥、镜像、定时策略或 Webhook。覆盖原仓时保留当前协作配置，原仓的授权和外发策略仍然生效。
3. 如需回退原仓，先以 `{"overwrite":true}` 预演，逐项检查 `addedRefs`、`updatedRefs`、`removedRefs` 和 `objectFormatMismatch`。确认后执行 `{"overwrite":true,"confirmOverwrite":true,"confirmName":"shop","previewToken":"<本次预演返回的摘要>"}`，将 `shop` 改为当前仓名。公开仓还需 `publish` 权限。新仓预演返回空令牌。覆盖预演摘要绑定恢复模式、目标编号和名称、可见性、引用差异、对象格式是否一致、操作者、空间、仓库、备份编号、清单摘要、默认分支、现有引用、活跃附件和策略版本。执行时独占仓库后重新计算，缺少令牌返回 400，摘要变化返回 409 `RESTORE_PREVIEW_STALE`，需重新预演。拒绝覆盖归档仓、已删除仓、启用拉取镜像的仓库和对象格式不同的仓库。并发传输未结束时请稍后重试。
4. 当前登记的附件在备份中缺失或大小、摘要不同会返回 409 `RESTORE_ATTACHMENT_CONFLICT`。覆盖前自动备份并校验当前 Git、LFS 和附件。先交换 LFS 目录，最后交换裸仓。当前附件目录保持原样，避免恢复已删附件。列表中 `triggerKind=pre_restore` 的快照支持再次预演和还原。手动与定时备份存于 `backups/<backupId>`，自动快照存于 `backups/pre-restore-<operationId>`。API 和离线校验统一使用 `bkp_` 编号。

### 覆盖中断与对账

- 面板在同一短事务核实来源备份仍可用并登记覆盖前快照、原备份编号和 `delivery.repositories.restore_operation_id`。该字段非空时禁止普通写入和另一次恢复，返回 409 `REPOSITORY_RESTORING`。托管端在 `.restore-journal/<operationId>.json` 依次记录 `staged`、`swapping`、`swapped`、`verified`。覆盖前快照运行期间，来源备份不参与过期清理。交换前同步暂存内容、操作标记和安全备份，交换后同步双方父目录再推进日志。只有托管端明确返回已知的交换前拒绝码才直接解除占用。未知、截断或丢失的回执必须按原编号对账。
- 收到 `RESTORE_RECONCILIATION_REQUIRED` 时从 `details.operationId` 或仍为 `running` 的覆盖前快照取得操作编号。向原备份的 `POST R/backups/{backupId}/restore` 重发相同的覆盖确认和预演令牌，补传 `operationId`。该请求只核对操作日志、已发布仓库标记、默认分支、引用、LFS 和覆盖前快照，不重复交换。核实后按原操作编号更新默认分支、登记快照并解除占用。重复对账不会重复写审计。
- 如果没有日志、交换中断、回滚失败或核验不一致，保留占用并停写排查。备份现场后，核对日志中的操作、仓库和清单摘要、`staging/<operationId>`、`staging/<assetStage>`、当前裸仓的 `solomast-restore`、实际 HEAD 和 LFS、覆盖前快照及数据库记录。未核实前禁止清理暂存、手工清空占用或重新覆盖。

### 标准迁出

`GET R/export` 流式下载 `.tar.gz`，包含 `export-manifest.json`、`metadata.json`、普通分支和标签的 `repo.bundle`，以及这些分支和标签历史可达的 LFS 对象、调用者有权读取的有效附件。面板和托管端分别核对附件清单。仅有管理权限且无 `release` 权限的调用者看不到草稿摘要或草稿附件。已删附件、磁盘孤儿和不可达 LFS 不随包迁出。空仓没有 Git 包。解压后，可在独立环境用 `git clone repo.bundle restored` 和 `git -C restored fsck --full --strict` 验证 Git 历史。LFS 和附件需按目标服务要求另行导入。单次控制请求最长约 30 分钟，协作快照请求上限 32 MiB，迁出流上限 1 TiB。中断后丢弃残包并重新下载。

## 主机诊断与离线校验

- 仅 `super_admin` 可访问 `GET /api/v1/apps/solomast-git/diagnostics`。返回当前进程状态、原生 Git 版本、HTTP、SSH 与 LFS 开关、活动传输数、待核实推送数、卷总容量和可用字节数、钩子健康状态及检查时间。
- `solomast git status` 使用 `SOLOMAST_GIT_SOCKET` 读取同一份脱敏 JSON。无法连接时返回非零退出码。
- `solomast git doctor` 检查 Git 路径和版本、`SOLOMAST_GIT_ROOT` 的 `0700` 权限、存储标记、受管钩子、可用空间、已配置 SSH 主机私钥的 `0600` 权限和控制套接字。离线检查可取消设置 `SOLOMAST_GIT_SOCKET`，清单会明确标记跳过套接字。任一阻断项失败时返回非零退出码。
- `solomast git backup-verify <backupId>` 直接读取 `SOLOMAST_GIT_ROOT`，无需数据库或运行中的托管进程。校验会占用临时恢复空间。输出 JSON，完整性校验或恢复演练失败时返回非零退出码。独立备份介质请同时保留清单与校验文件。
