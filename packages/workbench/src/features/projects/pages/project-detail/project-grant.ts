import type {
  AgentPermissionMode,
  AgentProjectGrant,
  ExternalAgent,
  UpsertAgentProjectGrantRequest,
} from '@solomast/api-client';
import { availableModes } from '../../../../core/agent-permissions';
import { memoryDate } from './project-memory';

const intervals = [
  { id: '1', label: '1 小时' },
  { id: '24', label: '1 天' },
  { id: '168', label: '7 天' },
  { id: '720', label: '30 天' },
];

export const modeHelp: Record<AgentPermissionMode, string> = {
  read_only: '可查看项目内容，不能修改工作项或提交进度。',
  develop: '可更新工作项、文档和记忆，提交进度与交接记录。',
  ops: '包含开发协作权限。部署预演功能尚未开放。',
};

export function grantForm(
  agent: ExternalAgent,
  grant: AgentProjectGrant | undefined,
  selectedMode?: AgentPermissionMode,
  selectedDuration?: string,
  now = Date.now(),
) {
  const options = availableModes(agent);
  const initialMode =
    options.find((o) => o.id === grant?.permissionMode)?.id ??
    (grant ? agent.permissionMode : 'read_only');
  const mode = options.find((o) => o.id === selectedMode)?.id ?? initialMode;
  const limit = agent.expiresAt ? Date.parse(agent.expiresAt) : Number.POSITIVE_INFINITY;
  const deadline = grant?.expiresAt ? Date.parse(grant.expiresAt) : Number.POSITIVE_INFINITY;
  const expired = deadline <= now;
  const hasDeadline = !expired && deadline < limit;
  const initialDuration = hasDeadline ? 'current' : 'credential';
  const durations = [
    ...(hasDeadline ? [{ id: 'current', label: '保留原到期时间' }] : []),
    ...intervals.filter((o) => now + Number(o.id) * 3_600_000 < limit),
    { id: 'credential', label: agent.expiresAt ? '随凭证到期' : '长期有效' },
  ];
  const duration = durations.find((d) => d.id === selectedDuration)?.id ?? initialDuration;
  const hours = duration === 'credential' || duration === 'current' ? null : Number(duration);
  const expiresAt =
    duration === 'current'
      ? grant?.expiresAt
      : hours
        ? new Date(now + hours * 3_600_000).toISOString()
        : agent.expiresAt;
  const keepExpiry = !!grant && !expired && duration === initialDuration;
  // A legacy grant can exceed the credential ceiling. Editing only the expiry must
  // preserve its stored mode while the UI continues to show the effective permission.
  const body: UpsertAgentProjectGrantRequest = {
    ...(grant && { grantId: grant.id }),
    permissionMode: grant && mode === initialMode ? grant.permissionMode : mode,
    ...(keepExpiry ? { keepExpiry: true } : { expiresInHours: hours }),
  };
  return {
    options,
    mode,
    durations,
    duration,
    expired,
    expiresAt,
    body,
    expiryHelp: !expiresAt
      ? '没有固定到期时间，可随时撤回本项目的授权。'
      : hours
        ? `从保存时起计算，预计 ${memoryDate(expiresAt)} 到期。`
        : `有效至 ${memoryDate(expiresAt)}。`,
    changed: !keepExpiry || mode !== initialMode,
  };
}
