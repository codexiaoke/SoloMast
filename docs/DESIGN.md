---

name: "SoloMast"
formatVersion: 1
cssPrefix: "sm"
defaultTheme: "dark"
baseline: "console-dense"
knobs:
density: "compact"
radius: 1
neutral: "cool"
accent: "#5E6AD2"
contrast: "standard"
motion: "restrained"
---

# SoloMast 前端设计系统规范（v1.0）

> 本文档为 SoloMast Web 工作台（`packages/workbench`）的视觉、布局、图表与组件单一真源。底层 Token 底座位于 `packages/workbench/src/app/theme/theme.css`，视觉扩展层位于 `packages/workbench/src/app/theme/overrides.css`，二者通过 `packages/workbench/src/app/styles.css` 统一接入 Tailwind CSS v4。

## 1. 设计语言与视觉哲学

SoloMast 面向独立全栈开发者（OPC）与小团队，定位为**自托管项目、外部 Agent 与多设备运行控制面**。视觉风格融合 Linear 2026 Workbench 的立体冷静、Vercel Observability 的精密图表表达与 Railway 的基础设施纵深感：

1. **四级表面材质与顶部高光边**：深色模式默认优先，通过底壳、侧栏、悬浮主舞台、浮雕模块四级低彩度冷灰阶拉开纵深，辅以 `1px` 发丝半透明边框和顶部极微弱高光边（`inset 0 1px 0`）塑造精密硬件质感；浅色模式提供同等层次的冷石白配纯白画布。
2. **黑白高对比主操作 + 外科手术式信号色**：主操作按钮采用黑白高对比（深色雪白底黑字 / 浅色黑曜石底白字），克制压住页面视觉噪声；青、靛蓝、琥珀、翠绿、珊瑚红仅用于项目图标圆角块、状态徽记、Diff 增删行、10 段断点轨与监控脉搏异常窗。
3. **一屏一形态，按高频任务组织空间**：
   - **跨项目总览（`/`）**：不对称双焦决策台（左上 5 列属性条 + Before/After 预演聚光灯；右上 24 小时集群延迟脉搏面积图 / 7 日吞吐堆叠柱图与 4 节点 mTLS 拓扑）+ 下方 2×2 项目浮雕卡与右侧待决/今日安排切换栏。
   - **想法池（`/ideas`）与审批/任务中心（`/operations`）**：桌面宽屏采用常驻左右分栏（左队列、右沉浸式调研报告/预演 Diff/10 步断点恢复台），手机端自动收敛为全屏抽屉。
   - **项目详情（`/projects/$projectId`）**：无框编辑流交接简报 + 5 列属性条 + 悬浮项目记忆追加器 + 右侧外部 Agent 授权余量条与节点资源负载趋势图。
   - **统一操作时间线（`/timeline`）**：7 日操作吞吐柱状图 + 水平因果链路节点流 + 脱敏审计摘要 + 单步通知重试。
   - **登录与 TOTP（`/login`）**：精密点阵画布 + 顶部柔和靛蓝晕光 + 强制 HTTPS 安全入口标识 + 3+3 分组 6 位验证器动态码。

## 2. 当前生效色表（单一真源）

下表列出 `theme.css` 与 `overrides.css` 合并后的最终生效语义变量。业务组件与页面**严禁散落写死 `#hex`、`rgb()` 或颜色关键词**，一律消费以下变量。

| 语义变量                                 | 浅色生效值                     | 深色生效值                        | 用途说明                                     |
| ---------------------------------------- | ------------------------------ | --------------------------------- | -------------------------------------------- |
| `--sm-bg-shell`                          | `#ECEFF4`                      | `#060709`                         | 最外层工作台底壳                             |
| `--sm-bg-rail`                           | `#E8ECF2`                      | `#07080B`                         | 左侧 48px 全局图标轨                         |
| `--sm-bg-sidebar`                        | `#F4F6FA`                      | `#0B0C10`                         | 224px 上下文侧栏                             |
| `--sm-bg-stage`                          | `#FFFFFF`                      | `#101116`                         | 悬浮圆角主舞台画布                           |
| `--sm-bg-well`                           | `#F3F5F9`                      | `#0D0E13`                         | 内凹区块（分栏列表、图表底槽、输入框）       |
| `--sm-bg-pill`                           | `#F1F4F9`                      | `#1A1D25`                         | 属性胶囊、次级按钮底色                       |
| `--sm-bg-elevated`                       | `#FFFFFF`                      | `#15171D`                         | 弹窗、右侧抽屉、锚定浮层表面                 |
| `--sm-text`                              | `#14171F`                      | `#F2F4F8`                         | 主要正文与标题（对比度 ≥ 12:1）              |
| `--sm-text-muted`                        | `#525866`                      | `#98A0B0`                         | 次要说明、时间戳、辅助标签（对比度 ≥ 5.2:1） |
| `--sm-cta-bg` / `--sm-cta-fg`            | `#14171F` / `#FFFFFF`          | `#F3F5F8` / `#0B0C10`             | 黑白高对比主操作按钮                         |
| `--sm-focus-ring`                        | `#4F46E5`                      | `#818CF8`                         | 全局统一键盘焦点环（双主题均 ≥ 4.5:1）       |
| `--sm-hairline` / `--sm-hairline-strong` | `rgba(15,23,42,0.08)` / `0.13` | `rgba(255,255,255,0.07)` / `0.13` | 1px 列表分隔线 / 容器边框                    |
| `--sm-tint-emerald-fg`                   | `#047857`                      | `#6EE7B7`                         | 健康、在线、预演通过、新增 Diff              |
| `--sm-tint-amber-fg`                     | `#92400E`                      | `#FBBF24`                         | 待审批、待核实、同步提醒、frp 告警           |
| `--sm-tint-coral-fg`                     | `#B91C1C`                      | `#FCA5A5`                         | 高危生产、中断失败、删除 Diff、紧急停权      |
| `--sm-tint-indigo-fg`                    | `#434BB0`                      | `#A5B4FC`                         | 外部 Agent 身份、进度弧、选中指示线          |
| `--sm-tint-cyan-fg`                      | `#0369A1`                      | `#7DD3FC`                         | 吞吐/网络项目标识与次级数据曲线              |

