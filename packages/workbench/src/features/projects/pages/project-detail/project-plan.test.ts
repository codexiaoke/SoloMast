import type { ProjectIteration, ProjectMilestone, WorkItem } from '@solomast/api-client';
import { describe, expect, it } from 'vitest';
import { milestoneProgress } from '../../../../core/project-plan';
import {
  iterationDates,
  iterationGroups,
  iterationTasks,
  milestoneOrder,
  releaseHistory,
} from './project-plan';

const iteration: ProjectIteration = {
  id: 'itr_1',
  title: 'API',
  status: 'active',
  version: 1,
  goal: '',
  startDate: '',
  targetDate: '2026-01-01',
  acceptance: '',
  delivery: '',
  blocker: '',
  releases: [],
  workItemIds: [],
  agentId: 'a',
  agentName: 'A',
  updatedAt: '2026-01-01',
};
const task: WorkItem = {
  id: 'wit_1',
  workspaceId: 'ws',
  projectId: 'project',
  title: 'API',
  status: 'done',
  priority: 'high',
  description: '',
  assigneeId: null,
  dueDate: null,
  plannedDate: null,
  personalOnly: false,
  tags: [],
  createdBy: 'user',
  completedAt: null,
  createdAt: '',
  updatedAt: '',
};
const checkpoint: ProjectMilestone = {
  id: 'mls_1',
  iterationId: '',
  title: 'API',
  version: 1,
  status: 'active',
  targetDate: '2026-01-01',
  reachedOn: '',
  result: '',
  agentId: 'a',
  agentName: 'A',
  updatedAt: '2026-01-01',
};
describe('project plan', () => {
  it('counts only explicit project tasks and keeps cancellation visible', () => {
    const rows: WorkItem[] = [
      task,
      { ...task, id: '2', status: 'canceled' },
      { ...task, id: '3', status: 'doing' },
      { ...task, id: '4', personalOnly: true },
      { ...task, id: '5', status: 'todo' },
    ];
    const progress = iterationTasks(['3', 'wit_1', '2', '4', 'unknown'], rows);
    expect(progress.items.map((i) => i.id)).toEqual(['3', 'wit_1', '2']);
    expect(progress).toMatchObject({ done: 1, total: 2, percent: 50, missing: 2 });
    expect(iterationTasks([], rows).total).toBe(0);
  });
  it('excludes canceled milestones and flags overdue open dates only', () => {
    const rows: ProjectMilestone[] = [
      checkpoint,
      { ...checkpoint, status: 'reached' },
      { ...checkpoint, status: 'canceled' },
      { ...checkpoint, targetDate: '' },
    ];
    expect(milestoneProgress(rows)).toEqual({ done: 1, total: 3, percent: 33 });
    expect(milestoneOrder(rows, '2026-01-02').map((m) => m.overdue)).toEqual([
      true,
      false,
      false,
      false,
    ]);
    expect(milestoneOrder(rows, '2026-01-01').some((m) => m.overdue)).toBe(false);
  });
  it('keeps active iterations together and sorts real releases independently', () => {
    const release = {
      channel: 'Web',
      version: 'v1',
      publishedOn: '2026-02-28',
      notes: 'Stable',
      agentId: 'a',
      agentName: 'Agent',
      items: [],
    };
    const rows: ProjectIteration[] = [
      { ...iteration, status: 'planned' },
      iteration,
      { ...iteration, id: 'itr_2', releases: [release] },
      { ...iteration, status: 'completed', releases: [{ ...release, publishedOn: '2026-03-01' }] },
    ];
    expect(iterationGroups(rows).map((g) => [g.status, g.items.length])).toEqual([
      ['active', 2],
      ['planned', 1],
      ['completed', 1],
    ]);
    expect(releaseHistory(rows).map((x) => x.release.publishedOn)).toEqual([
      '2026-03-01',
      '2026-02-28',
    ]);
    expect(iterationDates(iteration)).toBe('2026-01-01 截止');
  });
});
