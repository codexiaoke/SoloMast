# SoloMast Windows 组网开发与测试交接

## 给 Windows Codex 的任务

> 请在 Windows 原生环境接手 SoloMast 内网穿透与虚拟组网。先读仓库根目录的 [AGENTS.md](../AGENTS.md) 和本文，核对基线，直接开发、补回归测试并实测。先跑通普通用户下的双网络转发和桌面操作，再验证管理员部署的 Helper 与 Wintun，最后验证双中继和可用的异地 P2P。遇到缺失的权限、设备或节点，标出对应未测项，继续完成其余任务。每项功能验证、检查差异后单独提交，最后按文末模板交接。不要上传凭据或擅自发布安装包。

**功能基线**为 `b81039f5a1a47525efcf50bd1a2b19aa0b5dd162`。从 [GitHub 仓库](https://github.com/codexiaoke/SoloMast/tree/main) 获取最新交接文档和代码。以下命令在 Windows PowerShell 中执行。

首次拉取时，在计划存放仓库的目录执行。保留 LF 换行，以便 Git Bash 直接运行构建脚本并应用补丁。

```powershell
git clone --config core.autocrlf=false --branch main https://github.com/codexiaoke/SoloMast.git SoloMast
if ($LASTEXITCODE -ne 0) { throw '克隆失败，请检查仓库地址和本机 Git 设置' }
Set-Location -LiteralPath ./SoloMast
```

已有仓库时直接进入仓库根目录，先核对 `git remote get-url origin` 指向 `codexiaoke/SoloMast`。以下步骤从 GitHub 获取基线并首次创建 Windows 开发分支，保留已有本地分支和提交。

```powershell
git status --short --branch
if (git status --porcelain) { throw '请先保留当前工作区的修改，或在新目录克隆' }
git fetch origin refs/heads/main:refs/remotes/origin/main
if ($LASTEXITCODE -ne 0) { throw '无法获取交接分支' }
git merge-base --is-ancestor b81039f5a1a47525efcf50bd1a2b19aa0b5dd162 origin/main
if ($LASTEXITCODE -ne 0) { throw '未确认组网基线，请核对远端分支和克隆深度' }
git switch --no-track -c feat/windows-mesh-validation origin/main
if ($LASTEXITCODE -ne 0) { throw '请核对已有工作分支，不要覆盖本地提交' }
git log -4 --oneline
```

继续已有开发时执行 `git switch feat/windows-mesh-validation`，核对当前分支与 `origin/main` 的差异。不要在两个目录同时启动同一账户的设备后台。

| 当前证据                                                                                                        | 还需 Windows 验证                                                    |
| --------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- |
| Mac 已交叉编译 Windows x64、ARM64 的 CLI、device、Helper 和相关 Go 测试程序。Windows 专用核心补丁已通过源码准备 | 原生构建和运行、命名管道、文件权限、服务、驱动、网卡和卸载           |
| Linux arm64 隔离环境跑通过双网卡及双中继。专用客户端在双中继延迟反转时切换两次，同一 TCP 连接持续回显           | Windows 多网并发、旧连接和新请求、故障接管与清理。Linux 时间仅供对照 |
| 双 NAT 隔离实验覆盖 UDP 中断和恢复。Mac 与 Ubuntu 同属局域网                                                    | 真实异地 NAT、私有 STUN 和中继。只使用明确指定的设备和节点           |

[需求与验收编号](./内网穿透与虚拟组网需求.md#验收场景) · [技术方案](./内网穿透与虚拟组网技术方案.md) · [面板、签发与中继部署](./组网设备端开发与验证.md#面板建网与自动授权) · [上游调研](./内网穿透与虚拟组网调研.md)

## 1. 先解决 Windows 测试入口

第一项可在没有第二台设备、没有管理员权限时开工。先复现失败再修复，优先改现有测试和平台适配。下表为源码中可见的差异，具体失败现象以原生运行记录为准。

| 入口                                                                                                                                                                   | 要做的事                                                                                                                                                                                                                                             | 验收证据                                                                                  |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| [设备管道](../internal/platform/deviceipc/socket_windows.go)、[路径测试](../internal/platform/deviceipc/path_test.go)、[CLI 测试](../cmd/solomast/device_pair_test.go) | `TestDevicePairCLI` 写死了 `/tmp` 和 Unix 套接字。改用项目已有的 `deviceipc.Path/Listen/Dial`。参照 `TestPerUserTransport`，给测试进程和子进程一致且唯一的测试用户名，保留实际令牌权限检查                                                           | 测试与日常后台互不连接。普通用户可访问自己的管道，外部管道路径被拒绝                      |
| [真实设备测试](../internal/httpapi/mesh_client_test.go)、[签发端](../internal/httpapi/mesh_issuer_test.go)、[中继](../internal/httpapi/mesh_relay_test.go)             | `startClient` 仍在 `/tmp` 等待 `device.sock`，子进程用最小 Unix 环境。改用平台临时目录、隔离管道和有超时的 `GET /v1/status`。核对 `USERNAME`、`SystemRoot`、`TEMP`、`TMP`、可执行文件名与清理逻辑。给退出等待设置上限，处理 Windows 不支持的中断方式 | Windows 上真实 CLI 到后台可收发，失败能退出，测试不误停其他进程。Unix 回归仍通过          |
| [双网回显](../internal/hostagent/local_networks_test.go)、[本机授权](../internal/hostagent/network_files_windows.go)                                                   | 核对 `.exe` 后缀、带空格和中文的路径、测试 TOML 中 Windows 反斜杠的转义。核对 NTFS 所有者与继承权限。复用生产的授权存取和命令构建                                                                                                                    | `TestWindowsGrantACL`、`TestTwoNetworksWithRealEasyTier` 真实执行，两张网分别返回各自内容 |
| [桌面主进程测试](../apps/desktop/src/main/modules/daemon/service.test.ts)、[Windows 平台](../apps/desktop/src/main/platform/win32.ts)                                  | 测试使用 `d.sock`。在 Windows 使用隔离的本地命名管道，保留响应校验。核对 CLI、桌面、device 对中文用户名的处理                                                                                                                                        | 主进程测试和真实 Electron 操作均有记录，退出桌面不终止独立后台                            |
| [服务端](../internal/helper/mesh_windows.go)、[路由检查](../internal/platform/meshspec/routes_windows.go)                                                              | 补 Windows 专属测试。覆盖授权副本权限、身份和程序路径、预检无副作用、冲突、服务停止和子进程回收。可复用的检查参考 [macOS 测试](../internal/helper/mesh_darwin_test.go)                                                                               | 普通权限测试与需真实服务的测试分开。特权用例明确选择运行，未执行就报告未测                |

不要为跑绿测试放宽管道校验、授权目录权限或路由保护。`TestNetworkDeviceTun` 是 Linux 专属用例，`TestNetworkRelayNode` 包含 Unix 通知。Windows 侧可保留 Linux 签发端和中继端，用 Windows 原生客户端做跨机验证。WSL 中运行的进程不能证明 Windows 服务和驱动可用。

## 2. 构建与第一轮检查

使用普通用户的原生 PowerShell，在仓库根目录执行。先核对 `go.mod`（Go 1.26.3）、`package.json`（Node.js 22 以上、pnpm 10.33.3）。每条原生命令检查 `$LASTEXITCODE`。以下 `$bin` 为本次独立构建目录，后续沿用同一个终端。

```powershell
go version
go env GOOS GOARCH CGO_ENABLED
node --version
pnpm --version
$bin = Join-Path $env:TEMP ('sm-mesh-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $bin | Out-Null
go build -trimpath -tags clientonly -o "$bin\solomast.exe" ./cmd/solomast
go build -trimpath -o "$bin\solomast-device.exe" ./cmd/device
go build -trimpath -o "$bin\solomast-helper.exe" ./cmd/helper
$cli = Join-Path $bin 'solomast.exe'
& $cli version
go test -count=1 -v ./internal/platform/deviceipc
go test -count=1 -short -v ./internal/hostagent -run 'Test(WindowsGrantACL|Network|Tunnel|DesktopTunnel|RelayQuality|RouteProjections|TunRequires)'
go test -count=1 -short ./cmd/solomast ./internal/hostagent ./internal/helper ./internal/platform/meshspec
pnpm install --frozen-lockfile
pnpm --filter @solomast/desktop-bridge test
pnpm --filter @solomast/desktop test
pnpm --filter @solomast/workbench test network.test.tsx
pnpm typecheck
pnpm build:desktop
```

确认 `GOOS=windows`。先保存失败项，修复后重跑。工具链支持竞态检测时加跑 `go test -race -count=1 -short ./internal/hostagent ./internal/helper ./internal/platform/deviceipc ./cmd/solomast`。逐条检查 `SKIP`、`[no test files]` 和 `no tests to run`。前端打包脚本 [stage-binaries.mjs](../apps/desktop/scripts/stage-binaries.mjs) 只准备 CLI 和 device。构建桌面成功后仍需单独准备 EasyTier、Helper 和 Wintun。

### 专用 EasyTier 核心

在有 MSVC、Windows SDK、Rust 1.95 MSVC 工具链、Protobuf 编译器和 Git 的原生构建环境中打开 **Git Bash**。仓库脚本和补丁保持 LF。已有 EasyTier 仓库可直接修改 `src`，只需包含锁定提交。每次给脚本一个不存在的绝对输出目录，`prepare` 和正式构建分开。

```bash
set -eu
src="$HOME/EasyTier-v2.7.2"
if [ ! -d "$src" ]; then
  git clone --depth 1 --branch v2.7.2 https://github.com/EasyTier/EasyTier.git "$src"
fi
git -C "$src" cat-file -e '2d5d1c9ee8538dbed4e3111f4f19e73a279a7d3c^{commit}'
unset CARGO_TARGET_DIR
work=$(mktemp -d "$HOME/sm-easytier-XXXXXXXX")
./integrations/easytier/build-windows-tun.sh "$src" "$work/prepare" prepare
./integrations/easytier/build-windows-tun.sh "$src" "$work/client" debug
cd "$work/client"
cargo build --locked -p easytier --bin easytier-cli --no-default-features --features management,cli,ring-crypto
./target/debug/easytier-core.exe --solomast-client-version
./target/debug/easytier-core.exe --solomast-managed-tun --version
./target/debug/easytier-cli.exe --version
cargo test --locked -p easytier-core --lib relay_quality
printf 'Windows binaries in %s\n' "$(cygpath -w "$work/client/target/debug")"
```

期望标识为 `solomast-relay-quality-v2`，管理网卡参数能被接受，核心与 CLI 对应 2.7.2。使用 [构建入口](../integrations/easytier/build-windows-tun.sh)，不要只套用单个补丁。将核对过的 `easytier-core.exe` 和 `easytier-cli.exe` 放到 `$bin`，与 device 同目录。普通转发不需要安装系统服务或驱动。正式交付另用不带 `debug` 的构建复测，并核对上游许可证、源码、构建说明及第三方组件分发条件。

## 3. 用普通账户验证转发

**先跑隔离测试。** 同一账户已有日常后台时，先完成第 1 节的隔离适配。`TestNetworkDeviceRoundTrip` 最后会调用 `device unbind`，必须确认 CLI 只连接临时后台。使用独立测试账户或测试虚拟机，不能把解绑操作发给日常后台。单独换配置目录不会改变 Windows 管道名。

```powershell
$env:SOLOMAST_TEST_EASYTIER_DIR = $bin
go test -count=1 -v ./internal/hostagent -run '^TestTwoNetworksWithRealEasyTier$'
```

这个用例只需 EasyTier 核心和 CLI，在本机回环启动两张网。再用隔离 PostgreSQL 17 和临时 HTTPS 面板跑完整审批链路。通过本机安全配置提供 `SOLOMAST_TEST_DATABASE_URL`，测试账号需要创建测试库的权限。不能使用生产库。测试夹具当前查找 `device`，部署的程序要求名为 `solomast-device.exe`，只在临时目录为测试准备副本。

```powershell
if (-not $env:SOLOMAST_TEST_DATABASE_URL) { throw '尚未配置隔离测试库' }
$env:SOLOMAST_TEST_MESH_CLIENT_DIR = $bin
Copy-Item -LiteralPath "$bin\solomast-device.exe" -Destination "$bin\device.exe"
go test -count=1 -v -timeout 5m ./internal/httpapi -run '^TestNetworkDeviceRoundTrip$'
```

在 [mesh_client_test.go](../internal/httpapi/mesh_client_test.go) 中将 Unix 的 `0600` 断言与 Windows 的文件所有者、访问控制列表（ACL）断言分开，不能直接删去权限验证。验证申请、核对、错误端口拒绝、一次性领取、安装回执、未授权网卡拒绝、两张网回显、断开和单网撤权。两个测试的预期内容分别是 `network-21/22` 和 `mesh-21/22`。

**再走真实桌面与 CLI。** 在没有其他 SoloMast 后台的专用测试账户里，启动前设置以下变量。`pnpm dev:desktop` 会占用终端。另一个普通权限终端使用相同的 `$bin`、`$cli` 和 `SOLOMAST_CONFIG_DIR`。如果检测到已有后台，Electron 会复用它，单独设置 `SOLOMAST_DEVICE_BIN` 不会替换运行中的程序。

```powershell
$env:SOLOMAST_CONFIG_DIR = Join-Path $bin 'test-profile'
$env:SOLOMAST_DEVICE_BIN = Join-Path $bin 'solomast-device.exe'
Get-Process -Name solomast-device,device -ErrorAction SilentlyContinue | Select-Object Id,Path
pnpm dev:desktop
```

在「设置 → 客户端」连接指定测试面板并启用开发机通道。在「运维 → 内网穿透 → 工作空间网络」选择测试网。每张网单独申请，完成上一张的领取后再申请下一张。回环测试端口举例用 18080、18081，先确认未占用。

```powershell
& $cli device status
& $cli mesh request
# 在面板完成邀请后继续，核对输出后逐条执行
$ticket = Read-Host '本次测试邀请编号'
& $cli mesh inspect $ticket 18080
& $cli mesh join $ticket 18080
& $cli mesh ls
$id = Read-Host '本次连接的实例 UUID'
& $cli mesh connect $id --observe
& $cli mesh ls
curl.exe --noproxy "*" --max-time 5 --fail http://127.0.0.1:18080/
& $cli mesh disconnect $id
```

只在受信单用户测试机打开 `--observe`，它允许本机进程访问临时管理接口。示例要求授权目标是测试 HTTP 回显服务。其他协议改用相应业务客户端核对内容。`listening` 仅说明本机端口已监听。让两张网同时在线，分别核对内容，桌面断 A 后 CLI 验 B，再反向操作。退出桌面后继续验证后台连接。重新启动桌面后列表应与 CLI 一致。已手动断开的网络不得自行恢复。

**临时预览另测。** 在本机回环地址的 5173 端口启动自建测试站点，使用本次构建的 CLI 跑 `solomast preview 5173`、`solomast preview ls`、`solomast preview stop <id>`，确认默认只登记本机。现有 [frp 发布链路](../internal/hostagent/frp_preview.go) 使用 `unix_domain_socket`，Windows 兼容性待验证。优先在隔离环境配合项目指定的 frp 版本复现 `TestPreviewWithRealFRP`。没有受管测试网关和发布授权时不做公网发布。不得通过取消访问验证或直接暴露源站来绕过不兼容。

## 4. 管理员部署与虚拟网卡真机测试

**开发任务**。`deploy/desktop/` 目前只有 macOS 模板。为 Windows 补可重复执行的安装、检查和卸载流程，优先复用现有 Go Helper 和服务控制管理器。安装前检查既有服务、文件归属和版本。只在获准的测试机操作，遇到其他安装或活跃使用者时保留现场，转到干净虚拟机。记录本次新增项，失败能回退。普通用户继续运行 Electron、device 和 CLI。

| 项目       | 必须满足的约定                                                                                                                                                                                                                                                                                                                  |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 机器目录   | `%ProgramFiles%\SoloMast\Mesh`。放入 `solomast-helper.exe`、`solomast-device.exe`、专用 `easytier-core.exe`、匹配架构的可信 `wintun.dll`。同时测试转发观测时放入配套 `easytier-cli.exe`。普通用户只能读和执行程序，不能替换目录或文件                                                                                           |
| 网卡服务   | 服务名 `SoloMastMesh`，账户 `LocalSystem`。程序使用带双引号的完整路径，唯一参数 `mesh`。必须由服务控制管理器启动，直接双击不会运行服务                                                                                                                                                                                          |
| 用户与管道 | 普通用户管道 `\\.\pipe\solomast-device-<规范化用户名>`。网卡服务管道 `\\.\pipe\solomast-mesh-tun`。Helper 按客户端进程 ID、令牌用户 SID 和机器目录下 `solomast-device.exe` 的路径复核                                                                                                                                           |
| 本机批准   | 机器目录下 `private` 关闭继承，目录及文件所有者为 Administrators 或 SYSTEM，访问项只允许这两个主体。`private\account` 仅写实际普通测试用户的 SID，纯文本无 BOM。用该用户的 `whoami.exe /user` 确认，不能误填提权账户 SID                                                                                                        |
| 授权副本   | 面板邀请明确允许网卡。普通账户原件位于 `<配置目录>\device-state\network-grants\mesh-<UUID>.json`，默认配置目录是 `%APPDATA%\SoloMast`。管理员在本机核对授权范围后，把同一份授权作为独立文件放入 `private`，同名且权限符合上一行。拒绝软链接、硬链接及可重定向路径。不得打印凭据、用普通账号可写的文件替代批准或自动批准所有网络 |

**检查批准文件的处理**。当前 `approvedFile` 做文件类型、大小和 ACL 检查，未显式检查硬链接数量。先在隔离目录用无敏感信息的测试文件复现，再补足安装与运行时缺失的检查和回归用例。

**切换到机器目录的后台**。先断开本次测试连接，关闭测试桌面，正常停止本次测试后台并确认进程退出。保持原测试配置目录，设置 `$env:SOLOMAST_DEVICE_BIN = Join-Path $env:ProgramFiles 'SoloMast\Mesh\solomast-device.exe'`，再启动桌面。用管理员终端只读检查服务及 ACL。SID 和下面的系统快照只供本机核对，勿原样粘贴到报告。

```powershell
$meshRoot = Join-Path $env:ProgramFiles 'SoloMast\Mesh'
Get-CimInstance Win32_Service -Filter "Name='SoloMastMesh'" | Select-Object Name,State,StartName,PathName
Get-Process -Name solomast-device -ErrorAction SilentlyContinue | Select-Object Id,Path
Get-Acl -LiteralPath "$meshRoot\private" | Format-List Owner,AreAccessRulesProtected,AccessToString
Get-ChildItem -LiteralPath "$meshRoot\private" -File | Get-Acl | Format-List Owner,AccessToString
```

**先预检，再连接**。选两段与本机、另一张网、VPN 和容器路由均不重叠的私有 IPv4 `/24`。不要为了通过检查关闭 VPN、删除其他路由或放宽系统防火墙。用普通权限执行，`$id` 取自本次 `mesh ls`。先记录基线，预检、连接和断开后重复记录并对比。

```powershell
function Get-SoloMastMeshSnapshot {
    Get-NetIPAddress -AddressFamily IPv4 | Select-Object InterfaceIndex,InterfaceAlias,IPAddress,PrefixLength
    Get-NetRoute -AddressFamily IPv4 | Select-Object InterfaceIndex,DestinationPrefix,NextHop
    Get-DnsClientServerAddress | Select-Object InterfaceIndex,AddressFamily,@{Name='ServerAddresses';Expression={$_.ServerAddresses -join ','}}
    Get-Process -Name easytier-core -ErrorAction SilentlyContinue | Select-Object Id,StartTime
}
$before = Get-SoloMastMeshSnapshot
& $cli mesh doctor $id
if ($LASTEXITCODE -ne 0) { throw '先定位预检返回的阻塞原因' }
$checked = Get-SoloMastMeshSnapshot
Compare-Object $before $checked -Property InterfaceIndex,InterfaceAlias,IPAddress,PrefixLength,DestinationPrefix,NextHop,AddressFamily,ServerAddresses,Id,StartTime
& $cli mesh connect $id --tun
& $cli mesh ls
Get-SoloMastMeshSnapshot
```

- `doctor` 不占用网段、不创建网卡、不启动核心、不探测对端。桌面勾选「使用虚拟网卡」后点「检查网卡环境」，修改网络或 UDP 选项后结果应失效。`ready` 不保证驱动能加载或业务可达。`--tun` 和 `--observe` 互斥。
- 核对新接口名为 `sm` 加去掉连字符的实例 UUID 前 12 位，接口已启用，授权 IP 与预期 `/24` 路由的接口索引一致。通过**目标虚拟 IP 和获准服务端口**验证业务，不能用原来的回环转发端口代替。有第二台授权设备时验证双向服务，并核对非授权目标仍受限。
- 执行 `& $cli mesh disconnect $id`，比较 `$before` 和新快照。再逐项验证移除本地批准副本、授权到期、测试后台退出、停止 Helper 和测试核心异常退出。确认对应进程、网卡、路由和临时配置被回收。每次只改变一个条件。单网操作时另一张网继续可用，停整台 Helper 时其管理的网卡应全部退出。
- 重启、升级和卸载单独验证。记录防火墙规则和 DNS 的前后差异。专用构建不应自动添加放行规则。卸载只清理本次创建的服务、程序和测试副本，保留原有安装、其他用户数据及共享驱动。测试结束在面板撤销测试授权，分别确认签发端回执和本机实际连通性。

### 预检失败时从哪里查

| 返回值                                                         | 定位顺序                                                                                                  |
| -------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| `disabled`、`invalidGrant`、`expired`、`notApproved`、`noStun` | 先核对角色、当前面板、对应实例、到期时间、`allowTun`、私有 /24 和本次授权里的 STUN 列表                   |
| `busy`、`routeConflict`、`routesUnavailable`                   | 同一实例或网段的占用、现存接口、VPN 与路由读取。设备端在拨号 Helper 前就会检查冲突                        |
| `helperOffline`、`helperRejected`                              | 服务状态、命名管道、实际发起进程路径和用户 SID、双方版本。不要把超时当作已获批准                          |
| `localApprovalMissing`                                         | 检查 `private` 里同名副本的所有者、权限、内容与期限。Helper 根据结构化授权摘要比对，不能手工改过期时间    |
| `coreMissing`、`tunMissing`                                    | 检查机器目录中的专用核心和 `wintun.dll`。文件存在但连接失败时，再查架构、实际加载、进程退出和路由就绪情况 |

实现入口为 [设备预检](../internal/hostagent/network_check.go)、[本机租约](../internal/hostagent/network_tun_client.go)、[Helper 审批与会话](../internal/helper/mesh.go)、[核心生命周期](../internal/helper/mesh_core.go) 与 [网卡判定](../internal/platform/meshspec/routes.go)。当前 Helper 等待就绪的窗口为 6 秒。首装失败时先测驱动、地址和路由分别出现的时间，再判断是否调整等待逻辑。

## 5. 双中继和异地验收

| 场景            | 操作与通过条件                                                                                                                                                                                                                                                                                                         |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| V1–V3 多网隔离  | 同时使用两张网。验证重复入网、过期、单网撤权、同网段和已有 VPN 冲突。拒绝后无新增网卡、监听和残留路由。仅转发模式下确认仅指定服务在回环监听                                                                                                                                                                            |
| R1 故障接管     | 在独立测试拓扑断开直达路径，核对实际中继和业务内容。依次停当前中继、停全部、恢复一台、恢复直达。全停且无直达时应不可达，直达恢复后停中继不应打断业务                                                                                                                                                                   |
| R2 两台中继在线 | 在测试转发段给当前中继收发各加 40 毫秒延迟，约 2 秒后恢复，确认没有因短时抖动切换。再持续加延迟，确认切换，立刻反转，观察冷却和切回。两次切换期间持续核对同一 TCP 连接及新请求。再停在用中继，确认故障接管不等冷却且不增加质量切换计数                                                                                 |
| V4 异地 P2P     | 需要位于不同外网的两台获准设备、2 至 8 个不同且可达的私有 STUN IPv4 端点和可用中继。双方使用新授权并显式选择 UDP 直连。转发端用 `mesh connect <UUID> --observe --p2p`，网卡端用 `--tun --p2p`。核对直连、仅测试链路短暂中断、持续中断回落、解除后恢复。记录实际传输协议，单跳只能证明直达，不能单凭它判定 UDP 打洞成功 |

R2 需要在两台中继都已确认监听后再邀请设备。`mesh ls` 中记录 `path/hops/relay`、`quality/switches/onward` 和时间。当前策略要求同一对连接 5 组新样本跨越至少 4 秒，每组同时改善至少 20 毫秒与 20%，切换后冷却 20 秒。`onward=false` 表示只比较前段。路径约每 2 秒采样，可能跳过 `switched` 瞬时状态。以真实下一跳、计数变化和业务内容为准。记录故障到业务恢复和故障到路径确认两种耗时。不要把 Linux 实测时间当作 Windows 必达指标。

[故障脚本入口](../internal/httpapi/mesh_relay_test.go) 与 [质量测试入口](../internal/httpapi/mesh_quality_test.go) 可复用。若要在 Windows 本机启动整个测试拓扑，还需准备 `mesh-relay.exe` 并解决 [中继密钥文件检查](../cmd/mesh-relay/process.go) 依赖 Unix 权限位的问题。不能把网络主密钥或数据库连接串下发给普通测试客户端。已有 Linux 服务端时优先使用 Windows 客户端访问批准的测试拓扑，单独标注服务端平台。

```powershell
# 仅在已完成测试隔离和中继平台适配的本机实验环境运行
go build -o "$bin\mesh-relay.exe" ./cmd/mesh-relay
$env:SOLOMAST_TEST_RELAY_QUALITY = '1'
go test -count=1 -v -timeout 5m ./internal/httpapi -run '^TestNetworkRelay(Quality|Failover)$'
```

## 6. 提交和回传

修复缺陷先补可复现用例。已有功能按正常入口复测。检查 `git diff --check`、`git diff --cached --check` 和暂存差异，每个功能单独用英文 Conventional Commit 提交。不要提交生成的授权、运行目录、二进制、证书、完整日志或个人配置。测试报告只保留脱敏结果，删除申请码、邀请编号、凭据、密钥、真实地址和个人标识。保留有问题的测试条件和原始耗时。

```text
Windows 版本 / 架构 / 实机或虚拟机 / 普通权限或管理员
起始提交 / 交付提交 / EasyTier 版本标识 / Wintun 来源与版本
开发项、复现步骤、修复、回归测试
逐项结果（通过 / 失败 / 未测），附执行命令和跳过原因
场景 | 操作时间 | 前后路径 | 业务响应 | 原 TCP 是否重连 | 恢复耗时 | 计数与原因
退出后的服务、进程、网卡、路由、DNS、防火墙和测试授权清理情况
仍缺哪些设备、权限或测试环境
```

交接前核对本轮提交和差异。用户授权推送后，将工作分支推送到 GitHub，回报分支链接、最终提交和脱敏测试结果。不要直接改写远端 `main` 或强制推送。

```powershell
git status --short --branch
git log --oneline origin/main..HEAD
git diff --check origin/main...HEAD
```

确认当前分支为 `feat/windows-mesh-validation` 后，使用 `git push -u origin feat/windows-mesh-validation`。若没有推送权限，保留本地提交并说明阻塞原因。
