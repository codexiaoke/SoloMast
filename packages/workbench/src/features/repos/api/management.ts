import {
  type GitRepository,
  listGitForks,
  listGitProtectionRules,
  type SoloMastApiClient,
  setGitRepositoryStar,
} from '@solomast/api-client';
import { queryOptions, useMutation, useQueryClient } from '@tanstack/react-query';
import { useApiClient } from '../../../core/api-context';
import { useToastStore } from '../../../shared/hooks/use-toast';
import { repoKey, type WorkspaceScope } from './reader';

export function forkOptions(client: SoloMastApiClient, path: WorkspaceScope) {
  return queryOptions({
    queryKey: [...repoKey(path), 'forks'],
    queryFn: async ({ signal }) => {
      const items: GitRepository[] = [];
      for (;;) {
        const page = await listGitForks({
          client,
          path,
          signal,
          query: { limit: 100, offset: items.length },
        });
        items.push(...page.items);
        if (page.items.length < 100) return items;
      }
    },
  });
}

export function protectionOptions(client: SoloMastApiClient, path: WorkspaceScope) {
  return queryOptions({
    queryKey: [...repoKey(path), 'protection'],
    queryFn: ({ signal }) => listGitProtectionRules({ client, path, signal }),
  });
}

// Match the server's short branch glob syntax without turning user input into a regular expression.
export function matchesBranch(pattern: string, branch: string) {
  let positions = new Set([0]);
  for (let i = 0; i < pattern.length; i++) {
    const next = new Set<number>();
    const star = pattern[i] === '*';
    const deep = star && pattern[i + 1] === '*';
    const segment = deep && (i === 0 || pattern[i - 1] === '/') && pattern[i + 2] === '/';
    for (const p of positions) {
      if (!star) {
        if (branch[p] === pattern[i]) next.add(p + 1);
        continue;
      }
      next.add(p);
      for (let j = p; j < branch.length && (deep || branch[j] !== '/'); j++) {
        if (!segment || branch[j] === '/') next.add(j + 1);
      }
    }
    positions = next;
    if (deep) i += segment ? 2 : 1;
  }
  return positions.has(branch.length);
}

export function useRepoAction<T, V = void>(
  scope: WorkspaceScope,
  mutationFn: (input: V) => Promise<T>,
  done?: (result: T) => void,
) {
  const cache = useQueryClient();
  return useMutation({
    mutationKey: [...repoKey(scope), 'change'],
    mutationFn,
    gcTime: 0,
    onSuccess: (result) => {
      // Writes can move refs, change PR gates and invalidate the sidebar's repository summary together.
      void cache.invalidateQueries({ queryKey: repoKey(scope) });
      void cache.invalidateQueries({ queryKey: [scope.workspaceId, 'repos', 'list'] });
      done?.(result);
    },
  });
}

export function useToggleStar(scope: WorkspaceScope) {
  const client = useApiClient();
  const cache = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationKey: [...repoKey(scope), 'star'],
    mutationFn: (starred: boolean) =>
      setGitRepositoryStar({ client, path: scope, body: { starred } }),
    onSuccess: (result) => {
      toast(result.starred ? '已收藏仓库' : '已取消收藏');
      void cache.invalidateQueries({ queryKey: repoKey(scope) });
      void cache.invalidateQueries({ queryKey: [scope.workspaceId, 'repos', 'list'] });
    },
  });
}
