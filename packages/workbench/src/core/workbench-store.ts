/**
 * Workspace-scoped v1.0 preview repository backing feature TanStack Query hooks
 * before individual OpenAPI v1 endpoints are wired up in later milestones.
 */

export type AccentTone = 'cyan' | 'indigo' | 'amber' | 'emerald' | 'coral';

export interface DeviceNode {
  id: string;
  name: string;
  role: string;
  status: 'online' | 'warn' | 'offline';
  cpuLabel: string;
  note: string;
}

export interface LatencyPoint {
  label: string;
  ms: number;
  alert?: boolean;
  eventId?: string;
  note?: string;
}

export interface DailyActivityPoint {
  day: string;
  deploys: number;
  agentReports: number;
  approvals: number;
}

export interface HostResourcePoint {
  time: string;
  cpuPct: number;
  memPct: number;
}

export interface ProjectDecision {
  date: string;
  title: string;
  status: string;
  reason: string;
}

export interface ProjectTaskItem {
  id: string;
  title: string;
  status: 'todo' | 'doing' | 'review' | 'done';
  priority: '高' | '中' | '低';
  owner: string;
  due: string;
}

export interface ProjectAgentRecord {
  id: string;
  name: string;
  device: string;
  scope: string;
  expiry: string;
  lastReport: string;
  state: 'active' | 'stale' | 'idle' | 'revoked';
  tokens: string;
  remainingPct: number;
}

export interface ProjectEnvRecord {
  name: string;
  envType: 'prod' | 'dev';
  host: string;
  domain: string;
  tls: string;
  version: string;
  accessPolicy: 'public' | 'token' | 'member' | 'owner';
  frpEnabled: boolean;
  paused: boolean;
}

export interface ProjectRecord {
  id: string;
  name: string;
  tone: AccentTone;
  stage: string;
  stageGroup: 'active' | 'live';
  stageTone: 'accent' | 'warn' | 'ok';
  progress: number;
  doneTasks: number;
  totalTasks: number;
  goal: string;
  agentName: string;
  agentDevice: string;
  hostSummary: string;
  updatedAt: string;
  repo: string;
  branch: string;
  syncWarning: string;
  handover: {
    updatedBy: string;
    updatedAt: string;
    goal: string;
    acceptanceItems: string[];
    done: string;
    next: string;
    nextRefId?: string;
    nextTail?: string;
    openIssues: string;
  };
  decisions: ProjectDecision[];
  tasks: ProjectTaskItem[];
  agents: ProjectAgentRecord[];
  envs: ProjectEnvRecord[];
}

export interface ScheduleItem {
  id: string;
  title: string;
  projectId: string | null;
  project: string;
  due: string;
  done: boolean;
  urgent: boolean;
}

export interface ResearchReport {
  version: string;
  date: string;
  agent: string;
  question: string;
  diffNote: string;
  conclusions: string[];
  sources: string[];
  unverified: string;
}

export interface IdeaRecord {
  id: string;
  title: string;
  category: string;
  tags: string[];
  starred: boolean;
  researchStatus: 'reported' | 'running' | 'none' | 'converted' | 'archived';
  researchLabel: string;
  updatedAt: string;
  convertedProjectId: string | null;
  summary: string;
  reports: ResearchReport[];
}

export interface DiffLine {
  kind: 'ctx' | 'add' | 'del' | 'mod';
  text: string;
}

export interface ApprovalRecord {
  id: string;
  title: string;
  risk: 'high' | 'medium' | 'low';
  riskLabel: string;
  status: 'pending' | 'approved' | 'rejected';
  projectId: string;
  projectName: string;
  env: string;
  agent: string;
  device: string;
  requestedAt: string;
  preflightVersion: string;
  dataRisk: string;
  rollbackPlan: string;
  impacted: string[];
  diff: DiffLine[];
}

export interface TaskStep {
  no: number;
  name: string;
  state: 'done' | 'failed' | 'active' | 'pending';
  note: string;
}

export interface BackgroundTaskRecord {
  id: string;
  title: string;
  projectId: string | null;
  projectName: string;
  type: string;
  device: string;
  status: 'paused_error' | 'running' | 'queued' | 'succeeded' | 'canceled';
  statusLabel: string;
  progress: number;
  lockInfo: string;
  updatedAt: string;
  dnsChecked?: boolean;
  cancelable?: boolean;
  recoverySummary?: string;
  residualResources?: string[];
  steps: TaskStep[];
}

export interface TimelineStep {
  step: string;
  status: 'ok' | 'warn' | 'danger';
  time: string;
  detail: string;
  retryable?: boolean;
}

export interface TimelineEventRecord {
  id: string;
  dateGroup: string;
  time: string;
  opId: string;
  title: string;
  type: 'approval' | 'deploy' | 'device' | 'security';
  result: 'pending' | 'warn' | 'ok' | 'danger';
  resultLabel: string;
  projectId: string;
  projectName: string;
  device: string;
  actor: string;
  member: string;
  redactedPayload: string;
  chain: TimelineStep[];
}

export interface WorkbenchDataset {
  devices: DeviceNode[];
  latencySeries: LatencyPoint[];
  dailyActivity: DailyActivityPoint[];
  hostResources: HostResourcePoint[];
  projects: ProjectRecord[];
  schedule: ScheduleItem[];
  ideas: IdeaRecord[];
  approvals: ApprovalRecord[];
  tasks: BackgroundTaskRecord[];
  timeline: TimelineEventRecord[];
}

