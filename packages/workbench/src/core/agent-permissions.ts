import type { AgentPermissionMode, ExternalAgent, Project } from '@solomast/api-client';

export function credentialState(agent: ExternalAgent, now = Date.now()) {
  if (agent.revokedAt) return '已停用';
  if (agent.expiresAt && Date.parse(agent.expiresAt) <= now) return '凭证已过期';
  return '有效';
}

/** Includes expired and disabled grants so they remain visible for review or removal. */
export function hasProjectGrant(agent: ExternalAgent, projectId: string) {
  return agent.allProjects || agent.grants.some((grant) => grant.projectId === projectId);
}

export function accessState(agent: ExternalAgent, projectId: string, now = Date.now()) {
  const state = credentialState(agent, now);
  if (state !== '有效') return state;
  if (agent.allProjects) return '已授权';
  const grant = agent.grants.find((g) => g.projectId === projectId);
  if (!grant) return '未授权';
  if (grant.expiresAt && Date.parse(grant.expiresAt) <= now) return '授权已过期';
  return '已授权';
}

const modes = [
  { id: 'read_only', label: '只读查询' },
  { id: 'develop', label: '开发协作' },
  { id: 'ops', label: '运维部署' },
] as const;

export function availableModes(agent: ExternalAgent) {
  return modes.slice(0, modes.findIndex((m) => m.id === agent.permissionMode) + 1);
}

export function permissionLabel(agent: ExternalAgent, mode: AgentPermissionMode) {
  const options = availableModes(agent);
  return (options.find((m) => m.id === mode) ?? options.at(-1))?.label;
}

export function credentialProjects(
  agent: ExternalAgent,
  projectId: string | undefined,
  projects: readonly Pick<Project, 'id' | 'name'>[],
  now = Date.now(),
) {
  const names = new Map(projects.map((p) => [p.id, p.name]));
  const grants = agent.allProjects
    ? projects.map((p) => ({ projectId: p.id, permissionMode: agent.permissionMode }))
    : agent.grants;
  return grants
    .map(({ projectId: id, permissionMode }) => {
      const permission = permissionLabel(agent, permissionMode);
      const configured = modes.find((m) => m.id === permissionMode)?.label;
      return {
        id,
        name: names.get(id),
        current: id === projectId,
        status: accessState(agent, id, now),
        permission,
        limitedFrom: configured !== permission ? configured : undefined,
      };
    })
    .sort((a, b) => Number(b.current) - Number(a.current));
}
