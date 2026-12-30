/**
 * Extended v1.0 workspace repository datasets for Agents/Models, Infrastructure/Topology/Drift,
 * Observability/Logs/Backups, Feedback/Public Portal, and Secrets/Connections/Config.
 */

import type { DiffLine } from './workbench-store';

export interface ModelProviderRecord {
  id: string;
  name: string;
  vendor: 'OpenAI 兼容' | 'Anthropic' | 'Gemini' | '本地 Ollama';
  endpoint: string;
  activeModel: string;
  models: string[];
  status: 'connected' | 'degraded' | 'offline';
  latencyMs: number;
  monthTokensK: number;
  isDefault: boolean;
}

export interface AgentHubRecord {
  id: string;
  name: string;
  kind: 'external_mcp' | 'external_cli' | 'cloud_harness';
  device: string;
  projectId: string;
  projectName: string;
  scope: string;
  state: 'active' | 'stale' | 'idle' | 'revoked';
  lastReportAt: string;
  summary: string;
  handoverNote: string;
  tokensTodayK: number;
  expiry: string;
}

export interface FrpTunnelRecord {
  id: string;
  name: string;
  projectName: string;
  sourceDevice: string;
  relayHost: string;
  publicDomain: string;
  mode: 'long_term' | 'temporary';
  accessPolicy: 'public' | 'token' | 'member' | 'owner';
  rateLimit: string;
  offlinePageEnabled: boolean;
  paused: boolean;
  status: 'online' | 'reconnecting' | 'paused';
  reconnects24h: number;
}

export interface DomainCertRecord {
  id: string;
  domain: string;
  projectName: string;
  provider: 'Cloudflare' | '阿里云 DNS' | '手动指引';
  targetHost: string;
  httpsStatus: 'valid' | 'pending_dns' | 'expiring';
  daysLeft: number;
  artifactVersion: string;
}

export interface AppStoreItem {
  id: string;
  name: string;
  category: '网关与代理' | '数据库与缓存' | '代码托管';
  version: string;
  host: string;
  installed: boolean;
  running: boolean;
  memoryMb: number;
  description: string;
}

export interface TopologyNode {
  id: string;
  label: string;
  sublabel: string;
  kind: 'host' | 'tunnel' | 'service' | 'project';
  status: 'ok' | 'warn' | 'error';
  x: number;
  y: number;
}

export interface TopologyEdge {
  from: string;
  to: string;
  label?: string;
  degraded?: boolean;
}

export interface ConfigDriftRecord {
  id: string;
  resourceName: string;
  host: string;
  detectedAt: string;
  source: string;
  autoMaintain: boolean;
  status: 'pending' | 'adopted' | 'restored';
  summary: string;
  diff: DiffLine[];
}

export interface LogEntryRecord {
  id: string;
  timestamp: string;
  level: 'INFO' | 'WARN' | 'ERROR';
  source: string;
  host: string;
  message: string;
  redacted: boolean;
}

export interface BackupSnapshotRecord {
  id: string;
  target: string;
  kind: 'project_db' | 'panel_restore_point';
  storage: '本地 + S3' | '仅本地恢复点';
  sizeLabel: string;
  createdAt: string;
  checksum: string;
  verified: boolean;
  note: string;
}

export interface FeedbackItemRecord {
  id: string;
  trackingCode: string;
  projectId: string;
  projectSlug: string;
  projectName: string;
  category: '缺陷反馈' | '功能建议' | '使用困惑';
  title: string;
  detail: string;
  reporter: string;
  createdAt: string;
  status: 'triage' | 'planned' | 'in_progress' | 'shipped';
  linkedTaskId: string | null;
  shippedVersion: string | null;
  publicReply: string;
}

export interface SecretRefRecord {
  id: string;
  refKey: string;
  maskedPreview: string;
  scopeProjects: string[];
  updatedAt: string;
  lastUsedAt: string;
}

export interface ServiceConnectionRecord {
  id: string;
  name: string;
  provider: 'Cloudflare' | '阿里云 DNS' | 'S3 兼容存储' | '飞书' | 'SMTP / Resend' | 'Webhook';
  accountLabel: string;
  status: 'healthy' | 'warn' | 'disabled';
  dependentResources: string[];
  lastCallAt: string;
}

