/** Stable URL keys shared by the repository shell and its routes. */
export type RepoModuleKey =
  | 'code'
  | 'commits'
  | 'branches'
  | 'pulls'
  | 'releases'
  | 'forks'
  | 'mirrors'
  | 'webhooks'
  | 'backups'
  | 'settings';

export interface RepoModuleMeta {
  key: RepoModuleKey;
  label: string;
  group: 'code' | 'collab' | 'ops' | 'footer';
}

export const REPO_MODULES_META: readonly RepoModuleMeta[] = [
  { key: 'code', label: '代码', group: 'code' },
  { key: 'commits', label: '提交', group: 'code' },
  { key: 'branches', label: '分支与标签', group: 'code' },
  { key: 'pulls', label: '合并请求', group: 'collab' },
  { key: 'releases', label: '版本发布', group: 'collab' },
  { key: 'forks', label: '派生网络', group: 'collab' },
  { key: 'mirrors', label: '镜像同步', group: 'ops' },
  { key: 'webhooks', label: 'Webhook', group: 'ops' },
  { key: 'backups', label: '备份与迁出', group: 'ops' },
  { key: 'settings', label: '仓库设置', group: 'footer' },
];

export const REPO_MODULE_SEGMENTS: Record<RepoModuleKey, string> = {
  code: '',
  commits: 'commits',
  branches: 'branches',
  pulls: 'pulls',
  releases: 'releases',
  forks: 'forks',
  mirrors: 'mirrors',
  webhooks: 'webhooks',
  backups: 'backups',
  settings: 'settings',
};

export function buildRepoModulePath(id: string, key: RepoModuleKey = 'code') {
  const segment = REPO_MODULE_SEGMENTS[key];
  return `/repos/${id}${segment ? `/${segment}` : ''}`;
}

export function resolveRepoModuleFromSegment(segment?: string | null): RepoModuleKey {
  return REPO_MODULES_META.find(({ key }) => REPO_MODULE_SEGMENTS[key] === segment)?.key ?? 'code';
}

export interface RepoSidebarItem {
  id: string;
  name: string;
  visibility: string;
  defaultBranch: string;
  archived: boolean;
  deleted: boolean;
  openPrCount?: number;
  pullMirrorReadOnly?: boolean;
}

export interface GitHostSidebarStatus {
  state: string;
  hooksHealthy?: boolean;
  gitVersion?: string;
}

export function gitHostLabel(state?: string) {
  switch (state) {
    case 'unconfigured':
      return '未配置';
    case 'running':
      return '运行中';
    case 'draining':
      return '停止中';
    case 'stopped':
      return '已停止';
    case 'offline':
      return '离线';
    case 'starting':
      return '启动中';
    default:
      return '状态未知';
  }
}
