import { type DriftHost, type DriftItem, isApiClientError } from '@solomast/api-client';
import type { SemanticTone } from '../../../../../shared/components/ui/badge';

export type Row = { host: DriftHost; item: DriftItem };
export const kinds: Record<string, string> = {
  docker: 'Docker 容器',
  site: '托管网站',
  nginx: 'Nginx 配置',
  systemd: 'systemd 服务',
  cron: '定时任务',
};
export const strategies: Record<string, string> = {
  observe: '仅观察',
  assist: '协助管理',
  auto: '自动维护',
};
export const states: Record<string, string> = {
  candidate: '待接入',
  ignored: '已忽略',
  matched: '一致',
  changed: '待确认',
  failed: '已停用自动维护',
  deferred: '已暂缓',
  protected: '受保护',
  unknown: '待核实',
};
export const events: Record<string, string> = {
  ...states,
  auto: '尝试自动恢复',
  restore: '请求恢复',
  unconfirmed: '恢复未验证',
  verified: '恢复已验证',
  enroll: '接入配置管理',
  adopt: '采纳实际值',
  ignore: '忽略本次发现',
  defer: '暂缓处理',
  policy: '修改策略',
};
export function tone(state: string): SemanticTone {
  if (state === 'failed') return 'error';
  if (state === 'changed' || state === 'unknown') return 'warn';
  if (state === 'matched') return 'ok';
  return state === 'candidate' ? 'accent' : 'neutral';
}
export const time = (value: string) =>
  value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '尚未检查';
export const short = (value: string) =>
  value.length === 64 ? `${value.slice(0, 10)}…` : value || '未设定';
export const groups = [
  { id: 'all', label: '全部', states: [] },
  { id: 'changes', label: '待确认', states: ['changed', 'failed'] },
  { id: 'candidates', label: '新发现', states: ['candidate'] },
  { id: 'unknown', label: '待核实', states: ['unknown', 'protected'] },
  { id: 'matched', label: '一致', states: ['matched'] },
  { id: 'later', label: '暂缓与忽略', states: ['deferred', 'ignored'] },
];
export function groupOf(item: DriftItem) {
  return groups.findIndex((g) => g.states.includes(item.state));
}
export function problem(error: unknown) {
  if (isApiClientError(error)) {
    switch (error.code) {
      case 'SECURE_DEVICE_CHANNEL_REQUIRED':
        return '请通过 HTTPS 或本机地址打开配置漂移。';
      case 'DEVICE_OWNER_REQUIRED':
        return '仅工作空间所有者中的面板超级管理员可以管理配置漂移。';
      case 'DRIFT_CHANGED':
        return '资源或权限已变化，请查看最新读数，再决定如何处理。';
      case 'DRIFT_BUSY':
        return '这台设备正在核对配置，请稍后重试。';
      case 'DRIFT_UNCONFIRMED':
        return '未能验证恢复结果。请先重新检查设备，确认当前配置。';
      case 'DRIFT_UNAVAILABLE':
        return '未能读取设备。请检查设备版本、连接和应用管理权限，已有记录仍然保留。';
    }
  }
  return '无法核对配置，请检查连接并刷新。';
}

export function portSummary({ expectedPorts, actualPorts }: DriftItem) {
  if (!expectedPorts || expectedPorts === actualPorts) return actualPorts;
  return `${expectedPorts} → ${actualPorts || '未识别'}`;
}
