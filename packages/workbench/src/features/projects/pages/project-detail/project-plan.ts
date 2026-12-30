import type { ProjectIteration, ProjectMilestone, WorkItem } from '@solomast/api-client';

export type PlanSearch = { iteration?: string; plan?: 'milestones' | 'releases' };

export const planStates = {
  planned: { label: '计划中', tone: 'neutral' },
  active: { label: '进行中', tone: 'accent' },
  completed: { label: '已完成', tone: 'ok' },
  reached: { label: '已达成', tone: 'ok' },
  canceled: { label: '已取消', tone: 'neutral' },
} as const;

export function iterationGroups(items: ProjectIteration[]) {
  return (['active', 'planned', 'completed', 'canceled'] as const)
    .map((status) => ({ status, items: items.filter((i) => i.status === status) }))
    .filter((group) => group.items.length);
}

export function iterationTasks(ids: string[], tasks: WorkItem[]) {
  const index = new Map(
    tasks.filter((t) => !t.personalOnly && t.status !== 'inbox').map((t) => [t.id, t]),
  );
  const items = ids.flatMap((id) => index.get(id) ?? []);
  const total = items.filter((i) => i.status !== 'canceled').length;
  const done = items.filter((i) => i.status === 'done').length;
  return {
    items,
    missing: ids.length - items.length,
    done,
    total,
    percent: total ? Math.round((100 * done) / total) : 0,
  };
}

export function releaseHistory(iterations: ProjectIteration[]) {
  return iterations
    .flatMap((iteration) => iteration.releases.map((release) => ({ iteration, release })))
    .sort((a, b) => b.release.publishedOn.localeCompare(a.release.publishedOn));
}

export function milestoneOrder(milestones: ProjectMilestone[], today: string) {
  return milestones.map((item) => ({
    item,
    overdue: Boolean(
      item.targetDate &&
        item.targetDate < today &&
        (item.status === 'active' || item.status === 'planned'),
    ),
  }));
}

export function iterationDates(row: ProjectIteration) {
  if (row.startDate && row.targetDate) return `${row.startDate} — ${row.targetDate}`;
  if (row.startDate) return `${row.startDate} 开始`;
  if (row.targetDate) return `${row.targetDate} 截止`;
  return '日期待定';
}
