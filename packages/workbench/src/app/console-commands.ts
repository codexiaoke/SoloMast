import {
  buildRepoModulePath,
  type GitHostSidebarStatus,
  gitHostLabel,
  type RepoSidebarItem,
} from '../core/repo-space-types';
import type { BackgroundTaskRecord, ProjectRecord } from '../core/workbench-store';
import type { CommandItem } from '../shared/components/layout/command-palette';
export interface BuildCommandItemsInput {
  repos?: readonly RepoSidebarItem[];
  gitHost?: GitHostSidebarStatus;
  projects: readonly ProjectRecord[];
  tasks: readonly BackgroundTaskRecord[];
  onNavigateTarget: (to: string) => void;
  onToggleTheme: () => void;
}

/** Builds the global Cmd/Ctrl+K command palette entries aligned with L1/L2 navigation. */
export function buildCommandItems({
  repos = [],
  gitHost,
  projects,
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
      onSelect: () => onNavigateTarget('/operations'),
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
      id: 'nav-releases',
      group: '项目',
      title: '制品与分发',
      subtitle: '多平台安装包分发、灰度发布、熔断撤回与自动更新接口',
      onSelect: () => onNavigateTarget('/releases'),
    },
    {
      id: 'nav-analytics',
      group: '项目',
      title: '运营数据',
      subtitle: '跨项目无 Cookie 活跃趋势、版本采用率与健康指标',
      onSelect: () => onNavigateTarget('/analytics'),
    },
    {
      id: 'nav-feedback',
      group: '项目',
      title: '用户反馈',
      subtitle: '管理公开反馈页、分诊进度与一键转任务',
      onSelect: () => onNavigateTarget('/feedback'),
    },
    {
      id: 'nav-errors',
      group: '项目',
      title: '应用异常',
      subtitle: '查看异常堆栈聚合、复发提醒与 SDK 接入配置',
      onSelect: () => onNavigateTarget('/errors'),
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
      id: 'nav-notifications',
      group: '设置',
      title: '通知渠道',
      subtitle: '配置飞书、Webhook、Resend 与 SMTP 外部推送',
      onSelect: () => onNavigateTarget('/settings?tab=notifications'),
    },
    {
      id: 'nav-team',
      group: '设置',
      title: '团队与成员',
      subtitle: '管理团队空间、多用户账户、邀请链接、成员组与项目权限预览',
      onSelect: () => onNavigateTarget('/settings?tab=team'),
    },
    {
      id: 'nav-security',
      group: '设置',
      title: '账户与安全',
      subtitle: '修改密码、TOTP 两步验证、在线会话与安全审计日志',
      onSelect: () => onNavigateTarget('/settings?tab=security'),
    },
    {
      id: 'act-theme',
      group: '外观',
      title: '切换深色 / 浅色主题',
      subtitle: '在深色与浅色外观之间切换',
      onSelect: onToggleTheme,
    },
  ];

  for (const [to, title] of [
    ['/repos', '全部仓库'],
    ['/repos/pulls', '合并请求'],
    ['/repos/imports', '导入迁入'],
  ] as const) {
    items.push({ id: `nav-${to}`, group: '代码', title, onSelect: () => onNavigateTarget(to) });
  }
  if (gitHost)
    items.push({
      id: 'git-host',
      group: '代码',
      title: '托管引擎',
      subtitle: gitHostLabel(gitHost.state),
      onSelect: () => onNavigateTarget('/infrastructure?tab=apps'),
    });
  for (const repo of repos) {
    items.push({
      id: `repo-${repo.id}`,
      group: '代码',
      title: repo.name,
      subtitle: repo.defaultBranch,
      keywords: repo.id,
      onSelect: () => onNavigateTarget(buildRepoModulePath(repo.id)),
    });
  }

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

  for (const task of tasks.filter((t) => t.status === 'paused_error')) {
    items.push({
      id: `tsk-${task.id}`,
      group: '断点恢复',
      title: task.title,
      subtitle: task.statusLabel,
      keywords: task.id,
      onSelect: () => onNavigateTarget(`/operations?selectedId=${task.id}`),
    });
  }

  return items;
}