const INITIAL_DATASET: WorkbenchDataset = {
  devices: [
    {
      id: 'dev_01j8v1a',
      name: 'hk-vps-01',
      role: '云端主节点',
      status: 'online',
      cpuLabel: 'CPU 18%',
      note: 'Caddy + PG 17 正常 · 2C2G 负载 0.42',
    },
    {
      id: 'dev_01j8m2b',
      name: 'MacBook Pro',
      role: '开发机',
      status: 'online',
      cpuLabel: 'Claude Code',
      note: '2 未推送提交 · 临时授权剩余 42 分钟',
    },
    {
      id: 'dev_01j8h3c',
      name: 'home-mac-mini',
      role: '家庭中转',
      status: 'warn',
      cpuLabel: 'frp 重连 2 次',
      note: '离线提示页就绪 · 已自动恢复',
    },
    {
      id: 'dev_01j8s4d',
      name: 'Mac Studio',
      role: '工作站',
      status: 'offline',
      cpuLabel: '离线 3h',
      note: 'Codex 上次回报于 3 小时前，状态待核实',
    },
  ],
  latencySeries: [
    { label: '02:00', ms: 18 },
    { label: '06:00', ms: 16 },
    { label: '10:00', ms: 24 },
    { label: '14:00', ms: 21 },
    { label: '18:00', ms: 29 },
    { label: '20:30', ms: 25 },
    {
      label: '21:18',
      ms: 84,
      alert: true,
      eventId: 'evt_01j8t1d',
      note: 'home-mac-mini frp 重连 12s',
    },
    { label: '22:00', ms: 22 },
    { label: '22:55', ms: 19 },
  ],
  dailyActivity: [
    { day: '12-23', deploys: 2, agentReports: 9, approvals: 2 },
    { day: '12-24', deploys: 1, agentReports: 6, approvals: 1 },
    { day: '12-25', deploys: 3, agentReports: 11, approvals: 3 },
    { day: '12-26', deploys: 2, agentReports: 8, approvals: 2 },
    { day: '12-27', deploys: 4, agentReports: 14, approvals: 3 },
    { day: '12-28', deploys: 2, agentReports: 12, approvals: 2 },
    { day: '12-29', deploys: 3, agentReports: 15, approvals: 4 },
  ],
  hostResources: [
    { time: '18:00', cpuPct: 22, memPct: 48 },
    { time: '19:00', cpuPct: 28, memPct: 51 },
    { time: '20:00', cpuPct: 45, memPct: 58 },
    { time: '21:00', cpuPct: 34, memPct: 54 },
    { time: '21:30', cpuPct: 62, memPct: 66 },
    { time: '22:00', cpuPct: 41, memPct: 61 },
    { time: '22:30', cpuPct: 56, memPct: 64 },
    { time: '22:55', cpuPct: 24, memPct: 53 },
  ],
  projects: [
    {
      id: 'prj_01j8m2p',
      name: 'MailPulse',
      tone: 'cyan',
      stage: '已上线 · 下版测试',
      stageGroup: 'active',
      stageTone: 'accent',
      progress: 72,
      doneTasks: 13,
      totalTasks: 18,
      goal: 'v1.4.2 补齐 Webhook 死信重试队列并完成生产零中断切换',
      agentName: 'Claude Code',
      agentDevice: 'MacBook Pro',
      hostSummary: 'hk-vps-01 · v1.4.1 · 2 未推提交',
      updatedAt: '3 分钟前',
      repo: 'git@github.com:xiaoke/mailpulse.git',
      branch: 'release/v1.4.2',
      syncWarning:
        'MacBook Pro 存在 2 个未推送本地提交（feat/webhook-retry），在台式机继续开发前请先核对同步状态。',
      handover: {
        updatedBy: 'Claude Code · MacBook Pro',
        updatedAt: '22:54',
        goal: '上线 v1.4.2，解决 Resend 回调超时导致的投递状态漏写，新增可重放死信队列。',
        acceptanceItems: [
          '死信表迁移 000018 向前兼容，执行前自动创建快照',
          '模拟 504 回调自动退避重试 3 次并记入审计时间线',
          'Caddy 路由重载期间公网健康检查零 502',
        ],
        done: '已完成 Go 消费 worker、SQL 迁移与单元测试（38/38 通过），镜像 mailpulse:v1.4.2 已推送至私有仓库。',
        next: '等待小克批准生产发布单',
        nextRefId: 'opr_01j8p7x',
        nextTail: '，发布后观察 15 分钟投递延迟曲线。',
        openIssues: '飞书告警模板字段名待确认是否保留原始邮件主题（默认已脱敏）。',
      },
      decisions: [
        {
          date: '12-28',
          title: '死信队列沿用现有 PostgreSQL River，不新增 Redis Stream',
          status: '已采用',
          reason: '单机 2C2G 部署控制内存占用，避免额外维护消息队列实例。',
        },
        {
          date: '12-25',
          title: '生产发布前必须经人工审批，禁止外部 Agent 自动触发上线',
          status: '已采用',
          reason: '符合 SoloMast 安全基线，防止误跑迁移脚本。',
        },
      ],
      tasks: [
        {
          id: 't_101',
          title: '审核并批准 v1.4.2 生产发布预演',
          status: 'review',
          priority: '高',
          owner: '小克',
          due: '2026-12-29',
        },
        {
          id: 't_102',
          title: '补齐 Webhook 签名验证失败的脱敏审计日志',
          status: 'doing',
          priority: '中',
          owner: 'Claude Code',
          due: '2026-12-30',
        },
        {
          id: 't_103',
          title: '验证死信重放接口在并发 50 次请求下的幂等锁',
          status: 'done',
          priority: '高',
          owner: 'Claude Code',
          due: '2026-12-29',
        },
        {
          id: 't_104',
          title: '整理公开反馈页收集到的 3 条发信域配置困惑',
          status: 'todo',
          priority: '低',
          owner: '小克',
          due: '2027-01-02',
        },
      ],
      agents: [
        {
          id: 'agt_1',
          name: 'Claude Code',
          device: 'MacBook Pro',
          scope: '开发 + 测试部署',
          expiry: '临时授权 · 剩余 42 分钟',
          lastReport: '3 分钟前',
          state: 'active',
          tokens: '148k tokens',
          remainingPct: 70,
        },
        {
          id: 'agt_2',
          name: 'Codex',
          device: 'Mac Studio',
          scope: '只读 · 需求与日志',
          expiry: '长期凭证',
          lastReport: '3 小时前（状态待核实）',
          state: 'stale',
          tokens: '62k tokens',
          remainingPct: 35,
        },
      ],
      envs: [
        {
          name: '生产环境',
          envType: 'prod',
          host: 'hk-vps-01',
          domain: 'mailpulse.xiaoke.dev',
          tls: 'HTTPS 自动续签 · 剩余 76 天',
          version: 'v1.4.1',
          accessPolicy: 'public',
          frpEnabled: false,
          paused: false,
        },
        {
          name: 'Dev 共用预览',
          envType: 'dev',
          host: 'home-mac-mini',
          domain: 'dev-mailpulse.xiaoke.dev',
          tls: 'frp 长期中转 · HTTPS',
          version: 'v1.4.2-rc3',
          accessPolicy: 'token',
          frpEnabled: true,
          paused: false,
        },
      ],
    },
    {
      id: 'prj_01j8d4s',
      name: 'DocuSnap',
      tone: 'amber',
      stage: '部署待恢复',
      stageGroup: 'active',
      stageTone: 'warn',
      progress: 85,
      doneTasks: 17,
      totalTasks: 20,
      goal: '修复 docusnap.xiaoke.dev 的 DNS 解析并断点续跑首次上线',
      agentName: '内置 Harness',
      agentDevice: 'hk-vps-01',
      hostSummary: 'hk-vps-01 + home-mac-mini (frp)',
      updatedAt: '14 分钟前',
      repo: 'git@github.com:xiaoke/docusnap.git',
      branch: 'main',
      syncWarning: '',
      handover: {
        updatedBy: '小克 · Web 控制台',
        updatedAt: '22:41',
        goal: '完成 DocuSnap 首次公网发布并切换 Cloudflare DNS 指向 hk-vps-01。',
        acceptanceItems: [
          '公网 HTTPS 正常打开且证书有效',
          '匿名公开反馈页与专属查询链接可正常提交追踪',
        ],
        done: '数据库创建、容器构建与本机 127.0.0.1:8411 健康检查均已完成（第 1–7 步）。',
        next: '在断点恢复台核验 DNS 后直接从第 8 步续跑，不重复建库。',
        openIssues: 'home-mac-mini 的 frp 中转过去 30 分钟重连 2 次。',
      },
      decisions: [
        {
          date: '12-27',
          title: '家庭电脑预览改用 frp 令牌保护，禁止搜索引擎收录',
          status: '已采用',
          reason: '避免未正式发布的测试文档被外部爬虫抓取。',
        },
      ],
      tasks: [
        {
          id: 't_201',
          title: '核实 Cloudflare A 记录传播并从第 8 步恢复上线',
          status: 'doing',
          priority: '高',
          owner: '小克',
          due: '2026-12-29',
        },
        {
          id: 't_202',
          title: '排查 home-mac-mini frp 重连告警',
          status: 'todo',
          priority: '中',
          owner: '小克',
          due: '2026-12-30',
        },
      ],
      agents: [
        {
          id: 'agt_3',
          name: 'Claude Code',
          device: 'MacBook Pro',
          scope: '只读',
          expiry: '长期凭证',
          lastReport: '昨天 19:20',
          state: 'idle',
          tokens: '41k tokens',
          remainingPct: 100,
        },
      ],
      envs: [
        {
          name: '生产环境',
          envType: 'prod',
          host: 'hk-vps-01',
          domain: 'docusnap.xiaoke.dev',
          tls: '等待 DNS 生效以申请证书',
          version: 'v1.0.0-rc2',
          accessPolicy: 'public',
          frpEnabled: false,
          paused: false,
        },
        {
          name: '家庭主机长期中转',
          envType: 'dev',
          host: 'home-mac-mini',
          domain: 'home-docs.xiaoke.dev',
          tls: 'frp 长期中转 · 重连 2 次',
          version: 'v1.0.0-rc2',
          accessPolicy: 'member',
          frpEnabled: true,
          paused: false,
        },
      ],
    },
    {
      id: 'prj_01j8s9b',
      name: 'SnapBilling',
      tone: 'indigo',
      stage: '开发中 · 待验收',
      stageGroup: 'active',
      stageTone: 'ok',
      progress: 45,
      doneTasks: 9,
      totalTasks: 20,
      goal: '验收 CSV 导出中文编码修复并准备下周内测',
      agentName: 'Codex',
      agentDevice: 'Mac Studio',
      hostSummary: 'hk-vps-01 · Dev · 分支未合并',
      updatedAt: '26 分钟前',
      repo: 'git@github.com:xiaoke/snapbilling.git',
      branch: 'fix/csv-utf8-bom',
      syncWarning: 'Mac Studio 尚未将 fix/csv-utf8-bom 合并回 main 分支。',
      handover: {
        updatedBy: 'Codex · Mac Studio',
        updatedAt: '22:35',
        goal: '修复财务报表导出 CSV 在 Windows Excel 下中文乱码问题并补齐测试。',
        acceptanceItems: ['UTF-8 BOM 头生效，数字列无科学计数法丢失', 'Dev 环境实机验收通过'],
        done: '已提交 3 个 commit，Dev 环境已重新构建。',
        next: '验收通过后合入 main 并规划 v0.9 公开测试页。',
        openIssues: '暂无阻塞。',
      },
      decisions: [
        {
          date: '12-22',
          title: '先仅支持 Stripe Webhook 只读对账，不做复杂分账',
          status: '已采用',
          reason: '聚焦个人开发者真实税务开票刚需，缩短首版上线周期。',
        },
      ],
      tasks: [
        {
          id: 't_301',
          title: '验收 Dev 环境 CSV 中文导出修复',
          status: 'review',
          priority: '高',
          owner: '小克',
          due: '2026-12-29',
        },
        {
          id: 't_302',
          title: '接入独立公开反馈页用于内测收集',
          status: 'todo',
          priority: '中',
          owner: 'Codex',
          due: '2026-12-31',
        },
      ],
      agents: [
        {
          id: 'agt_4',
          name: 'Codex',
          device: 'Mac Studio',
          scope: '开发',
          expiry: '按任务授权',
          lastReport: '26 分钟前',
          state: 'active',
          tokens: '94k tokens',
          remainingPct: 80,
        },
      ],
      envs: [
        {
          name: 'Dev 共用预览',
          envType: 'dev',
          host: 'hk-vps-01',
          domain: 'dev-billing.xiaoke.dev',
          tls: 'HTTPS 正常',
          version: 'v0.8.4',
          accessPolicy: 'owner',
          frpEnabled: false,
          paused: false,
        },
      ],
    },
    {
      id: 'prj_01j8p1k',
      name: 'PingWatch 静态状态页',
      tone: 'emerald',
      stage: '线上稳定',
      stageGroup: 'live',
      stageTone: 'ok',
      progress: 100,
      doneTasks: 12,
      totalTasks: 12,
      goal: '保持稳定运行，按需响应用户反馈',
      agentName: '无活跃 Agent',
      agentDevice: 'hk-vps-01',
      hostSummary: 'hk-vps-01 · Caddy 静态托管',
      updatedAt: '3 天前',
      repo: 'git@github.com:xiaoke/pingwatch.git',
      branch: 'main',
      syncWarning: '',
      handover: {
        updatedBy: '小克',
        updatedAt: '12-26',
        goal: '纯静态站点已上线，由 Caddy 直接托管。',
        acceptanceItems: ['SLA 99.98%，证书自动续签正常'],
        done: '已完成全部首版任务。',
        next: '等待用户反馈决定是否做 v1.1。',
        openIssues: '无。',
      },
      decisions: [],
      tasks: [
        {
          id: 't_401',
          title: '核查 1 月例行备份完整性',
          status: 'todo',
          priority: '低',
          owner: '小克',
          due: '2027-01-05',
        },
      ],
      agents: [],
      envs: [
        {
          name: '生产环境',
          envType: 'prod',
          host: 'hk-vps-01',
          domain: 'status.xiaoke.dev',
          tls: 'HTTPS 正常 · 剩余 81 天',
          version: 'v1.0.3',
          accessPolicy: 'public',
          frpEnabled: false,
          paused: false,
        },
      ],
    },
  ],
  schedule: [
    {
      id: 'sch_1',
      title: '批准 MailPulse v1.4.2 生产发布并核查 15 分钟延迟',
      projectId: 'prj_01j8m2p',
      project: 'MailPulse',
      due: '2026-12-29',
      done: false,
      urgent: true,
    },
    {
      id: 'sch_2',
      title: '检查 docusnap.xiaoke.dev DNS 生效并从第 8 步续跑',
      projectId: 'prj_01j8d4s',
      project: 'DocuSnap',
      due: '2026-12-29',
      done: false,
      urgent: true,
    },
    {
      id: 'sch_3',
      title: '在 Windows 虚拟机验证 SnapBilling CSV 导出编码',
      projectId: 'prj_01j8s9b',
      project: 'SnapBilling',
      due: '2026-12-29',
      done: false,
      urgent: false,
    },
    {
      id: 'sch_4',
      title: '复核「本地优先 Markdown 同步」全面调研报告决定是否立项',
      projectId: null,
      project: '想法池',
      due: '2026-12-30',
      done: true,
      urgent: false,
    },
  ],
  ideas: [
    {
      id: 'idea_01j8a1x',
      title: '本地优先 Markdown 知识库增量同步 CLI（无中心服务器依赖，直连 S3/R2）',
      category: '开发工具',
      tags: ['CLI', '本地优先', '同步'],
      starred: true,
      researchStatus: 'reported',
      researchLabel: '全面调研 · 2 份报告',
      updatedAt: '今天 21:15',
      convertedProjectId: null,
      summary:
        '一句话想法：解决 Obsidian 跨设备同步收费贵、Git 冲突难处理的问题，做一个零配置端到端加密增量同步 CLI。',
      reports: [
        {
          version: 'v2 · 对比重查',
          date: '2026-12-29 21:15',
          agent: '内置 Harness · Gemini Pro',
          question: '和 11 月相比，开源替代品和 S3 同步方案有什么新变化？',
          diffNote:
            '对比依据：2026-11-18 同主题报告。新增竞品 2 个，1 项 GitHub 仓库维护状态待核实。',
          conclusions: [
            '核心痛点仍成立：Obsidian Remotely Save 在大附件和并发冲突场景仍有大量未解 Issue。',
            '新机会：结合 R2 免费额度 + 内容寻址分块，可将同步延迟压至 400ms 内，独立开发者买断意愿集中在 $19。',
            '技术风险：macOS FSEvents 与 Windows 文件锁需提前设计，首版建议先做 CLI + 守护进程。',
          ],
          sources: [
            'GitHub: remotely-save/remotely-save Issues (#612, #645)',
            'Hacker News: Self-hosted Obsidian sync in 2026',
            'Cloudflare R2 定价文档（10 GB 免费存储 + 零出口费）',
          ],
          unverified: '原竞品 NoteMesh 官网 502 超时，暂无法核实是否停止维护，不作下线结论。',
        },
        {
          version: 'v1 · 初始报告',
          date: '2026-11-18 16:40',
          agent: '内置 Harness · Claude Sonnet',
          question: '评估 Markdown 跨端 S3 同步工具的市场空间与技术可行性',
          diffNote: '首次全面调研，涵盖 6 款竞品与定价对比。',
          conclusions: [
            '个人开发者对「数据留在自己对象存储」的诉求显著上升。',
            '已有 Syncthing 方案配置门槛偏高，移动端体验弱。',
          ],
          sources: ['Reddit r/ObsidianMD 2026 年度同步方案投票', 'Syncthing 官方架构文档'],
          unverified: 'iOS 后台 File Provider 权限限制尚待真机验证。',
        },
      ],
    },
    {
      id: 'idea_01j8a4m',
      title: '给独立 SaaS 用的 10 行代码嵌入式更新日志组件',
      category: 'SaaS 组件',
      tags: ['嵌入组件', 'SaaS'],
      starred: true,
      researchStatus: 'running',
      researchLabel: '专项调研中 · 65%',
      updatedAt: '正在后台运行',
      convertedProjectId: null,
      summary: '从 GitHub Release 自动抓取中文更新说明，生成零依赖轻量弹窗。',
      reports: [],
    },
    {
      id: 'idea_01j8a7q',
      title: 'PostgreSQL 慢查询日报与一键索引建议器（单二进制版）',
      category: '运维工具',
      tags: ['PostgreSQL', 'Go'],
      starred: false,
      researchStatus: 'none',
      researchLabel: '仅记录 · 未调研',
      updatedAt: '昨天 18:05',
      convertedProjectId: null,
      summary: '每天早 8 点把过去 24 小时最耗时 SQL 发到飞书并给出脱敏 EXPLAIN 摘要。',
      reports: [],
    },
    {
      id: 'idea_01j8a9c',
      title: '独立开发者多币种 PDF 发票与 Stripe 对账助手',
      category: 'SaaS 组件',
      tags: ['财务', 'Stripe'],
      starred: false,
      researchStatus: 'converted',
      researchLabel: '已转项目 → prj_01j8s9b',
      updatedAt: '12-20',
      convertedProjectId: 'prj_01j8s9b',
      summary: '经全面调研确认需求后已幂等转为正式项目 SnapBilling，调研报告已带入项目记忆。',
      reports: [
        {
          version: 'v1 · 立项前调研',
          date: '2026-12-19 10:12',
          agent: '内置 Harness · Claude Sonnet',
          question: '梳理独立开发者跨境收款后开具 PDF 收据的常见格式要求',
          diffNote: '已随立项归档至 SnapBilling 项目记忆。',
          conclusions: ['只读 Stripe Invoice Webhook 即可覆盖 80% 个人开发者开票刚需。'],
          sources: ['Stripe Invoicing API 文档', 'IndieHackers 税务讨论帖'],
          unverified: '无。',
        },
      ],
    },
    {
      id: 'idea_01j8b2w',
      title: '极简多设备剪贴板历史（局域网 mDNS 自动发现）',
      category: '效率工具',
      tags: ['局域网', '桌面'],
      starred: false,
      researchStatus: 'archived',
      researchLabel: '已搁置 · 保留资料',
      updatedAt: '12-08',
      convertedProjectId: null,
      summary: '跨 Windows/Linux 频次偏低，先搁置保留原始记录。',
      reports: [],
    },
  ],
  approvals: [
    {
      id: 'opr_01j8p7x',
      title: '生产发布 MailPulse v1.4.2（含 1 项 SQL 迁移）',
      risk: 'high',
      riskLabel: '高危 · 生产',
      status: 'pending',
      projectId: 'prj_01j8m2p',
      projectName: 'MailPulse',
      env: '生产环境 · hk-vps-01',
      agent: 'Claude Code',
      device: 'MacBook Pro',
      requestedAt: '3 分钟前',
      preflightVersion: '预演 #3 · 与发起端一致',
      dataRisk: '低（迁移为新增死信表，执行前自动创建快照 snap_20261229_2251）',
      rollbackPlan: '应用容器可一键切回 v1.4.1；新增数据表按安全规则保留，不自动 DROP。',
      impacted: [
        'mailpulse-api 容器（零中断蓝绿切换）',
        'PostgreSQL mailpulse_prod（新增 1 张表）',
        'Caddy 路由 mailpulse.xiaoke.dev（平滑重载）',
      ],
      diff: [
        { kind: 'ctx', text: '  target: hk-vps-01 / MailPulse / production' },
        { kind: 'del', text: '- image: registry.xiaoke.dev/mailpulse:v1.4.1' },
        { kind: 'add', text: '+ image: registry.xiaoke.dev/mailpulse:v1.4.2' },
        {
          kind: 'add',
          text: '+ migration: 000018_add_webhook_deadletter.sql (forward-compatible)',
        },
        {
          kind: 'mod',
          text: '~ caddy_upstream: 127.0.0.1:8401 -> 127.0.0.1:8402 (zero-downtime reload)',
        },
        { kind: 'ctx', text: '  secret_ref: sec_resend_prod_key (redacted, unchanged)' },
      ],
    },
    {
      id: 'opr_01j8q9v',
      title: '开放 DocuSnap 家庭节点 frp 公开访问权限',
      risk: 'medium',
      riskLabel: '中危 · 公网入口',
      status: 'pending',
      projectId: 'prj_01j8d4s',
      projectName: 'DocuSnap',
      env: '家庭中转 · home-mac-mini',
      agent: '小克（手机端草稿）',
      device: 'iPhone 16 Pro · Web',
      requestedAt: '21 分钟前',
      preflightVersion: '预演 #1 · 参数未变更',
      dataRisk: '无数据写入风险；变更生效后外部访客凭限时访问令牌预览文档。',
      rollbackPlan: '随时一键切回「仅限本人」或暂停中转，撤权 1 秒内生效。',
      impacted: ['frp 长期隧道 home-docs.xiaoke.dev', '独立离线提示页（启用）'],
      diff: [
        { kind: 'ctx', text: '  tunnel: frp_01j8h4m (home-mac-mini -> hk-vps-01)' },
        { kind: 'del', text: '- access_policy: member_only' },
        { kind: 'add', text: '+ access_policy: token_protected (ttl=72h, rate_limit=60/min)' },
        { kind: 'add', text: '+ offline_page: enabled (custom message)' },
      ],
    },
    {
      id: 'opr_01j8l3n',
      title: 'SnapBilling Dev 环境部署 fix/csv-utf8-bom',
      risk: 'low',
      riskLabel: '常规 · Dev',
      status: 'approved',
      projectId: 'prj_01j8s9b',
      projectName: 'SnapBilling',
      env: 'Dev 环境 · hk-vps-01',
      agent: 'Codex',
      device: 'Mac Studio',
      requestedAt: '今天 22:32',
      preflightVersion: '预演 #1 · 已核销',
      dataRisk: '无（隔离测试库）。',
      rollbackPlan: '可切回上一个 Dev 构建产物。',
      impacted: ['dev-billing.xiaoke.dev'],
      diff: [
        { kind: 'del', text: '- commit: 8a14c2e' },
        { kind: 'add', text: '+ commit: 9f40e7b (fix: prepend UTF-8 BOM for CSV export)' },
      ],
    },
  ],
  tasks: [
    {
      id: 'tsk_01j8r8k',
      title: 'DocuSnap 首次公网部署与 HTTPS 签发',
      projectId: 'prj_01j8d4s',
      projectName: 'DocuSnap',
      type: '构建与发布',
      device: 'hk-vps-01',
      status: 'paused_error',
      statusLabel: '暂停等待处理 · 8/10 步',
      progress: 70,
      lockInfo: '已释放非必要资源锁，保留已就绪容器与数据库',
      updatedAt: '14 分钟前',
      dnsChecked: false,
      recoverySummary:
        '前 7 步已完成且产物有效。第 8 步申请 HTTPS 证书时检测到 docusnap.xiaoke.dev 的 A 记录尚未解析到 43.138.x.x。修复解析后点击「重新检测 DNS」即可从第 8 步继续，不会重复建库或重建镜像。',
      residualResources: [
        'PostgreSQL 数据库 docusnap_prod（已就绪，建议保留）',
        'Docker 容器 docusnap-web:v1.0.0-rc2（运行中，监听 127.0.0.1:8411，建议保留）',
        '临时 ACME 挑战文件 /var/lib/solomast/acme/tmp_8k1（可自动清理）',
      ],
      steps: [
        { no: 1, name: '核对操作权限与一次性审批票据', state: 'done', note: '已复核 · 22:38' },
        { no: 2, name: '初始化专用数据库 docusnap_prod', state: 'done', note: '已完成 · 复用成果' },
        {
          no: 3,
          name: '拉取仓库 main@7c2e19a 并校验信任级别',
          state: 'done',
          note: '可信仓库 · 耗时 4s',
        },
        {
          no: 4,
          name: '构建容器镜像 docusnap:v1.0.0-rc2',
          state: 'done',
          note: '已完成 · 耗时 38s',
        },
        { no: 5, name: '执行数据库 Schema 迁移（4 项）', state: 'done', note: '已完成 · 复用成果' },
        {
          no: 6,
          name: '启动隔离应用容器并注入脱敏密钥引用',
          state: 'done',
          note: '运行中 · 127.0.0.1:8411',
        },
        { no: 7, name: '本机健康检查 /healthz', state: 'done', note: 'HTTP 200 · 12ms' },
        {
          no: 8,
          name: '验证 DNS 并申请自动 HTTPS 证书',
          state: 'failed',
          note: 'A 记录未指向 43.138.x.x，请修复后重新检测',
        },
        {
          no: 9,
          name: '写入 Caddy 反向代理并零中断重载',
          state: 'pending',
          note: '等待前置步骤完成',
        },
        {
          no: 10,
          name: '公网端到端验证并发送上线通知',
          state: 'pending',
          note: '等待前置步骤完成',
        },
      ],
    },
    {
      id: 'tsk_01j8b4m',
      title: 'PostgreSQL 17 定时全量备份并上传 S3',
      projectId: null,
      projectName: '系统维护',
      type: '备份与同步',
      device: 'hk-vps-01',
      status: 'running',
      statusLabel: '运行中 · 68%',
      progress: 68,
      lockInfo: '持有排他写锁：pg-main-17（预计剩余 22 秒）',
      updatedAt: '刚刚',
      steps: [
        { no: 1, name: '获取 pg-main-17 备份协调锁', state: 'done', note: '22:55:02' },
        { no: 2, name: '导出一致快照并计算 SHA-256', state: 'done', note: '体积 184 MB' },
        {
          no: 3,
          name: '分片加密上传至 s3://solomast-backups',
          state: 'active',
          note: '126 / 184 MB',
        },
        { no: 4, name: '校验远端对象并释放锁', state: 'pending', note: '排队中' },
      ],
    },
    {
      id: 'tsk_01j8q2n',
      title: '重启 PostgreSQL 17 实例（应用内存上限调整）',
      projectId: null,
      projectName: '系统维护',
      type: '配置生效',
      device: 'hk-vps-01',
      status: 'queued',
      statusLabel: '排队等待资源锁',
      progress: 0,
      lockInfo: '等待 tsk_01j8b4m 释放 pg-main-17 锁；若备份失败或期间撤权将自动停止等待',
      updatedAt: '2 分钟前',
      cancelable: true,
      steps: [
        {
          no: 1,
          name: '等待 pg-main-17 锁释放',
          state: 'active',
          note: '占用方：tsk_01j8b4m（68%）',
        },
        { no: 2, name: '轮到执行前复核权限与配置预演', state: 'pending', note: '防止条件变更' },
        { no: 3, name: '重启实例并核实主面板与业务连接', state: 'pending', note: '等待中' },
      ],
    },
    {
      id: 'tsk_01j8i6r',
      title: '想法池专项调研：嵌入式更新日志开源替代品',
      projectId: null,
      projectName: '想法池 · idea_01j8a4m',
      type: '云端调研',
      device: 'hk-vps-01（内置 Harness）',
      status: 'running',
      statusLabel: '运行中 · 检索来源 65%',
      progress: 65,
      lockInfo: '无资源锁 · 关闭浏览器继续在服务端运行',
      updatedAt: '1 分钟前',
      steps: [
        { no: 1, name: '界定调研问题与权限边界', state: 'done', note: '仅读取本想法资料' },
        {
          no: 2,
          name: '检索 GitHub / HN 同类开源项目',
          state: 'active',
          note: '已收录 9 条有效来源',
        },
        { no: 3, name: '生成带来源溯源的 Markdown 报告', state: 'pending', note: '等待中' },
      ],
    },
    {
      id: 'tsk_01j8c1d',
      title: 'MailPulse 每日增量备份校验',
      projectId: 'prj_01j8m2p',
      projectName: 'MailPulse',
      type: '备份与同步',
      device: 'hk-vps-01',
      status: 'succeeded',
      statusLabel: '成功 · 耗时 18s',
      progress: 100,
      lockInfo: '已释放全部资源锁',
      updatedAt: '今天 20:00',
      steps: [
        { no: 1, name: '创建增量归档', state: 'done', note: '14.2 MB' },
        { no: 2, name: '上传并核验校验和', state: 'done', note: '一致 · 耗时 18s' },
      ],
    },
  ],
  timeline: [
    {
      id: 'evt_01j8t9a',
      dateGroup: '今天 · 2026-12-29',
      time: '22:54:18',
      opId: 'opr_01j8p7x',
      title: 'Claude Code 发起 MailPulse v1.4.2 生产发布预演并提交审批',
      type: 'approval',
      result: 'pending',
      resultLabel: '等待审批',
      projectId: 'prj_01j8m2p',
      projectName: 'MailPulse',
      device: 'MacBook Pro → hk-vps-01',
      actor: 'Claude Code',
      member: '小克',
      redactedPayload:
        'POST /api/v1/projects/prj_01j8m2p/releases/preflight  secret_ref=sec_resend_prod_key  token=sk_live_••••9f2a',
      chain: [
        {
          step: '统一操作预演',
          status: 'ok',
          time: '22:54:12',
          detail: '镜像与 SQL 迁移 000018 预演通过，无冲突锁',
        },
        {
          step: '创建审批单',
          status: 'warn',
          time: '22:54:15',
          detail: '等待小克在网页或手机端核对批准',
        },
        {
          step: '飞书提醒投递',
          status: 'ok',
          time: '22:54:18',
          detail: '第 1 次投递成功（打开链接不自动批准）',
        },
      ],
    },
    {
      id: 'evt_01j8t7b',
      dateGroup: '今天 · 2026-12-29',
      time: '22:41:09',
      opId: 'opr_01j8d8r',
      title: 'DocuSnap 首次上线在第 8 步暂停（DNS 解析未生效）',
      type: 'deploy',
      result: 'warn',
      resultLabel: '已暂停 · 可续跑',
      projectId: 'prj_01j8d4s',
      projectName: 'DocuSnap',
      device: 'hk-vps-01',
      actor: '小克',
      member: '小克',
      redactedPayload: 'TASK tsk_01j8r8k step=8/10 acme_domain=docusnap.xiaoke.dev dns_a=NXDOMAIN',
      chain: [
        { step: '预演与批准', status: 'ok', time: '22:37:44', detail: '小克本机确认，无冲突锁' },
        {
          step: '建库与构建（1–7 步）',
          status: 'ok',
          time: '22:40:51',
          detail: '本机 /healthz 返回 200，成果已持久化',
        },
        {
          step: '申请 HTTPS 证书',
          status: 'danger',
          time: '22:41:09',
          detail: 'DNS 未指向 43.138.x.x，已保存断点',
        },
      ],
    },
    {
      id: 'evt_01j8t5c',
      dateGroup: '今天 · 2026-12-29',
      time: '22:33:42',
      opId: 'opr_01j8l3n',
      title: 'SnapBilling Dev 环境部署完成（飞书通知第 2 次重试成功）',
      type: 'deploy',
      result: 'ok',
      resultLabel: '已核实成功',
      projectId: 'prj_01j8s9b',
      projectName: 'SnapBilling',
      device: 'Mac Studio → hk-vps-01',
      actor: 'Codex',
      member: '小克',
      redactedPayload:
        'DEPLOY opr_01j8l3n commit=9f40e7b dsn=postgres://***@127.0.0.1:5439/snapbilling_dev',
      chain: [
        {
          step: '手机网页审批',
          status: 'ok',
          time: '22:31:50',
          detail: '小克于 iPhone 16 Pro 批准一次性部署请求',
        },
        {
          step: 'Mac Studio 构建',
          status: 'ok',
          time: '22:32:31',
          detail: '构建耗时 41s，校验和一致',
        },
        {
          step: '部署与健康检查',
          status: 'ok',
          time: '22:33:05',
          detail: 'dev-billing.xiaoke.dev HTTP 200',
        },
        {
          step: 'Webhook 投递',
          status: 'ok',
          time: '22:33:08',
          detail: '第 1 次成功（事件去重已记录）',
        },
        {
          step: '飞书渠道通知',
          status: 'ok',
          time: '22:33:42',
          detail: '第 1 次超时 → 第 2 次单独重试成功（未重复部署）',
          retryable: true,
        },
      ],
    },
    {
      id: 'evt_01j8t1d',
      dateGroup: '今天 · 2026-12-29',
      time: '21:18:04',
      opId: 'opr_01j8f2w',
      title: '设备 home-mac-mini frp 隧道重连 2 次（离线提示页触发 12 秒）',
      type: 'device',
      result: 'warn',
      resultLabel: '已自动恢复',
      projectId: 'prj_01j8d4s',
      projectName: 'DocuSnap',
      device: 'home-mac-mini',
      actor: 'device-daemon',
      member: '系统事件',
      redactedPayload: 'FRP tunnel=frp_01j8h4m reconnect_count=2 mtls_cert_fp=sha256:9d2a••••e41c',
      chain: [
        {
          step: '检测 mTLS 超时',
          status: 'warn',
          time: '21:17:52',
          detail: '切换至独立离线提示页',
        },
        {
          step: '隧道自动重连',
          status: 'ok',
          time: '21:18:04',
          detail: '耗时 12s，已核验设备指纹',
        },
      ],
    },
    {
      id: 'evt_01j8s2e',
      dateGroup: '昨天 · 2026-12-28',
      time: '19:40:11',
      opId: 'opr_01j8c8a',
      title: '授予 Claude Code（MacBook Pro）MailPulse 临时测试部署权限',
      type: 'security',
      result: 'ok',
      resultLabel: '已生效',
      projectId: 'prj_01j8m2p',
      projectName: 'MailPulse',
      device: 'MacBook Pro',
      actor: '小克',
      member: '小克',
      redactedPayload: 'GRANT agent=claude-code-mbp scope=dev:deploy,prod:read ttl=3600s',
      chain: [
        {
          step: '权限范围校验',
          status: 'ok',
          time: '19:40:10',
          detail: '未超出授权人权限，到期自动回收',
        },
        {
          step: '下发独立凭证',
          status: 'ok',
          time: '19:40:11',
          detail: '独立于 Codex 凭证，支持一键停权',
        },
      ],
    },
  ],
};

let dataset: WorkbenchDataset = structuredClone(INITIAL_DATASET);

/** Returns a fresh snapshot of the workspace preview repository for TanStack Query fetchers. */
export function readWorkbenchDataset(): WorkbenchDataset {
  return structuredClone(dataset);
}

/** Mutates the in-memory workspace repository cleanly and returns the updated snapshot. */
export function updateWorkbenchDataset(
  mutator: (draft: WorkbenchDataset) => void,
): WorkbenchDataset {
  const next = structuredClone(dataset);
  mutator(next);
  dataset = next;
  return structuredClone(dataset);
}
