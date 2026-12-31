import {
  AlertIcon,
  BellIcon,
  BranchIcon,
  CalendarIcon,
  ClockIcon,
  GlobeIcon,
  IdeaIcon,
  KeyIcon,
  LayersIcon,
  LockIcon,
  MessageIcon,
  OverviewIcon,
  ServerIcon,
  ShieldIcon,
  SlidersIcon,
  SparkIcon,
  TerminalIcon,
  TimelineIcon,
  UsersIcon,
} from '../icons/glyphs';
import type { PrimaryDomainId } from './navigation-rails';

export interface SidebarLeafItem {
  key: string;
  label: string;
  to: string;
  icon: typeof OverviewIcon;
  badge?: number;
  badgeTone?: 'alert' | 'neutral';
  /** Marks modules whose backend APIs are not connected yet. */
  unconnected?: boolean;
}

/** Returns crisp L2 menu items for the active L1 pillar with clear unconnected status hints. */
export function getDomainSidebarItems(
  domain: PrimaryDomainId,
  pausedTaskCount: number,
  isDesktop = false,
): readonly SidebarLeafItem[] {
  if (domain === 'workspace') {
    return [
      { key: 'overview', label: '概览', to: '/', icon: OverviewIcon },
      { key: 'my-work', label: '我的日程', to: '/my-work', icon: CalendarIcon },
      {
        key: 'tasks',
        label: '后台任务',
        to: '/operations',
        icon: ClockIcon,
        badge: pausedTaskCount,
        badgeTone: pausedTaskCount > 0 ? 'alert' : 'neutral',
      },
      { key: 'timeline', label: '操作时间线', to: '/timeline', icon: TimelineIcon },
    ];
  }

  if (domain === 'projects') {
    return [
      { key: 'projects-all', label: '项目列表', to: '/projects', icon: LayersIcon },
      { key: 'ideas', label: '想法池', to: '/ideas', icon: IdeaIcon },
      { key: 'releases', label: '制品与分发', to: '/releases', icon: GlobeIcon },
      { key: 'analytics', label: '运营数据', to: '/analytics', icon: SparkIcon },
      { key: 'feedback', label: '用户反馈', to: '/feedback', icon: MessageIcon },
      { key: 'errors', label: '应用异常', to: '/errors', icon: AlertIcon },
    ];
  }

  if (domain === 'repos') {
    return [
      { key: 'repos', label: '全部仓库', to: '/repos', icon: BranchIcon },
      { key: 'repos-pulls', label: '合并请求', to: '/repos/pulls', icon: MessageIcon },
      { key: 'repos-imports', label: '导入迁入', to: '/repos/imports', icon: LayersIcon },
    ];
  }
  if (domain === 'ai') {
    return [
      { key: 'ai-models', label: '模型管理', to: '/agents?tab=models', icon: SlidersIcon },
      { key: 'ai-sessions', label: '云端会话', to: '/agents?tab=sessions', icon: SparkIcon },
    ];
  }

  if (domain === 'ops') {
    return [
      {
        key: 'ops-devices',
        label: '服务器与设备',
        to: '/devices',
        icon: ServerIcon,
      },
      {
        key: 'ops-apps',
        label: '应用商店',
        to: '/infrastructure?tab=apps',
        icon: LayersIcon,
      },
      {
        key: 'ops-network',
        label: '网站管理',
        to: '/infrastructure?tab=sites',
        icon: GlobeIcon,
      },
      {
        key: 'ops-frp',
        label: '内网穿透',
        to: '/infrastructure?tab=frp',
        icon: GlobeIcon,
        unconnected: true,
      },
      {
        key: 'ops-runtimes',
        label: '运行环境',
        to: '/infrastructure?tab=runtimes',
        icon: TerminalIcon,
      },
      {
        key: 'ops-topology',
        label: '资源拓扑',
        to: '/infrastructure?tab=topology',
        icon: ServerIcon,
        unconnected: true,
      },
      {
        key: 'ops-metrics',
        label: '主机监控',
        to: '/observability?tab=metrics',
        icon: SparkIcon,
      },
      {
        key: 'ops-logs',
        label: '日志中心',
        to: '/observability?tab=logs',
        icon: TerminalIcon,
      },
      {
        key: 'ops-backups',
        label: '备份恢复',
        to: '/observability?tab=backups',
        icon: ShieldIcon,
      },
      {
        key: 'ops-drift',
        label: '配置漂移',
        to: '/infrastructure?tab=drift',
        icon: AlertIcon,
        unconnected: true,
      },
    ];
  }

  return [
    { key: 'settings-secrets', label: '密钥管理', to: '/settings?tab=secrets', icon: KeyIcon },
    {
      key: 'settings-agent-credentials',
      label: 'Agent 凭证',
      to: '/settings?tab=agent-credentials',
      icon: ShieldIcon,
    },
    {
      key: 'settings-connections',
      label: '服务连接',
      to: '/settings?tab=connections',
      icon: GlobeIcon,
    },
    {
      key: 'settings-configs',
      label: '配置中心',
      to: '/settings?tab=configs',
      icon: SlidersIcon,
    },
    {
      key: 'settings-notifications',
      label: '通知渠道',
      to: '/settings?tab=notifications',
      icon: BellIcon,
    },
    ...(isDesktop
      ? [
          {
            key: 'settings-desktop',
            label: '客户端',
            to: '/settings?tab=desktop',
            icon: TerminalIcon,
          },
        ]
      : []),
    {
      key: 'settings-team',
      label: '团队与成员',
      to: '/settings?tab=team',
      icon: UsersIcon,
    },
    {
      key: 'settings-security',
      label: '账户与安全',
      to: '/settings?tab=security',
      icon: ShieldIcon,
    },
    { key: 'settings-login', label: '退出登录', to: '/login', icon: LockIcon },
  ];
}