export interface LayeredConfigRecord {
  id: string;
  key: string;
  scopeLevel: '全局默认' | '设备覆盖' | '项目覆盖';
  effectiveValue: string;
  inheritedFrom: string;
  impactedServices: string[];
  description: string;
}

export interface ImportCandidateRecord {
  id: string;
  sourceKind: '本地目录' | 'Git 仓库' | '运行中容器';
  name: string;
  location: string;
  branch: string;
  duplicateOfProjectId: string | null;
  duplicateReason: string | null;
  imported: boolean;
}

export interface PlatformV1Dataset {
  modelProviders: ModelProviderRecord[];
  agentHub: AgentHubRecord[];
  frpTunnels: FrpTunnelRecord[];
  domains: DomainCertRecord[];
  appStore: AppStoreItem[];
  topologyNodes: TopologyNode[];
  topologyEdges: TopologyEdge[];
  configDrifts: ConfigDriftRecord[];
  logs: LogEntryRecord[];
  backups: BackupSnapshotRecord[];
  collectionMode: 'compact' | 'standard';
  adaptiveGuardPct: number;
  feedbacks: FeedbackItemRecord[];
  secrets: SecretRefRecord[];
  connections: ServiceConnectionRecord[];
  layeredConfigs: LayeredConfigRecord[];
  importCandidates: ImportCandidateRecord[];
}

