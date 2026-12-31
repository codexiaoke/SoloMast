# SoloMast Agent 工程硬规则

自托管项目、Agent 与设备工作台。单仓库技术栈：Go 1.26（`module solomast`）、PostgreSQL 17、React 19、TypeScript、Electron（`electron-vite` + `electron-builder`）。
涉及产品边界或架构变更前，先查阅 `docs/PRD.md`、`docs/整体架构与技术栈.md`、`docs/Go服务架构设计.md`、`docs/开发环境与工程规范.md` 与 `docs/代码规范.md`；若需求有变，先改 `docs/` 再写代码。

## 架构与强边界

- **架构风格**：战略 DDD 限界上下文 + Go 务实垂直分包（`internal/<domain>/` + `internal/<domain>/pgstore/`）。严禁 Java 式多层 `entity/vo/po/assembler` 套娃，严禁新建 `utils/`、`common/`、`models/` 大杂烩包。业务域包随里程碑按需创建，不提前建空壳。
- **Go `depguard` 四条红线**：
  1. 业务域根包（`internal/<domain>`）严禁导入 `chi`、`pgx`、`river`、`internal/httpapi/generated` 或任何 `*/pgstore`。
  2. `internal/<A>/pgstore` 严禁导入 `internal/<B>/pgstore`（禁止跨模块直接改表）。
  3. `cmd/device`、`cmd/helper`、`internal/hostagent`、`internal/helper` 严禁导入 `pgdb`、`pgx`、`river`、`migrations` 或任何主面板业务域包。
  4. `internal/platform/*` 严禁反向导入业务域包或 `httpapi`。
- **前端（`packages/workbench`）**：Feature-First + 一页一目录（`features/<domain>/pages/<page>/` 按需拆 `index.tsx`、`use-*-page.ts`、`sections/`、`dialogs/`、`columns.tsx`，不建空目录）。
  - 行数红线：`routes/*.tsx <= 60`；`pages/<page>/index.tsx <= 150`（硬上限 200）；普通组件/区块/弹窗 `<= 200`（硬上限 300）；避免无意义的 `< 30` 行碎文件（舒适区间 50–250）。
  - 导入红线：`routes/` 仅从 `features/<domain>/index.ts` 导入；禁止跨 feature 深层导入；禁止 `pages/A` 导入 `pages/B`；`shared/` 与 `core/` 严禁反向导入 `features/` 或 `routes/`。
  - 状态隔离：服务端数据 100% 走 TanStack Query（Query Key 强制 `[workspaceId, domain, ...]`，切空间/登出/撤权时整树清缓存）；URL 参数走 TanStack Router + Zod；Zustand 仅存纯本地 UI 状态。
- **Electron（`apps/desktop`）**：`main/` 按职责分层与领域模块化组织（`app/` 外壳、`platform/` 跨 OS 适配、`core/` 基础设施、`network/` 本地受控代理与 TOFU、`modules/` 可插拔业务模块、`ipc/` 薄校验网关与分域 `handlers/`），禁止无边界平铺大文件；`preload/index.ts` 极薄白名单；`renderer/` 零业务页面副本，直接挂载 `@solomast/workbench`。
  - 强制参数：`contextIsolation: true`、`sandbox: true`、`nodeIntegration: false`、`webSecurity: true` + 严格 CSP。
  - 所有 IPC 必须经 `ipc/registry.ts` 统一注册（`senderFrame` 来源校验 + `@solomast/desktop-bridge` 分域 Zod 运行时校验 + 脱敏错误）。严禁暴露原始 `ipcRenderer`、通用 Shell/任意路径读写或向插件沙箱暴露 IPC。Electron 不养数据库隧道或 `frpc`（由独立 Go `device` 服务管理）。详细信息见 `docs/客户端设计与架构.md`。

## 契约、数据与生成代码

- **契约与迁移先行**：先改 `contracts/openapi/v1/`（`camelCase` JSON，`/api/v1`）或追加 `internal/migrations/000XXX_*.sql`，再跑 `make gen`。已发布迁移脚本严禁原地修改。
- **PostgreSQL 按业务域分 Schema**：严禁将业务表或队列内部表放入 `public`（`public` 仅保留 Goose 迁移元表 `goose_db_version`）。每个 Go 业务域独占同名 Schema（`access`、`projects`、`harness`、`agents`、`system`，后续模块按域新增），River 队列独占 `river` Schema；所有 `queries.sql` 与迁移脚本必须使用显式 `schema.table` 限定名，`sqlc.yaml` 强制开启 `omit_unused_structs: true`。
- **严禁手改生成目录**：`internal/httpapi/generated/`、`internal/*/pgstore/dbgen/`、`packages/api-client/src/generated/`。
- **主键与租户隔离**：统一使用带业务前缀的 Base32 UUIDv7 TypeID（`TEXT`，如 `wks_`、`prj_`、`idea_`、`opr_`、`dev_`）与 `TIMESTAMPTZ`（UTC）。所有多租户表及读写 SQL 必须显式带 `workspace_id` 过滤。

## Go 工程与安全铁律

- `cmd/*/main.go` 保持极薄（`main` -> `run(ctx)`）；禁用 `init()`；依赖在 `main.go` 显式 `New(...)` 组装，不用魔法 DI 框架。
- 短事务（`store.InTx`）：事务内严禁调用 HTTP、设备、LLM 或大文件 IO；多资源按稳定 ID 升序加锁；异步副作用同事务 `river.InsertTx` 入队，队列载荷严禁放明文密钥。
- 错误只处理一次：用 `fmt.Errorf("action: %w", err)` 简洁包装（禁堆砌 `"failed to"`），领域层绝不“既打日志又返回 error”；仅在最外层边界（`httpapi`、`mcp`、`worker`）用 `log/slog` + `internal/platform/redact` 打一次脱敏日志并映射为安全 `apperr`，严禁向客户端暴露 SQL、堆栈或密钥。
- 禁止使用 `http.DefaultClient`（必须显式超时与响应体上限）；禁止启动无生命周期管理的野 goroutine。

## 语言、注释与提交规范

- `README.md` 默认使用英文，简体中文版为 `README.zh-CN.md`。`docs/` 和 `AGENTS.md` 使用中文。**代码标识符、Godoc、TSDoc、SQL/行内注释与 Conventional Commits（`<type>(<scope>): <summary>`）统一纯英文**。
- **注释只写 Why，不写 What**：导出 Go 符号必写符号名开头的 Godoc；`@solomast/desktop-bridge` 与 `shared/`、`features/*/index.ts` 公共导出必写 TSDoc；加锁顺序、权限复核时机、非显而易见 `useEffect`、跨模块缓存失效与 Electron 安全拦截必写行内 Why 注释。禁用裸 `TODO`（须写 `TODO(v1.1):` / `TODO(#id):`）及裸 `//nolint`、`// biome-ignore`、`@ts-expect-error`（须写规则名与原因）。

## 常用命令与并行协作

- 启动本地 PG 17（开发库 `:5439`，内存测试库 `:5440`）：`docker compose -f compose.dev.yaml up -d`
- 代码生成 / 单元单测 / 全量测试 / 完整门禁：`make gen` | `make test-unit` | `make test` | `make check`
- 集成测试正常参与编译，通过 `SOLOMAST_TEST_DATABASE_URL` 与 `testing.Short()` 控制（禁用 `//go:build integration`）；测试统一用 `testing` + 表格驱动 + `google/go-cmp` + `-race`。
- 多 Agent 并行开发必须使用独立 Git worktree / 分支，并在合入阶段统一协调 `contracts/openapi/v1/` 与 `internal/migrations/` 序号。
