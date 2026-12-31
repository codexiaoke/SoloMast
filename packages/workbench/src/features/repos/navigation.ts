import { z } from 'zod';
import { buildRepoModulePath } from '../../core/repo-space-types';
import type { RepoScope } from './api/reader';

const text = z
  .union([z.string(), z.number(), z.boolean()])
  .transform(String)
  .optional()
  .catch(undefined);
const positive = z.coerce.number().int().positive().optional().catch(undefined);
export const repoSearch = z.object({
  tab: z.enum(['code', 'commits', 'branches', 'pulls', 'releases']).optional().catch(undefined),
  ref: text,
  path: text,
  commit: text,
  compare: text,
  q: text,
  author: text,
  pr: positive,
  fromBranch: text,
  line: positive,
  view: z.enum(['tree', 'blob', 'blame']).optional().catch(undefined),
});
export const overviewSearch = z.object({
  q: text,
  filter: z.enum(['all', 'private', 'public', 'archived', 'trash']).optional().catch(undefined),
  sort: z.enum(['updated', 'name']).optional().catch(undefined),
});
export type RepoSearch = z.infer<typeof repoSearch>;
export type OverviewSearch = z.infer<typeof overviewSearch>;
export type RepoTab = NonNullable<RepoSearch['tab']>;
export function target(scope: RepoScope, tab: RepoTab, search: RepoSearch = {}) {
  if (scope.mode === 'public')
    return {
      to: '/public/repos/$workspaceId/$name',
      params: { workspaceId: scope.workspaceId, name: scope.name },
      search: { ...search, tab },
    };
  return { to: buildRepoModulePath(scope.repositoryId, tab), search };
}

export function breadcrumbs(path: string) {
  const parts = path.split('/').filter(Boolean);
  return parts.map((name, i) => ({ name, path: parts.slice(0, i + 1).join('/') }));
}
export function parseComparison(value: string) {
  const match = /^(.+?)(\.{2,3})(.+)$/.exec(value);
  if (!match?.[1] || !match[3]) return undefined;
  return {
    base: match[1],
    head: match[3],
    mode: match[2] === '...' ? ('three-dot' as const) : ('two-dot' as const),
  };
}