## 3. 排版、间距与动效系统

- **无衬线字体栈**：`system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif`（零外部字体加载抖动）。
- **等宽字体栈**：`ui-monospace, SFMono-Regular, "SF Mono", Menlo, Monaco, Consolas, "PingFang SC", "Microsoft YaHei", monospace`，统一配合 `font-variant-numeric: tabular-nums` 用于 TypeID（`prj_`、`opr_`、`tsk_`、`idea_`）、主机名、分支、Diff、延迟与数字指标。
- **字阶与行高**：辅助 `12px`、密集列表 `13px`、正文 `14px`（中文行高 `22px`，英文 `20px`）、小标题 `15px`、中标题 `18px`、页面标题 `22px`、展示数字 `32px`。**含中文文本严禁设置负 `letter-spacing`**。
- **间距与控件阶梯**：间距 `4 / 6 / 10 / 12 / 16 / 20 / 28 / 40px`；控件高度 `24px (sm)` / `28px (md)` / `32px (lg)`；圆角 `4 / 6 / 8 / 12 / 9999px`；桌面可点击热区 ≥ `24×24px`，手机端底栏及关键审批按钮 ≥ `40–44px`。
- **动效纪律**：状态切换 `120ms`（`--sm-ease-standard`），浮层与抽屉进出 `180ms`（`--sm-ease-enter` / `--sm-ease-exit`），按钮按压缩放 `scale(0.98)`；系统开启 `prefers-reduced-motion: reduce` 时全部过渡时长归零、缩放归 `1`。

## 4. 三层外壳与响应式断点

| 视口宽度                         | 外壳结构                                                                             | 详情与分栏行为                                                                          |
| -------------------------------- | ------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------- |
| **宽屏桌面（`≥ 1024px`）**       | `52px` 全局主域轨 + `216px` 上下文侧栏 + 圆角悬浮主舞台                              | 总览 7:5 不对称双列；想法池与审批/任务中心常驻 `364px + 1fr` 左右分栏                   |
| **窄屏桌面（`768px – 1023px`）** | `52px` 主域轨 + 抽屉式二级菜单 + 主舞台                                              | 总览与项目详情收拢为单列纵排；顶栏菜单键展开当前域导航抽屉                              |
| **手机响应式（`< 768px`）**      | 顶栏汉堡抽屉 + 无外框全幅主画布 + `58px` 底部 4 域 Dock（工作台 / 项目 / AI / 运维） | 审批与任务列表点击展开全幅底部/侧滑抽屉，底栏按钮 ≥ `42px` 且将「拒绝」隔离于左侧防误触 |

## 5. 数据可视化与图表规范

所有图表收归 `packages/workbench/src/shared/components/charts/`，基于纯语义变量与响应式 SVG 实现，零外部重型图表依赖，支持鼠标悬停与键盘聚焦读取精确数值：

| 图表组件                     | 文件位置                                                | 业务承载与交互能力                                                                                                   |
| ---------------------------- | ------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| **`LatencyPulseChart`**      | `shared/components/charts/latency-pulse-chart.tsx`      | 24 小时集群延迟面积折线图，带水平参考线、异常告警高亮窗（如 `21:18` frp 重连峰值）、实时悬停十字准星与点击跳转时间线 |
| **`ActivityBarChart`**       | `shared/components/charts/activity-bar-chart.tsx`       | 近 7 日操作吞吐堆叠柱状图（部署 / Agent 回报 / 审批拦截），支持逐日悬停明细与按日筛选联动                            |
| **`ResourceTelemetryChart`** | `shared/components/charts/resource-telemetry-chart.tsx` | 单机 2C2G 宿主 CPU 与内存多曲线趋势图，带 80% 自适应保护虚线阈值（对应 PRD 7.13）及系列显隐切换                      |
| **`ProgressRing`**           | `shared/components/charts/progress-ring.tsx`            | 高对比度项目完成率 SVG 圆环，带完整可访问名称（已完成/总数/百分比）                                                  |
| **`StepSegmentBar`**         | `shared/components/charts/step-segment-bar.tsx`         | 10 步骤断点恢复分段进度轨（绿已完成 / 红失败 / 琥珀已检待续 / 靛蓝执行中）                                           |
| **`DistributionBar`**        | `shared/components/charts/distribution-bar.tsx`         | 水平占比分段条，用于想法调研分布与项目任务状态占比                                                                   |

