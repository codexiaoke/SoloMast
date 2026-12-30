import { type AgentReport, createApiClient, type WorkItem } from '@solomast/api-client';
import { QueryClient } from '@tanstack/react-query';
import { describe, expect, it } from 'vitest';

import { workItemsQueryOptions } from '../../../../core/work-items-api';
import { buildTree, treeView } from './work-item-tree';
import {
  type ItemFilters,
  itemActivity,
  itemRow,
  localFields,
  matchingItems,
  readLocalFields,
  sortItems,
} from './work-items';

const base: WorkItem = {
  id: 'wit_01abcde',
  workspaceId: 'wks_1',
  projectId: 'prj_1',
  title: 'Existing',
  description: 'Notes',
  status: 'todo',
  priority: 'medium',
  dueDate: null,
  plannedDate: null,
  assigneeId: null,
  createdBy: 'usr_1',
  tags: [],
  personalOnly: false,
  completedAt: null,
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
};
const filters: ItemFilters = { kind: 'all', search: '', priority: 'all', sort: 'recent' };

describe('project work items', () => {
  it('prefers explicit Agent updates, including clears, and keeps untouched legacy data', () => {
    const legacy = localFields.parse({
      parentId: 'prior',
      branch: 'old',
      kind: 'bug',
      criteria: 'legacy',
      subtasks: [{ id: 's1', title: 'Legacy check', done: false }],
      comments: [{ id: 'c', text: 'Note', createdAt: base.createdAt }],
    });
    const details = {
      agentId: 'agt_1',
      agentName: 'Agent',
      parentId: '',
      branch: '',
      checklist: [],
    };
    const row = itemRow({ ...base, details }, 'solo', legacy);
    expect(row.fields).toMatchObject({
      parentId: '',
      branch: '',
      subtasks: [],
      kind: 'bug',
      criteria: 'legacy',
      agentId: 'agt_1',
      comments: legacy.comments,
    });
    expect(
      itemRow(
        {
          ...base,
          details: {
            ...details,
            parentId: 'next',
            kind: 'epic',
            checklist: [{ title: 'Done', done: true }],
          },
        },
        'solo',
      ).fields,
    ).toMatchObject({ parentId: 'next', kind: 'epic', subtasks: [{ title: 'Done', done: true }] });
  });

  it('keeps existing work visible as tasks and isolates invalid local records', () => {
    const fields = readLocalFields(
      JSON.stringify({ bad: { subtasks: [null] }, ok: { kind: 'bug' } }),
    );
    expect(fields.bad).toBeUndefined();
    expect(fields.ok?.kind).toBe('bug');
    expect(itemRow(base, 'solo').fields.kind).toBe('task');
  });
  it('combines type, priority and case-insensitive search, and keeps undated work last', () => {
    const task = itemRow(base, 'solo');
    const bug = itemRow(
      { ...base, id: 'wit_01fghij', priority: 'urgent', dueDate: '2027-02-10' },
      'solo',
      localFields.parse({ kind: 'bug', branch: 'Fix/Reports' }),
    );
    const rows = [task, bug];
    for (const search of [' fix/REPORTS ', bug.code.toLowerCase()]) {
      expect(matchingItems(rows, { ...filters, kind: 'bug', priority: 'urgent', search })).toEqual([
        bug,
      ]);
    }
    expect(matchingItems(rows, { ...filters, kind: 'task', priority: 'urgent' })).toEqual([]);
    expect(sortItems(rows, 'due')).toEqual([bug, task]);
    expect(sortItems(rows, 'priority')).toEqual([bug, task]);
    expect(rows[0]).toBe(task);
  });
  it('excludes reports from other projects, agents and branches and interleaves comments', () => {
    const report: AgentReport = {
      id: 'r1',
      workspaceId: 'wks_1',
      projectId: 'prj_1',
      agentId: 'agt_1',
      status: 'working',
      summary: 'Test',
      branch: 'feat/list',
      syncState: 'clean',
      handoverNote: '',
      createdAt: base.createdAt,
    };
    const comment = { id: 'c1', text: 'Newer', createdAt: '2026-12-02T00:00:00Z' };
    const fields = localFields.parse({
      agentId: 'agt_1',
      branch: 'feat/list',
      comments: [comment],
    });
    expect(
      itemActivity(
        [
          report,
          { ...report, agentId: 'agt_2' },
          { ...report, projectId: 'prj_2' },
          { ...report, branch: 'main' },
          { ...report, workItemId: 'wit_2' },
          { ...report, agentId: 'agt_2', workItemId: 'wit_1' },
        ],
        'prj_1',
        fields,
        'wit_1',
      ),
    ).toEqual([comment, report, { ...report, agentId: 'agt_2', workItemId: 'wit_1' }]);
  });
  it('loads the entire project without changing the schedule page limit', async () => {
    const client = createApiClient('https://panel.test');
    const offsets: string[] = [];
    const rows = Array.from({ length: 103 }, (_, i) => ({ ...base, id: `wit_${i}` }));
    client.setConfig({
      fetch: async (request) => {
        const params = new URL(request instanceof Request ? request.url : request).searchParams;
        const offset = Number(params.get('offset'));
        offsets.push(String(offset));
        return Response.json({ items: rows.slice(offset, offset + 100), total: rows.length });
      },
    });
    const cache = new QueryClient();
    const items = await cache.fetchQuery(
      workItemsQueryOptions(client, 'wks_1', { projectId: 'prj_1' }),
    );
    expect(items).toEqual(rows);
    expect(
      await cache.fetchQuery(workItemsQueryOptions(client, 'wks_1', { scope: 'my' })),
    ).toHaveLength(100);
    expect(offsets).toEqual(['0', '100', '0']);
    cache.clear();
  });
});

