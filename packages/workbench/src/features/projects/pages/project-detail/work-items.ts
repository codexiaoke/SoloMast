import type { AgentReport, WorkItem, WorkItemPriority } from '@solomast/api-client';
import { z } from 'zod';
import { priorities } from '../../../../shared/components/ui/work-item-meta';

export const kinds = [
  { id: 'epic', label: '史诗', tone: 'warn', description: '统筹一组需求或交付目标' },
  { id: 'requirement', label: '需求', tone: 'accent' },
  { id: 'task', label: '任务', tone: 'neutral' },
  { id: 'bug', label: '缺陷', tone: 'error' },
] as const;

export const sortOptions = [
  { id: 'recent', label: '最近更新' },
  { id: 'priority', label: '优先级从高到低' },
  { id: 'due', label: '截止日期从近到远' },
] as const;

export const localFields = z.object({
  kind: z.enum(['task', 'requirement', 'bug', 'epic']).default('task'),
  parentId: z.string().default(''),
  criteria: z.string().default(''),
  agentId: z.string().default(''),
  branch: z.string().default(''),
  subtasks: z.array(z.object({ id: z.string(), title: z.string(), done: z.boolean() })).default([]),
  comments: z
    .array(z.object({ id: z.string(), text: z.string(), createdAt: z.string() }))
    .default([]),
});

export type LocalFields = z.infer<typeof localFields>;
export type Kind = LocalFields['kind'];
export type ItemRow = { item: WorkItem; fields: LocalFields; code: string };
export type ItemFilters = {
  kind: Kind | 'all';
  priority: WorkItemPriority | 'all';
  search: string;
  sort: (typeof sortOptions)[number]['id'];
};

export function readLocalFields(raw: string | null): Record<string, LocalFields> {
  if (!raw) return {};
  const entries = z.record(z.unknown()).parse(JSON.parse(raw));
  const result: Record<string, LocalFields> = {};
  for (const [id, data] of Object.entries(entries)) {
    const parsed = localFields.safeParse(data);
    if (parsed.success) result[id] = parsed.data;
  }
  return result;
}

export function itemRow(item: WorkItem, slug: string, legacy?: LocalFields): ItemRow {
  const prefix =
    slug
      .replace(/[^a-z0-9]/gi, '')
      .slice(0, 3)
      .toUpperCase() || 'WI';
  const old = legacy ?? localFields.parse({});
  const data = item.details;
  return {
    item,
    fields: {
      ...old,
      kind: data?.kind ?? old.kind,
      branch: data?.branch ?? old.branch,
      parentId: data?.parentId ?? old.parentId,
      criteria: data?.criteria ?? old.criteria,
      agentId: data?.agentId ?? old.agentId,
      subtasks: data?.checklist?.map((entry, i) => ({ ...entry, id: String(i) })) ?? old.subtasks,
    },
    code: `${prefix}-${item.id.slice(-5).toUpperCase()}`,
  };
}

export function matchingItems(rows: ItemRow[], filters: ItemFilters) {
  const term = filters.search.trim().toLowerCase();

  return rows.filter(
    ({ item, code, fields }) =>
      (filters.kind === 'all' || filters.kind === fields.kind) &&
      (filters.priority === 'all' || filters.priority === item.priority) &&
      (!term ||
        [
          code,
          item.title,
          item.description,
          fields.branch,
          fields.criteria,
          item.details?.agentName ?? '',
          ...item.tags,
        ].some((s) => s.toLowerCase().includes(term))),
  );
}

export function sortItems(rows: ItemRow[], sort: ItemFilters['sort']) {
  const rank = (p: WorkItemPriority) => priorities.findIndex((o) => o.id === p);
  return [...rows].sort(({ item: a }, { item: b }) => {
    const diff =
      sort === 'due'
        ? (a.dueDate ?? '9999-12-31').localeCompare(b.dueDate ?? '9999-12-31')
        : sort === 'priority'
          ? rank(a.priority) - rank(b.priority)
          : 0;
    return diff || Date.parse(b.updatedAt) - Date.parse(a.updatedAt);
  });
}

export function itemActivity(
  reports: AgentReport[],
  projectId: string,
  fields: LocalFields,
  workItemId: string,
) {
  // Only legacy reports without task IDs need the original agent and branch fallback.
  const relevant = reports.filter(
    (r) =>
      r.projectId === projectId &&
      (r.workItemId
        ? r.workItemId === workItemId
        : r.agentId === fields.agentId && (!fields.branch || r.branch === fields.branch)),
  );
  return [...fields.comments, ...relevant].sort(
    (a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt),
  );
}
