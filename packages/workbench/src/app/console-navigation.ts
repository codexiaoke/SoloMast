import {
  PROJECT_MODULES_META,
  type ProjectModuleKey,
  resolveProjectModuleFromSegment,
} from '../core/project-space-types';
import type { ApprovalRecord, BackgroundTaskRecord, ProjectRecord } from '../core/workbench-store';
import type { CommandItem } from '../shared/components/layout/command-palette';
import type { PrimaryDomainId } from '../shared/components/layout/navigation-rails';

export interface RouteNavigationContext {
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
): RouteNavigationContext {
  const params = new URLSearchParams(searchStr);
  const tab = params.get('tab') ?? '';

  if (pathname === '/my-work') {
    return { domain: 'workspace', activeKey: 'my-work', title: '我的日程', subtitle: '工作台' };
  }
  if (pathname.startsWith('/operations')) {
    const isApprovals = tab === 'approvals';
    return {
      domain: 'workspace',
      activeKey: isApprovals ? 'approvals' : 'tasks',
      title: isApprovals ? '审批中心' : '后台任务',
      subtitle: '工作台',
    };
  }
  if (pathname.startsWith('/timeline')) {
    return { domain: 'workspace', activeKey: 'timeline', title: '操作时间线', subtitle: '工作台' };
  }

  if (pathname === '/repos') {
    return { domain: 'projects', activeKey: 'repos', title: '代码仓库', subtitle: '项目' };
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
      frp: { key: 'ops-network', title: '网站与 frp' },
      domains: { key: 'ops-network', title: '网站与 frp' },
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
    };
    const hit = setMap[tab] ?? { key: 'settings-secrets', title: '密钥管理' };
    return { domain: 'settings', activeKey: hit.key, title: hit.title, subtitle: '设置' };
  }

  return { domain: 'workspace', activeKey: 'overview', title: '概览', subtitle: '工作台' };
}

export interface BuildCommandItemsInput {
  projects: readonly ProjectRecord[];
  approvals: readonly ApprovalRecord[];
  tasks: readonly BackgroundTaskRecord[];
  onNavigateTarget: (to: string) => void;
  onToggleTheme: () => void;
}

/** Builds the global Cmd/Ctrl+K command palette entries aligned with L1/L2 navigation. */
export function buildCommandItems({
  projects,
  approvals,
  tasks,
  onNavigateTarget,
  onToggleTheme,
}: BuildCommandItemsInput): CommandItem[] {
  const items: CommandItem[] = [
    {
      id: 'nav-overview',
      group: '工作台',
      title: '概览',
      subtitle: '今日待办、活跃项目与近 7 日活动',
      shortcut: 'G O',
      onSelect: () => onNavigateTarget('/'),
    },
    {
      id: 'nav-mywork',
      group: '工作台',
      title: '我的日程',
      subtitle: '跨项目待办、今日计划与个人收集箱',
      shortcut: 'G W',
      onSelect: () => onNavigateTarget('/my-work'),
    },
    {
      id: 'nav-tasks',
      group: '工作台',
      title: '后台任务',
      subtitle: '查看队列执行进度与取消后台任务',
      onSelect: () => onNavigateTarget('/operations?tab=tasks'),
    },
    {
      id: 'nav-timeline',
      group: '工作台',
      title: '操作时间线',
      subtitle: '近 7 日操作记录与脱敏审计明细',
      shortcut: 'G T',
      onSelect: () => onNavigateTarget('/timeline'),
    },
    {
      id: 'nav-projects',
      group: '项目',
      title: '项目列表',
      subtitle: '筛选与管理全部交付项目',
      onSelect: () => onNavigateTarget('/projects'),
    },
    {
      id: 'nav-ideas',
      group: '项目',
      title: '想法池',
      subtitle: '记录灵感、后台调研与一键立项',
      shortcut: 'G I',
      onSelect: () => onNavigateTarget('/ideas'),
    },
    {
      id: 'nav-import',
      group: '项目',
      title: '新建 / 接入项目',
      subtitle: '手动登记新项目并归入工作区',
      onSelect: () => onNavigateTarget('/projects/import'),
    },
    {
      id: 'nav-models',
      group: 'AI',
      title: '模型管理',
      subtitle: '配置服务商、连通性测试与用量统计',
      onSelect: () => onNavigateTarget('/agents?tab=models'),
    },
    {
      id: 'nav-sessions',
      group: 'AI',
      title: '云端会话',
      subtitle: '私有对话、手动切模型与上下文压缩',
      onSelect: () => onNavigateTarget('/agents?tab=sessions'),
    },
    {
      id: 'nav-settings',
      group: '设置',
      title: '密钥管理',
      subtitle: '保险库、登录账号与自动化凭证',
      onSelect: () => onNavigateTarget('/settings?tab=secrets'),
    },
    {
      id: 'nav-service-connections',
      group: '设置',
      title: '服务连接',
      subtitle: '接入云账户、DNS、对象存储与代码托管',
      onSelect: () => onNavigateTarget('/settings?tab=connections'),
    },
    {
      id: 'nav-agent-credentials',
      group: '设置',
      title: 'Agent 凭证',
      subtitle: '本机 Agent 的 MCP 接入、令牌和授权范围',
      onSelect: () => onNavigateTarget('/settings?tab=agent-credentials'),
    },
    {
      id: 'act-theme',
      group: '外观',
      title: '切换深色 / 浅色主题',
      subtitle: '在深色与浅色外观之间切换',
      onSelect: onToggleTheme,
    },
  ];

  for (const project of projects) {
    items.push({
      id: `prj-${project.id}`,
      group: '项目',
      title: project.name,
      subtitle: `${project.stage} · ${project.goal}`,
      keywords: `${project.id} ${project.branch}`,
      onSelect: () => onNavigateTarget(`/projects/${project.id}`),
    });
  }

  for (const approval of approvals.filter((a) => a.status === 'pending')) {
    items.push({
      id: `apr-${approval.id}`,
      group: '待审批',
      title: approval.title,
      subtitle: `${approval.projectName} · ${approval.riskLabel}`,
      keywords: approval.id,
      onSelect: () => onNavigateTarget(`/operations?tab=approvals&selectedId=${approval.id}`),
    });
  }

  for (const task of tasks.filter((t) => t.status === 'paused_error')) {
    items.push({
      id: `tsk-${task.id}`,
      group: '断点恢复',
      title: task.title,
      subtitle: task.statusLabel,
      keywords: task.id,
      onSelect: () => onNavigateTarget(`/operations?tab=tasks&selectedId=${task.id}`),
    });
  }

  return items;
}