describe('project hierarchy', () => {
  function node(id: string, parentId = '', status: WorkItem['status'] = 'todo') {
    return itemRow({ ...base, id, title: id, status }, 'demo', localFields.parse({ parentId }));
  }

  it('rolls up terminal work only and leaves the parent status independent', () => {
    const tree = buildTree([
      node('api', 'feature', 'done'),
      node('scope'),
      node('ui', 'feature'),
      node('feature', 'scope', 'done'),
      node('removed', 'scope', 'canceled'),
    ]);
    expect(tree.byId.get('scope')).toMatchObject({ done: 1, total: 2, item: { status: 'todo' } });
    expect(tree.byId.get('api')?.depth).toBe(2);
    expect(tree.ordered.map((r) => r.item.id)).toEqual([
      'scope',
      'feature',
      'api',
      'ui',
      'removed',
    ]);
  });

  it('preserves the path to a matching child without adding ancestors to the board', () => {
    const tree = buildTree([
      node('api', 'feature'),
      node('scope'),
      node('ui', 'feature'),
      node('feature', 'scope'),
    ]);
    const filtered = treeView(tree, { ...filters, search: 'api' }, new Set());
    expect(filtered.list.map((r) => r.item.id)).toEqual(['scope', 'feature', 'api']);
    expect(filtered.board.map((r) => r.item.id)).toEqual(['api']);
    expect(treeView(tree, filters, new Set(['scope'])).list.map((r) => r.item.id)).toEqual([
      'scope',
    ]);
  });

  it('recovers orphaned and cyclic links and keeps each row reachable once', () => {
    const tree = buildTree([
      node('a', 'b'),
      node('b', 'a'),
      node('solo', 'solo'),
      node('orphan', 'missing'),
    ]);
    expect(tree.ordered.map((r) => r.item.id).sort()).toEqual(['a', 'b', 'orphan', 'solo']);
    expect(tree.byId.get('orphan')?.fields.parentId).toBe('');
  });
});
