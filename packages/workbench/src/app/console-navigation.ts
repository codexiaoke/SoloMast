import type { ApprovalRecord, BackgroundTaskRecord, ProjectRecord } from '../core/workbench-store';
import type { CommandItem } from '../shared/components/layout/command-palette';
import type { PrimaryDomainId } from '../shared/components/layout/navigation-rails';

export interface RouteNavigationContext {
  domain: PrimaryDomainId;
  activeKey: string;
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
    const isTasks = tab === 'tasks';
    return {
      domain: 'workspace',
      activeKey: isTasks ? 'tasks' : 'approvals',
      title: isTasks ? '后台任务' : '审批中心',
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
    const projectId = pathname.split('/')[2] ?? '';
    const matched = projects.find((p) => p.id === projectId);
    return {
      domain: 'projects',
      activeKey: `project:${projectId}`,
      title: matched?.name ?? '项目详情',
      subtitle: '项目',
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
      models: { key: 'ai-models', title: '模型管理' },
      mcp: { key: 'ai-mcp', title: 'MCP 接入' },
    };
    const hit = aiMap[tab] ?? { key: 'ai-agents', title: 'Agent 中心' };
    return { domain: 'ai', activeKey: hit.key, title: hit.title, subtitle: 'AI' };
  }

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
      secrets: { key: 'settings-secrets', title: '密钥管理' },
      configs: { key: 'settings-configs', title: '配置中心' },
    };
    const hit = setMap[tab] ?? { key: 'settings-connections', title: '服务连接' };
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
      subtitle: '待审批、24h 延迟曲线与活跃项目',
      shortcut: 'G O',
      onSelect: () => onNavigateTarget('/'),
    },
    {
      id: 'nav-mywork',
      group: '工作台',
      title: '我的日程',
      subtitle: '今日待办与跨项目归属任务',
      onSelect: () => onNavigateTarget('/my-work'),
    },
    {
      id: 'nav-approvals',
      group: '工作台',
      title: '审批中心',
      subtitle: '预演 Diff 与 TOTP 二次放行',
      shortcut: 'G A',
      onSelect: () => onNavigateTarget('/operations?tab=approvals'),
    },
    {
      id: 'nav-tasks',
      group: '工作台',
      title: '后台任务',
      subtitle: '多步骤部署与断点续跑恢复',
      onSelect: () => onNavigateTarget('/operations?tab=tasks'),
    },
    {
      id: 'nav-timeline',
      group: '工作台',
      title: '操作时间线',
      subtitle: '近 7 日操作密度与脱敏记录',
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
      subtitle: '调研报告与一键立项',
      shortcut: 'G I',
      onSelect: () => onNavigateTarget('/ideas'),
    },
    {
      id: 'nav-repos',
      group: '项目',
      title: '代码仓库',
      subtitle: 'Git 仓库、PR 评审与镜像同步',
      onSelect: () => onNavigateTarget('/repos'),
    },
    {
      id: 'nav-import',
      group: '项目',
      title: '接入已有项目',
      subtitle: '扫描目录、Git 或容器去重合并',
      onSelect: () => onNavigateTarget('/projects/import'),
    },
    {
      id: 'nav-feedback',
      group: '项目',
      title: '用户反馈',
      subtitle: '匿名反馈收件箱与一键转任务',
      onSelect: () => onNavigateTarget('/feedback'),
    },
    {
      id: 'nav-agents',
      group: 'AI',
      title: 'Agent 中心 / 云端会话 / 模型管理',
      subtitle: '外部回报、Go Harness 与手动模型切换',
      onSelect: () => onNavigateTarget('/agents?tab=agents'),
    },
    {
      id: 'nav-ops-apps',
      group: '运维',
      title: '应用商店 / 网站与 frp / 资源拓扑',
      subtitle: '容器运维、四档穿透策略与依赖图',
      onSelect: () => onNavigateTarget('/infrastructure?tab=apps'),
    },
    {
      id: 'nav-ops-logs',
      group: '运维',
      title: '主机监控 / 日志中心 / 备份恢复',
      subtitle: '2C2G 保护线、脱敏日志与 S3 备份',
      onSelect: () => onNavigateTarget('/observability?tab=metrics'),
    },
    {
      id: 'nav-settings',
      group: '设置',
      title: '服务连接 / 密钥管理 / 配置中心',
      subtitle: 'DNS、S3/飞书依赖与只写脱敏凭据',
      onSelect: () => onNavigateTarget('/settings?tab=connections'),
    },
    {
      id: 'act-theme',
      group: '外观',
      title: '切换深色 / 浅色主题',
      subtitle: 'Obsidian Precision 与 Alabaster Precision',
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
