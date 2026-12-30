/** Canonical keys for modules hosted inside a single project space. */
export type ProjectModuleKey =
  | 'overview'
  | 'work_items'
  | 'memory'
  | 'docs'
  | 'iterations'
  | 'sources'
  | 'agents'
  | 'feedback'
  | 'envs'
  | 'settings';

/** High-level health status inspired by Linear project updates. */
export type ProjectHealth = 'on_track' | 'at_risk' | 'off_track';

/** Source sync state aligned with backend project_sources sync_state enum. */
export type LocalSourceSyncState = 'clean' | 'dirty' | 'ahead' | 'behind' | 'unknown';

/** Source binding category aligned with backend project_sources kind enum. */
export type LocalSourceKind = 'git_repo' | 'local_dir' | 'service';

/** Grouping used in both the project context sidebar and module toggle settings. */
export type ProjectModuleGroup = 'workflow' | 'assets' | 'delivery';

/** Static definition describing each configurable project module. */
export interface ProjectModuleMeta {
  key: ProjectModuleKey;
  label: string;
  shortDesc: string;
  group: ProjectModuleGroup;
  required: boolean;
  defaultEnabled: boolean;
}

/** Frontend-persisted source record merged alongside backend project_sources. */
export interface LocalProjectSource {
  id: string;
  kind: LocalSourceKind;
  label: string;
  locator: string;
  branch: string;
  deviceLabel: string;
  syncState: LocalSourceSyncState;
  syncNote: string;
  updatedAt: string;
}

/** Confirmed project decision / guardrail pinned on the Overview right rail. */
export interface PinnedDecisionDraft {
  id: string;
  title: string;
  reason: string;
  date: string;
}

/** Earlier browser-only links remain readable without uploading local data. */
export interface ProjectEnvironmentLink {
  id: string;
  kind: 'prod' | 'staging' | 'preview';
  label: string;
  url: string;
  version?: string;
}

/** Per-project frontend prototype state persisted in localStorage until backend wiring. */
export interface ProjectSpaceConfig {
  enabledModules: Record<ProjectModuleKey, boolean>;
  health: ProjectHealth;
  pinnedFocus: boolean;
  nextStep: string;
  blocker: string;
  devCommand: string;
  previewUrl: string;
  announcement: string;
  pinnedDecisions: PinnedDecisionDraft[];
  environments: ProjectEnvironmentLink[];
  tags: string[];
  localSources: LocalProjectSource[];
}

/** Ordered catalog of project modules for navigation and per-project toggles. */
export const PROJECT_MODULES_META: readonly ProjectModuleMeta[] = [
  {
    key: 'overview',
    label: '概览',
    shortDesc: '当前交接简报、里程碑进度、统计卡与Agent 最近回报',
    group: 'workflow',
    required: true,
    defaultEnabled: true,
  },
  {
    key: 'work_items',
    label: '工作项',
    shortDesc: '按层级拆分史诗、需求、任务与缺陷，在树形列表和看板中跟踪进度',
    group: 'workflow',
    required: true,
    defaultEnabled: true,
  },
  {
    key: 'memory',
    label: '记忆与交接',
    shortDesc: '结构化跨设备交接简报、架构决策历史（ADR）与立项调研档案',
    group: 'workflow',
    required: true,
    defaultEnabled: true,
  },
  {
    key: 'docs',
    label: '文档与需求',
    shortDesc: '查阅需求、技术设计和评审记录，追溯版本与关联工作项',
    group: 'workflow',
    required: false,
    defaultEnabled: true,
  },
  {
    key: 'iterations',
    label: '迭代与里程碑',
    shortDesc: '并行版本迭代规划、关键节点时间线与对外发布记录',
    group: 'workflow',
    required: false,
    defaultEnabled: true,
  },
  {
    key: 'sources',
    label: '代码与来源',
    shortDesc: '管理多仓库、多设备本地目录副本与未推送同步状态',
    group: 'assets',
    required: false,
    defaultEnabled: true,
  },
  {
    key: 'agents',
    label: 'Agent 协作',
    shortDesc: '本机 Agent 的分工、进展、交付与项目授权',
    group: 'assets',
    required: false,
    defaultEnabled: true,
  },
  {
    key: 'feedback',
    label: '用户反馈',
    shortDesc: '公开匿名反馈页、分诊合并与转为开发任务闭环',
    group: 'delivery',
    required: false,
    defaultEnabled: false,
  },
  {
    key: 'envs',
    label: '环境与发布',
    shortDesc: '各环境的服务、运行版本、最近检查与发布回滚记录',
    group: 'delivery',
    required: false,
    defaultEnabled: true,
  },
  {
    key: 'settings',
    label: '项目设置',
    shortDesc: '基本信息、导航模块开关、标签管理与归档合并操作',
    group: 'delivery',
    required: true,
    defaultEnabled: true,
  },
];

/** Returns the default module toggle map for standard full-stack projects. */
export function createDefaultEnabledModules(): Record<ProjectModuleKey, boolean> {
  const result = {} as Record<ProjectModuleKey, boolean>;
  for (const mod of PROJECT_MODULES_META) {
    result[mod.key] = mod.defaultEnabled;
  }
  return result;
}

/** Returns a stripped-down module map tailored for small websites or micro-tools. */
export function createMinimalEnabledModules(): Record<ProjectModuleKey, boolean> {
  return {
    overview: true,
    work_items: true,
    memory: true,
    docs: false,
    iterations: false,
    sources: true,
    agents: true,
    feedback: false,
    envs: true,
    settings: true,
  };
}

/** URL path segments for nested child routes under /projects/$projectId. */
export const PROJECT_MODULE_SEGMENTS: Record<ProjectModuleKey, string> = {
  overview: '',
  work_items: 'work-items',
  memory: 'memory',
  docs: 'docs',
  iterations: 'iterations',
  sources: 'sources',
  agents: 'agents',
  feedback: 'feedback',
  envs: 'envs',
  settings: 'settings',
};

/** Builds the canonical nested URL path for a project module (overview maps to /projects/:id). */
export function buildProjectModulePath(projectId: string, moduleKey: ProjectModuleKey): string {
  const segment = PROJECT_MODULE_SEGMENTS[moduleKey];
  return segment ? `/projects/${projectId}/${segment}` : `/projects/${projectId}`;
}

/** Resolves a nested child path segment under /projects/:id into its ProjectModuleKey. */
export function resolveProjectModuleFromSegment(segment?: string | null): ProjectModuleKey {
  if (!segment) return 'overview';
  for (const [key, seg] of Object.entries(PROJECT_MODULE_SEGMENTS)) {
    if (seg === segment) return key as ProjectModuleKey;
  }
  return normalizeProjectTab(segment);
}

/** Normalizes legacy query tab aliases into the current ProjectModuleKey union. */
export function normalizeProjectTab(raw?: string | null): ProjectModuleKey {
  if (!raw) return 'overview';
  if (raw === 'handover') return 'memory';
  if (raw === 'tasks' || raw === 'work-items') return 'work_items';
  const valid = PROJECT_MODULES_META.some((m) => m.key === raw);
  return valid ? (raw as ProjectModuleKey) : 'overview';
}