## 6. 共享组件清单与目录映射

| 层级     | 目录                            | 核心公开组件 / Hook                                                                                                                                                                                             |
| -------- | ------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 主题层   | `src/app/theme/`                | `theme.css`（工具生成，不手改）、`overrides.css`（视觉扩展层）、`tokens.json`                                                                                                                                   |
| 图标层   | `src/shared/components/icons/`  | `glyphs.tsx`（全站统一 1.5px 线性 SVG 图标，禁用 emoji 与单字方块头像）                                                                                                                                         |
| 原语层   | `src/shared/components/ui/`     | `Button`、`Badge`、`PropPill`、`Squircle`、`SurfaceCard`、`PropertyStrip`、`SegmentedControl`、`DiffViewer`、`CompareWells`、`TotpCodeInput`、`PopoverSelect`、`DatePicker`、`Drawer`、`Modal`、`ToastViewport` |
| 图表层   | `src/shared/components/charts/` | `LatencyPulseChart`、`ActivityBarChart`、`ResourceTelemetryChart`、`ProgressRing`、`StepSegmentBar`、`DistributionBar`                                                                                          |
| 外壳层   | `src/shared/components/layout/` | `AppShell`、`CommandPalette`、`PageShell`、`SplitWorkbench`                                                                                                                                                     |
| 本地状态 | `src/shared/hooks/`             | `useRefreshModeStore`（5 种刷新模式）、`useThemeModeStore`（深浅色）、`useToastStore`（含撤销回调）                                                                                                             |

## 7. 表单、可访问性与工程铁律

- **零原生丑控件**：严禁使用原生 `<select>`、`<datalist>`、`<input type="date|time|color|file|number">` 及默认外观 checkbox/switch；所有受约束表单设置 `noValidate`，由 Zod 校验并展示字段下行内红字提示，聚焦错误输入框时焦点环同步切为红色。
- **单一焦点环**：搜索框与组合输入盒在外层 `:focus-within` 绘制单层焦点环，内部裸 `<input>` 移除默认轮廓，禁止双层套框。
- **前端架构边界（同步 `docs/代码规范.md` 第 4 节）**：
  - `routes/*.tsx` ≤ 60 行，仅从 `features/<domain>/index.ts` 导入；
  - `pages/<page>/index.tsx` ≤ 150 行（硬上限 200），普通组件/区块 ≤ 200 行（硬上限 300）；
  - 服务端数据 100% 经 TanStack Query v5 管理（Query Key 强制 `[workspaceId, domain, ...]`），Zustand 仅存纯本地 UI 偏好；
  - `shared/` 与 `core/` 严禁反向导入 `features/` 或 `routes/`；`features/A` 严禁深层导入 `features/B/*`。

---

## 8. v1.0 全量功能信息架构（真·双栏上下文工作台）

采用大厂多子系统控制台范式（Linear 紧凑视觉密度 + 1Panel 2–4 字直白短菜单命名）：**左侧 1 级主域栏（`52px`）只放 5 个互斥业务大域，点击 1 级大域立即切换 2 级上下文侧边栏（`216px`，`30px` 紧凑行高，可折叠）为该大域的专属导航，两栏零重复、二级菜单与页内无重复 Tab**，并自动记忆每个大域上次停留的子页。

| 1 级大域（`52px` Rail）               | 激活后的 2 级上下文侧边栏（`216px`）                                                   | 路由映射                                                                                      |
| ------------------------------------- | -------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| **1. 工作台**（默认入口，含告警角标） | 概览、我的日程、审批中心、后台任务、操作时间线                                         | `/`、`/my-work`、`/operations?tab=approvals`、`/operations?tab=tasks`、`/timeline`            |
| **2. 项目**                           | 项目列表、想法池、代码仓库、用户反馈；下方附活跃项目快速切换列表与导入入口             | `/projects`、`/ideas`、`/repos`、`/feedback`、`/projects/import`、`/projects/$projectId`      |
| **3. AI**                             | Agent 中心、云端会话、模型管理、MCP 接入                                               | `/agents?tab=agents`、`sessions`、`models`、`mcp`                                             |
| **4. 运维**                           | 应用商店、网站与 frp、资源拓扑、主机监控、日志中心、备份恢复、配置漂移；底部节点切换器 | `/infrastructure?tab=apps\|frp\|topology\|drift`、`/observability?tab=metrics\|logs\|backups` |
| **5. 设置**（底部固定）               | 服务连接、密钥管理、配置中心、安全锁屏                                                 | `/settings?tab=connections\|secrets\|configs`、`/login`                                       |
| **独立无壳页**                        | 强制 HTTPS + TOTP 登录门禁；免登录匿名公开反馈与专属查询码页                           | `/login`、`/public/feedback/$projectSlug`                                                     |