const INITIAL_PLATFORM_DATA: PlatformV1Dataset = {
  modelProviders: [
    {
      id: 'mdl_anthropic',
      name: 'Anthropic 主账号',
      vendor: 'Anthropic',
      endpoint: 'https://api.anthropic.com',
      activeModel: 'claude-sonnet-4-5',
      models: ['claude-sonnet-4-5', 'claude-opus-4-1'],
      status: 'connected',
      latencyMs: 640,
      monthTokensK: 412,
      isDefault: true,
    },
    {
      id: 'mdl_gemini',
      name: 'Gemini Pro 调研专用',
      vendor: 'Gemini',
      endpoint: 'https://generativelanguage.googleapis.com',
      activeModel: 'gemini-2.5-pro',
      models: ['gemini-2.5-pro', 'gemini-2.5-flash'],
      status: 'connected',
      latencyMs: 510,
      monthTokensK: 286,
      isDefault: false,
    },
    {
      id: 'mdl_openai',
      name: 'OpenAI 兼容网关',
      vendor: 'OpenAI 兼容',
      endpoint: 'https://api.openai.com/v1',
      activeModel: 'gpt-5-codex',
      models: ['gpt-5-codex', 'gpt-5-mini'],
      status: 'connected',
      latencyMs: 720,
      monthTokensK: 194,
      isDefault: false,
    },
    {
      id: 'mdl_ollama',
      name: 'Mac Studio 本地 Ollama',
      vendor: '本地 Ollama',
      endpoint: 'http://100.64.0.14:11434',
      activeModel: 'qwen2.5-coder:32b',
      models: ['qwen2.5-coder:32b', 'deepseek-r1:14b'],
      status: 'degraded',
      latencyMs: 185,
      monthTokensK: 95,
      isDefault: false,
    },
  ],
  agentHub: [
    {
      id: 'agh_1',
      name: 'Claude Code',
      kind: 'external_mcp',
      device: 'MacBook Pro',
      projectId: 'prj_01j8m2p',
      projectName: 'MailPulse',
      scope: '开发 + Dev 测试部署',
      state: 'active',
      lastReportAt: '3 分钟前',
      summary: '完成死信表迁移 000018 与 38 项单测，已提交 v1.4.2 生产发布预演等待审批。',
      handoverNote: 'MacBook Pro 尚有 2 个未推提交，切机前请核对。',
      tokensTodayK: 148,
      expiry: '临时授权 · 剩余 42 分钟',
    },
    {
      id: 'agh_2',
      name: 'Codex',
      kind: 'external_cli',
      device: 'Mac Studio',
      projectId: 'prj_01j8s9b',
      projectName: 'SnapBilling',
      scope: '开发 · 分支提交',
      state: 'stale',
      lastReportAt: '3 小时前（状态待核实）',
      summary: '提交 fix/csv-utf8-bom 并在 Dev 环境重建，后续未收到新心跳。',
      handoverNote: '待在 Windows Excel 实机验收 CSV 导出中文编码。',
      tokensTodayK: 94,
      expiry: '按任务授权',
    },
    {
      id: 'agh_3',
      name: '内置 Go Harness',
      kind: 'cloud_harness',
      device: 'hk-vps-01',
      projectId: 'prj_01j8d4s',
      projectName: '想法池 · 云端调研',
      scope: '仅读取单个想法资料与公网检索',
      state: 'active',
      lastReportAt: '1 分钟前',
      summary: '正在检索嵌入式更新日志开源替代品，已采集 9 条一手来源（65%）。',
      handoverNote: '关闭浏览器后仍在云端安全执行，手动模型策略：Gemini 2.5 Pro。',
      tokensTodayK: 62,
      expiry: '内置受限沙箱',
    },
  ],
  frpTunnels: [
    {
      id: 'frp_01j8h4m',
      name: 'DocuSnap 家庭主机长期中转',
      projectName: 'DocuSnap',
      sourceDevice: 'home-mac-mini',
      relayHost: 'hk-vps-01',
      publicDomain: 'home-docs.xiaoke.dev',
      mode: 'long_term',
      accessPolicy: 'member',
      rateLimit: '60 次/分 · 独立限流',
      offlinePageEnabled: true,
      paused: false,
      status: 'reconnecting',
      reconnects24h: 2,
    },
    {
      id: 'frp_01j8m2d',
      name: 'MailPulse Dev 共用预览中转',
      projectName: 'MailPulse',
      sourceDevice: 'home-mac-mini',
      relayHost: 'hk-vps-01',
      publicDomain: 'dev-mailpulse.xiaoke.dev',
      mode: 'long_term',
      accessPolicy: 'token',
      rateLimit: '120 次/分 · 禁止收录',
      offlinePageEnabled: true,
      paused: false,
      status: 'online',
      reconnects24h: 0,
    },
    {
      id: 'frp_01j8s9t',
      name: 'SnapBilling 临时验收隧道（2h）',
      projectName: 'SnapBilling',
      sourceDevice: 'MacBook Pro',
      relayHost: 'hk-vps-01',
      publicDomain: 'tmp-8a2c.xiaoke.dev',
      mode: 'temporary',
      accessPolicy: 'owner',
      rateLimit: '30 次/分 · 到期自动回收',
      offlinePageEnabled: false,
      paused: false,
      status: 'online',
      reconnects24h: 0,
    },
  ],
  domains: [
    {
      id: 'dom_1',
      domain: 'mailpulse.xiaoke.dev',
      projectName: 'MailPulse',
      provider: 'Cloudflare',
      targetHost: 'hk-vps-01 (Caddy)',
      httpsStatus: 'valid',
      daysLeft: 76,
      artifactVersion: 'mailpulse:v1.4.1',
    },
    {
      id: 'dom_2',
      domain: 'docusnap.xiaoke.dev',
      projectName: 'DocuSnap',
      provider: 'Cloudflare',
      targetHost: 'hk-vps-01 (Caddy)',
      httpsStatus: 'pending_dns',
      daysLeft: 0,
      artifactVersion: 'docusnap:v1.0.0-rc2',
    },
    {
      id: 'dom_3',
      domain: 'status.xiaoke.dev',
      projectName: 'PingWatch 静态状态页',
      provider: '阿里云 DNS',
      targetHost: 'hk-vps-01 (Caddy 静态)',
      httpsStatus: 'valid',
      daysLeft: 81,
      artifactVersion: 'pingwatch:v1.0.3',
    },
    {
      id: 'dom_4',
      domain: 'dev-billing.xiaoke.dev',
      projectName: 'SnapBilling',
      provider: 'Cloudflare',
      targetHost: 'hk-vps-01 (Dev)',
      httpsStatus: 'valid',
      daysLeft: 54,
      artifactVersion: 'snapbilling:v0.8.4',
    },
  ],
  appStore: [
    {
      id: 'app_caddy',
      name: 'Caddy',
      category: '网关与代理',
      version: '2.9.1',
      host: 'hk-vps-01',
      installed: true,
      running: true,
      memoryMb: 42,
      description: '独立反向代理、静态站托管与自动 HTTPS 证书签发。',
    },
    {
      id: 'app_frp',
      name: 'frp 服务端 / 客户端',
      category: '网关与代理',
      version: '0.61.1',
      host: 'hk-vps-01 + home-mac-mini',
      installed: true,
      running: true,
      memoryMb: 28,
      description: '家庭主机长期固定域名中转与临时预览隧道。',
    },
    {
      id: 'app_pg',
      name: 'PostgreSQL 17',
      category: '数据库与缓存',
      version: '17.2',
      host: 'hk-vps-01',
      installed: true,
      running: true,
      memoryMb: 310,
      description: '主面板专用库与项目隔离业务库（支持排他备份锁）。',
    },
    {
      id: 'app_redis',
      name: 'Redis',
      category: '数据库与缓存',
      version: '7.4.1',
      host: 'hk-vps-01',
      installed: true,
      running: true,
      memoryMb: 48,
      description: '可选轻量缓存与速率限制存储。',
    },
    {
      id: 'app_mysql',
      name: 'MySQL 8.4',
      category: '数据库与缓存',
      version: '8.4.3',
      host: 'hk-vps-01',
      installed: false,
      running: false,
      memoryMb: 0,
      description: '兼容传统项目数据库，按需一键预演安装。',
    },
    {
      id: 'app_gitea',
      name: 'Gitea（可选自托管 Git）',
      category: '代码托管',
      version: '1.23.1',
      host: 'hk-vps-01',
      installed: false,
      running: false,
      memoryMb: 0,
      description: '私有源码托管与内部 Webhook 联动，默认按需安装以节省 2C2G 内存。',
    },
  ],
  topologyNodes: [
    {
      id: 'n_vps',
      label: 'hk-vps-01',
      sublabel: '2C2G 云端主节点',
      kind: 'host',
      status: 'ok',
      x: 110,
      y: 120,
    },
    {
      id: 'n_home',
      label: 'home-mac-mini',
      sublabel: '家庭中转主机',
      kind: 'host',
      status: 'warn',
      x: 110,
      y: 245,
    },
    {
      id: 'n_caddy',
      label: 'Caddy HTTPS',
      sublabel: '独立公网入口',
      kind: 'service',
      status: 'ok',
      x: 380,
      y: 78,
    },
    {
      id: 'n_pg',
      label: 'PostgreSQL 17',
      sublabel: '主库 + 业务库',
      kind: 'service',
      status: 'ok',
      x: 380,
      y: 165,
    },
    {
      id: 'n_frp',
      label: 'frp 长期隧道',
      sublabel: '重连 2 次 · 离线页就绪',
      kind: 'tunnel',
      status: 'warn',
      x: 380,
      y: 250,
    },
    {
      id: 'n_mailpulse',
      label: 'MailPulse',
      sublabel: 'v1.4.1 生产运行',
      kind: 'project',
      status: 'ok',
      x: 670,
      y: 65,
    },
    {
      id: 'n_docusnap',
      label: 'DocuSnap',
      sublabel: 'DNS 待生效 / 家庭预览',
      kind: 'project',
      status: 'warn',
      x: 670,
      y: 155,
    },
    {
      id: 'n_snapbilling',
      label: 'SnapBilling',
      sublabel: 'Dev 测试验收',
      kind: 'project',
      status: 'ok',
      x: 670,
      y: 240,
    },
    {
      id: 'n_pingwatch',
      label: 'PingWatch',
      sublabel: '静态状态页',
      kind: 'project',
      status: 'ok',
      x: 670,
      y: 315,
    },
  ],
  topologyEdges: [
    { from: 'n_vps', to: 'n_caddy' },
    { from: 'n_vps', to: 'n_pg' },
    { from: 'n_vps', to: 'n_frp' },
    { from: 'n_home', to: 'n_frp', degraded: true },
    { from: 'n_caddy', to: 'n_mailpulse' },
    { from: 'n_pg', to: 'n_mailpulse' },
    { from: 'n_caddy', to: 'n_docusnap', degraded: true },
    { from: 'n_frp', to: 'n_docusnap', degraded: true },
    { from: 'n_pg', to: 'n_docusnap' },
    { from: 'n_caddy', to: 'n_snapbilling' },
    { from: 'n_pg', to: 'n_snapbilling' },
    { from: 'n_caddy', to: 'n_pingwatch' },
  ],
  configDrifts: [
    {
      id: 'drf_01j8c1a',
      resourceName: 'Caddy 反向代理 · mailpulse.xiaoke.dev',
      host: 'hk-vps-01',
      detectedAt: '今天 21:42',
      source: '检测到通过 SSH 手动修改 /etc/caddy/sites/mailpulse.caddy',
      autoMaintain: false,
      status: 'pending',
      summary: '默认仅提醒不自动覆盖。请核对实际超时配置，选择采纳实际配置或恢复面板预期配置。',
      diff: [
        { kind: 'ctx', text: '  reverse_proxy 127.0.0.1:8401 {' },
        { kind: 'del', text: '-   transport http { read_timeout 30s }' },
        { kind: 'add', text: '+   transport http { read_timeout 60s }  # SSH manual edit' },
        { kind: 'ctx', text: '  }' },
      ],
    },
  ],
  logs: [
    {
      id: 'log_1',
      timestamp: '22:55:14',
      level: 'INFO',
      source: 'solomast-panel',
      host: 'hk-vps-01',
      message:
        'POST /api/v1/projects/prj_01j8m2p/releases/preflight status=200 secret_ref=sec_resend_prod_key token=sk_live_••••9f2a',
      redacted: true,
    },
    {
      id: 'log_2',
      timestamp: '22:54:51',
      level: 'INFO',
      source: 'pg-backup-worker',
      host: 'hk-vps-01',
      message: 'Uploaded chunk 12/18 (126MB/184MB) to s3://solomast-backups lock=pg-main-17',
      redacted: false,
    },
    {
      id: 'log_3',
      timestamp: '22:41:09',
      level: 'ERROR',
      source: 'acme-cert-step',
      host: 'hk-vps-01',
      message:
        'DNS lookup NXDOMAIN for docusnap.xiaoke.dev; checkpoint saved at step=8/10 without dropping docusnap_prod',
      redacted: false,
    },
    {
      id: 'log_4',
      timestamp: '21:18:04',
      level: 'WARN',
      source: 'frpc-tunnel',
      host: 'home-mac-mini',
      message:
        'mTLS tunnel frp_01j8h4m reconnected (attempt=2, offline_page_served=12s) cert_fp=sha256:9d2a••••e41c',
      redacted: true,
    },
    {
      id: 'log_5',
      timestamp: '20:00:18',
      level: 'INFO',
      source: 'mailpulse-backup',
      host: 'hk-vps-01',
      message: 'Verified SHA-256 checksum for incremental snapshot snap_20261229_2000 (14.2 MB)',
      redacted: false,
    },
  ],
  backups: [
    {
      id: 'bkp_01j8p1a',
      target: 'SoloMast 主面板恢复点（v1.0.0-rc1 升级前）',
      kind: 'panel_restore_point',
      storage: '仅本地恢复点',
      sizeLabel: '64 MB',
      createdAt: '今天 18:10',
      checksum: 'sha256:8c1f…a902',
      verified: true,
      note: '网页异常时可通过本机 solomast-cli restore 恢复面板，不影响已部署站点与业务库。',
    },
    {
      id: 'bkp_01j8m2b',
      target: 'MailPulse 生产库 mailpulse_prod',
      kind: 'project_db',
      storage: '本地 + S3',
      sizeLabel: '184 MB',
      createdAt: '今天 20:00',
      checksum: 'sha256:4a9b…e71c',
      verified: true,
      note: 'v1.4.2 迁移前将再自动创建一份热快照。',
    },
    {
      id: 'bkp_01j8s9c',
      target: 'SnapBilling 隔离库 snapbilling_dev',
      kind: 'project_db',
      storage: '本地 + S3',
      sizeLabel: '38 MB',
      createdAt: '昨天 04:00',
      checksum: 'sha256:2f7d…c310',
      verified: true,
      note: '每日定时校验一致。',
    },
  ],
  collectionMode: 'standard',
  adaptiveGuardPct: 80,
  feedbacks: [
    {
      id: 'fbk_01j8f1a',
      trackingCode: 'MP-2026-84K2',
      projectId: 'prj_01j8m2p',
      projectSlug: 'mailpulse',
      projectName: 'MailPulse',
      category: '使用困惑',
      title: '发信域 DKIM 配置完成后，提示验证生效耗时偏长且缺少明确重试按钮',
      detail:
        '在 Cloudflare 添加完 TXT 记录后等待了 10 分钟，界面没有显示上一次检测时间，希望增加一键复检。',
      reporter: '匿名访客（独立公开页）',
      createdAt: '今天 19:25',
      status: 'triage',
      linkedTaskId: null,
      shippedVersion: null,
      publicReply: '已收到，我们正在排查 DNS 缓存刷新提示并在下个版本增加手动复检按钮。',
    },
    {
      id: 'fbk_01j8f2b',
      trackingCode: 'MP-2026-71C9',
      projectId: 'prj_01j8m2p',
      projectSlug: 'mailpulse',
      projectName: 'MailPulse',
      category: '缺陷反馈',
      title: 'Resend 回调偶尔 504 超时后，控制台里的送达状态会一直停在发送中',
      detail: '周三晚间遇到 2 次上游超时，希望自动重试并能在记录里手动重放。',
      reporter: '匿名访客（独立公开页）',
      createdAt: '12-26 14:12',
      status: 'in_progress',
      linkedTaskId: 't_101',
      shippedVersion: null,
      publicReply: '已纳入 v1.4.2 死信重试队列，正在等待生产发布审批。',
    },
    {
      id: 'fbk_01j8f3c',
      trackingCode: 'SB-2026-59A4',
      projectId: 'prj_01j8s9b',
      projectSlug: 'snapbilling',
      projectName: 'SnapBilling',
      category: '缺陷反馈',
      title: 'Windows Excel 直接双击打开导出的 CSV 月度报表时中文显示乱码',
      detail: 'macOS Numbers 打开正常，但 Windows Excel 2021 缺少 UTF-8 BOM 导致乱码。',
      reporter: '内测用户 · 匿名链接',
      createdAt: '12-27 11:08',
      status: 'shipped',
      linkedTaskId: 't_301',
      shippedVersion: 'v0.8.4 (Dev 已验证)',
      publicReply: '已在 v0.8.4 补齐 UTF-8 BOM 头，等待随 v0.9 正式版发布。',
    },
  ],
  secrets: [
    {
      id: 'sec_1',
      refKey: 'sec_resend_prod_key',
      maskedPreview: 're_live_••••••••8a4f',
      scopeProjects: ['MailPulse'],
      updatedAt: '12-20',
      lastUsedAt: '3 分钟前',
    },
    {
      id: 'sec_2',
      refKey: 'sec_cf_dns_token',
      maskedPreview: 'cf_tok_••••••••2e9c',
      scopeProjects: ['MailPulse', 'DocuSnap', 'SnapBilling'],
      updatedAt: '12-12',
      lastUsedAt: '14 分钟前',
    },
    {
      id: 'sec_3',
      refKey: 'sec_s3_backup_cred',
      maskedPreview: 'AKIA••••••••7Q2M',
      scopeProjects: ['系统备份', 'MailPulse'],
      updatedAt: '11-30',
      lastUsedAt: '刚刚',
    },
    {
      id: 'sec_4',
      refKey: 'sec_feishu_bot_hook',
      maskedPreview: 'https://open.feishu.cn/••••91d0',
      scopeProjects: ['全局审批与告警'],
      updatedAt: '12-01',
      lastUsedAt: '3 分钟前',
    },
  ],
  connections: [
    {
      id: 'conn_cf',
      name: 'Cloudflare DNS（主账户）',
      provider: 'Cloudflare',
      accountLabel: 'xiaoke.dev 域托管',
      status: 'healthy',
      dependentResources: ['mailpulse.xiaoke.dev', 'docusnap.xiaoke.dev', 'dev-billing.xiaoke.dev'],
      lastCallAt: '14 分钟前',
    },
    {
      id: 'conn_ali',
      name: '阿里云 DNS（国内备用域）',
      provider: '阿里云 DNS',
      accountLabel: 'RAM 受限仅 DNS 解析权限',
      status: 'healthy',
      dependentResources: ['status.xiaoke.dev'],
      lastCallAt: '3 天前',
    },
    {
      id: 'conn_s3',
      name: 'Cloudflare R2 / S3 备份桶',
      provider: 'S3 兼容存储',
      accountLabel: 's3://solomast-backups',
      status: 'healthy',
      dependentResources: ['PG 17 每日全量备份', 'MailPulse 增量归档'],
      lastCallAt: '刚刚',
    },
    {
      id: 'conn_feishu',
      name: '飞书审批与告警机器人',
      provider: '飞书',
      accountLabel: '独立开发者运维群',
      status: 'healthy',
      dependentResources: ['高危审批提醒', '节点离线告警', '备份失败通知'],
      lastCallAt: '3 分钟前',
    },
    {
      id: 'conn_resend',
      name: 'Resend / SMTP 邮件通知',
      provider: 'SMTP / Resend',
      accountLabel: 'alerts@xiaoke.dev',
      status: 'warn',
      dependentResources: ['每周系统巡检汇总'],
      lastCallAt: '昨天 08:00',
    },
  ],
  layeredConfigs: [
    {
      id: 'cfg_1',
      key: 'telemetry.collection_mode',
      scopeLevel: '全局默认',
      effectiveValue: 'standard（15s 采样 / 80% 自适应降级）',
      inheritedFrom: '系统安全基线',
      impactedServices: ['hk-vps-01', 'home-mac-mini'],
      description: '控制主机指标采集频率与高负载自动保护阈值。',
    },
    {
      id: 'cfg_2',
      key: 'frp.offline_page.enabled',
      scopeLevel: '设备覆盖',
      effectiveValue: 'true（断线 5 秒自动展示自定义离线页）',
      inheritedFrom: '覆盖全局默认（false）',
      impactedServices: ['home-docs.xiaoke.dev', 'dev-mailpulse.xiaoke.dev'],
      description: '家庭主机休眠或重连期间对外展示友好提示页而非 502。',
    },
    {
      id: 'cfg_3',
      key: 'deploy.approval.require_totp',
      scopeLevel: '项目覆盖',
      effectiveValue: 'true（生产环境强制 6 位 TOTP 核验）',
      inheritedFrom: 'MailPulse 安全策略',
      impactedServices: ['MailPulse 生产发布'],
      description: '高风险生产发布与数据库迁移必须经人工 TOTP 复核。',
    },
  ],
  importCandidates: [
    {
      id: 'imp_1',
      sourceKind: '本地目录',
      name: 'mailpulse-backend',
      location: '~/code/projects/mailpulse',
      branch: 'release/v1.4.2',
      duplicateOfProjectId: 'prj_01j8m2p',
      duplicateReason:
        'Git Remote URL 与现有项目 MailPulse（prj_01j8m2p）完全一致，建议合并而非重复创建',
      imported: false,
    },
    {
      id: 'imp_2',
      sourceKind: 'Git 仓库',
      name: 'InvoiceKit CLI',
      location: 'git@github.com:xiaoke/invoicekit.git',
      branch: 'main',
      duplicateOfProjectId: null,
      duplicateReason: null,
      imported: false,
    },
    {
      id: 'imp_3',
      sourceKind: '运行中容器',
      name: 'umami-analytics',
      location: 'hk-vps-01 · docker:umami:2.14 (127.0.0.1:3009)',
      branch: 'container-only',
      duplicateOfProjectId: null,
      duplicateReason: null,
      imported: false,
    },
  ],
};

let platformData: PlatformV1Dataset = structuredClone(INITIAL_PLATFORM_DATA);

/** Returns a fresh snapshot of extended v1.0 platform domain data. */
export function readPlatformV1Dataset(): PlatformV1Dataset {
  return structuredClone(platformData);
}

/** Mutates the extended v1.0 platform dataset cleanly and returns the updated snapshot. */
export function updatePlatformV1Dataset(
  mutator: (draft: PlatformV1Dataset) => void,
): PlatformV1Dataset {
  const next = structuredClone(platformData);
  mutator(next);
  platformData = next;
  return structuredClone(platformData);
}
