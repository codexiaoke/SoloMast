import {
  PROJECT_MODULES_META,
  type ProjectModuleKey,
  resolveProjectModuleFromSegment,
} from '../core/project-space-types';
import {
  REPO_MODULES_META,
  type RepoModuleKey,
  type RepoSidebarItem,
  resolveRepoModuleFromSegment,
} from '../core/repo-space-types';
import type { PrimaryDomainId } from '../shared/components/layout/navigation-rails';
export interface RouteNavigationContext {
  activeRepoId?: string;
  activeRepoTab?: RepoModuleKey;
  domain: PrimaryDomainId;
  activeKey: string;
  activeProjectId?: string;
  activeProjectTab?: ProjectModuleKey;
  title: string;
  subtitle: string;
}

/** Maps the current pathname and query string to its L1 domain, L2 key, and breadcrumb labels. */
export function resolveRouteContext(
  pathname: string,
  searchStr: string,
  projects: readonly { id: string; name: string }[],
  repos: readonly RepoSidebarItem[] = [],
): RouteNavigationContext {
  const params = new URLSearchParams(searchStr);
  const tab = params.get('tab') ?? '';

  if (pathname === '/my-work') {
    return { domain: 'workspace', activeKey: 'my-work', title: '我的日程', subtitle: '工作台' };
  }
  if (pathname.startsWith('/operations')) {
    return {
      domain: 'workspace',
      activeKey: 'tasks',
      title: '后台任务',
      subtitle: '工作台',
    };
  }
  if (pathname.startsWith('/timeline')) {
    return { domain: 'workspace', activeKey: 'timeline', title: '操作时间线', subtitle: '工作台' };
  }

  if (pathname.startsWith('/public/repos/')) {
    return { domain: 'repos', activeKey: 'public-repo', title: '公开仓库', subtitle: '访客视角' };
  }
  if (pathname === '/repos' || pathname.startsWith('/repos/')) {
    const [, , id, segment] = pathname.split('/');
    if (!id || id === 'pulls' || id === 'imports') {
      return {
        domain: 'repos',
        activeKey: id ? `repos-${id}` : 'repos',
        title: id === 'pulls' ? '合并请求' : id === 'imports' ? '导入迁入' : '代码仓库',
        subtitle: '代码',
      };
    }
    const activeRepoTab = resolveRepoModuleFromSegment(segment);
    const section = REPO_MODULES_META.find((m) => m.key === activeRepoTab)?.label;
    return {
      domain: 'repos',
      activeRepoId: id,
      activeRepoTab,
      activeKey: `repo:${id}`,
      title: repos.find((r) => r.id === id)?.name ?? '仓库详情',
      subtitle:
        activeRepoTab === 'commits' && params.has('commit')
          ? '提交详情'
          : activeRepoTab === 'commits' && params.has('compare')
            ? '版本对比'
            : (section ?? '代码'),
    };
  }
  if (pathname === '/projects') {
    return { domain: 'projects', activeKey: 'projects-all', title: '项目列表', subtitle: '项目' };
  }
  if (pathname === '/projects/import') {
    return {
      domain: 'projects',
      activeKey: 'projects-import',
      title: '接入项目',
      subtitle: '项目',
    };
  }
  if (pathname.startsWith('/projects/')) {
    const parts = pathname.split('/').filter(Boolean);
    const projectId = parts[1] ?? '';
    const subSegment = parts[2] ?? '';
    const matched = projects.find((p) => p.id === projectId);
    const projectTab = resolveProjectModuleFromSegment(subSegment || tab);
    const moduleLabel = PROJECT_MODULES_META.find((m) => m.key === projectTab)?.label ?? '概览';
    return {
      domain: 'projects',
      activeKey: `project:${projectId}`,
      activeProjectId: projectId,
      activeProjectTab: projectTab,
      title: matched?.name ?? '项目详情',
      subtitle: moduleLabel,
    };
  }
  if (pathname.startsWith('/ideas')) {
    return { domain: 'projects', activeKey: 'ideas', title: '想法池', subtitle: '项目' };
  }
  if (pathname.startsWith('/feedback')) {
    return { domain: 'projects', activeKey: 'feedback', title: '用户反馈', subtitle: '项目' };
  }
  if (pathname.startsWith('/releases')) {
    return { domain: 'projects', activeKey: 'releases', title: '制品与分发', subtitle: '项目' };
  }
  if (pathname.startsWith('/analytics')) {
    return { domain: 'projects', activeKey: 'analytics', title: '运营数据', subtitle: '项目' };
  }
  if (pathname.startsWith('/errors')) {
    return { domain: 'projects', activeKey: 'errors', title: '应用异常', subtitle: '项目' };
  }

  if (pathname.startsWith('/agents')) {
    const aiMap: Record<string, { key: string; title: string }> = {
      sessions: { key: 'ai-sessions', title: '云端会话' },
    };
    const hit = aiMap[tab] ?? { key: 'ai-models', title: '模型管理' };
    return { domain: 'ai', activeKey: hit.key, title: hit.title, subtitle: 'AI' };
  }

  if (pathname === '/devices')
    return { domain: 'ops', activeKey: 'ops-devices', title: '服务器与设备', subtitle: '运维' };
  if (pathname.startsWith('/infrastructure')) {
    const infraMap: Record<string, { key: string; title: string }> = {
      runtimes: { key: 'ops-runtimes', title: '运行环境' },
      frp: { key: 'ops-frp', title: '内网穿透' },
      sites: { key: 'ops-network', title: '网站管理' },
      domains: { key: 'ops-network', title: '网站管理' },
      gateways: { key: 'ops-network', title: '网站管理' },
      certificates: { key: 'ops-network', title: '网站管理' },
      templates: { key: 'ops-network', title: '网站管理' },
      topology: { key: 'ops-topology', title: '资源拓扑' },
      drift: { key: 'ops-drift', title: '配置漂移' },
    };
    const hit = infraMap[tab] ?? { key: 'ops-apps', title: '应用商店' };
    return { domain: 'ops', activeKey: hit.key, title: hit.title, subtitle: '运维' };
  }
  if (pathname.startsWith('/observability')) {
    const obsMap: Record<string, { key: string; title: string }> = {
      logs: { key: 'ops-logs', title: '日志中心' },
      backups: { key: 'ops-backups', title: '备份恢复' },
    };
    const hit = obsMap[tab] ?? { key: 'ops-metrics', title: '主机监控' };
    return { domain: 'ops', activeKey: hit.key, title: hit.title, subtitle: '运维' };
  }

  if (pathname.startsWith('/settings')) {
    const setMap: Record<string, { key: string; title: string }> = {
      'agent-credentials': { key: 'settings-agent-credentials', title: 'Agent 凭证' },
      connections: { key: 'settings-connections', title: '服务连接' },
      configs: { key: 'settings-configs', title: '配置中心' },
      notifications: { key: 'settings-notifications', title: '通知渠道' },
      desktop: { key: 'settings-desktop', title: '客户端' },
      team: { key: 'settings-team', title: '团队与成员' },
      security: { key: 'settings-security', title: '账户与安全' },
    };
    const hit = setMap[tab] ?? { key: 'settings-secrets', title: '密钥管理' };
    return { domain: 'settings', activeKey: hit.key, title: hit.title, subtitle: '设置' };
  }

  return { domain: 'workspace', activeKey: 'overview', title: '概览', subtitle: '工作台' };
}

export { type BuildCommandItemsInput, buildCommandItems } from './console-commands';
