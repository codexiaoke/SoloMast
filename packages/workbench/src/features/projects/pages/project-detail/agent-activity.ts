import type { AgentReportStatus, ExternalAgent } from '@solomast/api-client';
import { accessState, credentialState, hasProjectGrant } from '../../../../core/agent-permissions';

export const reportState = {
  working: { label: '进行中', tone: 'accent' },
  blocked: { label: '受阻', tone: 'error' },
  handoff: { label: '已交接', tone: 'warn' },
  completed: { label: '已完成', tone: 'ok' },
} as const satisfies Record<AgentReportStatus, unknown>;

export function projectAgentAccess(
  agents: readonly ExternalAgent[],
  projectId: string,
  now = Date.now(),
) {
  const assigned: ExternalAgent[] = [];
  const available: ExternalAgent[] = [];
  const history: ExternalAgent[] = [];
  for (const agent of agents) {
    if (hasProjectGrant(agent, projectId)) {
      assigned.push(agent);
      continue;
    }
    if (credentialState(agent, now) === '有效') available.push(agent);
    if (agent.latestReport?.projectId === projectId) history.push(agent);
  }
  return { assigned, available, history };
}

export function overlappingWork(
  agents: readonly ExternalAgent[],
  projectId: string,
  now = Date.now(),
) {
  const groups = new Map<string, { kind: 'task' | 'file'; value: string; names: string[] }>();
  function add(kind: 'task' | 'file', value: string, name: string) {
    const key = `${kind}:${value}`;
    const group = groups.get(key);
    if (group) group.names.push(name);
    else groups.set(key, { kind, value, names: [name] });
  }
  for (const agent of agents) {
    const r = agent.latestReport;
    if (
      !r ||
      r.projectId !== projectId ||
      (r.status !== 'working' && r.status !== 'blocked') ||
      accessState(agent, projectId, now) !== '已授权'
    )
      continue;
    const age = now - Date.parse(r.createdAt);
    if (!Number.isFinite(age) || age < 0 || age >= 86_400_000) continue;
    if (r.workItemId) add('task', r.workItemId, agent.name);
    for (const file of new Set(r.files)) if (file) add('file', file, agent.name);
  }
  return Array.from(groups.values()).filter((group) => group.names.length > 1);
}
