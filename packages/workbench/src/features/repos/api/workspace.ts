import {
  type GitPullState,
  type GitRepository,
  getGitDiagnostics,
  getGitRepositoryStats,
  getGitService,
  isForbiddenError,
  listGitGrants,
  listGitMirrors,
  listGitRepositories,
  type SoloMastApiClient,
} from '@solomast/api-client';
import { queryOptions, useQueries, useQuery } from '@tanstack/react-query';
import { useApiClient } from '../../../core/api-context';
import type { RepoSidebarItem } from '../../../core/repo-space-types';
import { useWorkspace } from '../../../core/workspace-context';
import { useRefreshModeStore } from '../../../shared/hooks/use-refresh-mode';
import { gitReader, repoKey, type WorkspaceScope, workspaceScope } from './reader';

export function useRepoInterval() {
  const mode = useRefreshModeStore((s) => s.mode);
  return mode === 'manual'
    ? false
    : mode === 'realtime'
      ? 10000
      : mode === 'low_data'
        ? 60000
        : 30000;
}

export function useRepositories(workspaceId: string, includeDeleted = false, live = false) {
  const interval = useRepoInterval();
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'repos', 'list', includeDeleted],
    refetchInterval: live ? interval : false,
    enabled: !!workspaceId,
    queryFn: async ({ signal }) => {
      const items: GitRepository[] = [];
      for (;;) {
        const page = await listGitRepositories({
          client,
          signal,
          path: { workspaceId },
          query: { limit: 100, offset: items.length, includeArchived: true, includeDeleted },
        });
        items.push(...page.items);
        if (page.items.length < 100)
          return items.sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt));
      }
    },
  });
}
export function useHost(workspaceId: string, live = false) {
  const client = useApiClient();
  const interval = useRepoInterval();
  const { user } = useWorkspace();
  const shared = {
    enabled: !!workspaceId,
    retry: false,
    refetchInterval: live ? interval : false,
  } as const;
  const service = useQuery({
    ...shared,
    queryKey: [workspaceId, 'repos', 'service'],
    queryFn: ({ signal }) => getGitService({ client, signal }),
  });
  const canDiagnose =
    !!workspaceId && user?.role === 'super_admin' && service.data?.state === 'running';
  const diagnostics = useQuery({
    ...shared,
    enabled: canDiagnose,
    queryKey: [workspaceId, 'repos', 'diagnostics'],
    queryFn: ({ signal }) => getGitDiagnostics({ client, signal }),
  });
  return {
    service,
    diagnostics: {
      // Disabled queries retain cached data after the service stops or privileges change.
      data: canDiagnose && !diagnostics.error ? diagnostics.data : undefined,
      isLoading: diagnostics.isLoading,
    },
    async refresh() {
      const latest = await service.refetch();
      // Enabling the query on a transition to running already triggers the first fetch.
      if (canDiagnose && latest.isSuccess && latest.data.state === 'running') {
        await diagnostics.refetch();
      }
    },
  };
}

export function statsOptions(client: SoloMastApiClient, scope: WorkspaceScope) {
  return queryOptions({
    queryKey: [...repoKey(scope), 'stats'],
    queryFn: ({ signal }) => getGitRepositoryStats({ client, path: scope, signal }),
  });
}

export function mirrorListOptions(client: SoloMastApiClient, scope: WorkspaceScope) {
  return queryOptions({
    queryKey: [...repoKey(scope), 'pull-mirror'],
    retry: false,
    queryFn: ({ signal }) => listGitMirrors({ client, path: scope, signal }),
  });
}

export function mirrorOptions(client: SoloMastApiClient, scope: WorkspaceScope) {
  return queryOptions({
    ...mirrorListOptions(client, scope),
    select: (data) => data.items.some((m) => m.enabled && m.direction === 'pull'),
  });
}

export function useWriteAccess(scope: WorkspaceScope, repo?: GitRepository) {
  const client = useApiClient();
  const { user } = useWorkspace();
  const ready = !!repo && repo.state === 'ready' && !repo.deletedAt && !repo.archivedAt;
  const mirror = useQuery({ ...mirrorOptions(client, scope), enabled: ready });
  const grants = useQuery({
    queryKey: [...repoKey(scope), 'grants', user?.id],
    retry: false,
    enabled: !!repo && !repo.deletedAt && !!user,
    queryFn: ({ signal }) => listGitGrants({ client, path: scope, signal }),
  });
  const own =
    grants.data?.items.filter(
      (g) => g.userId === user?.id && (!g.expiresAt || Date.parse(g.expiresAt) > Date.now()),
    ) ?? [];
  // Owners have implicit full access. Both probes are admin-only, so a member's 403
  // leaves admission to the server. Other failures must not enable writes.
  const canWrite = grants.isSuccess
    ? !own.length ||
      own.some(
        (g) =>
          ['admin', 'maintainer', 'developer'].includes(g.role) ||
          g.extraActions?.includes('write'),
      )
    : isForbiddenError(grants.error);
  return {
    grants: grants.isSuccess ? grants.data.items : undefined,
    isAdmin: grants.isSuccess,
    mirror: mirror.data,
    writable:
      ready && canWrite && !mirror.data && (mirror.isSuccess || isForbiddenError(mirror.error)),
    checking: grants.isLoading || mirror.isLoading,
  };
}

export function useReposSidebarSummary(workspaceId: string, activeRepoId?: string) {
  const client = useApiClient();
  const list = useRepositories(workspaceId);
  const { service, diagnostics } = useHost(workspaceId);
  const scope: WorkspaceScope = {
    mode: 'workspace',
    workspaceId,
    repositoryId: activeRepoId ?? '',
  };
  const enabled = Boolean(workspaceId && activeRepoId);
  const pulls = useQuery({ ...gitReader(client, scope).pulls('open'), enabled });
  const mirror = useQuery({ ...mirrorOptions(client, scope), enabled });
  const repos: RepoSidebarItem[] = (list.data ?? []).map((r) => ({
    id: r.id,
    name: r.name,
    visibility: r.visibility,
    defaultBranch: r.defaultBranch,
    archived: !!r.archivedAt,
    deleted: !!r.deletedAt,
    openPrCount: r.id === activeRepoId ? pulls.data?.length : undefined,
    pullMirrorReadOnly: r.id === activeRepoId ? mirror.data : undefined,
  }));
  return {
    repos,
    gitHost: {
      state: service.data?.state ?? diagnostics.data?.state ?? 'unknown',
      hooksHealthy: diagnostics.data?.hooksHealthy,
      gitVersion: diagnostics.data?.gitVersion,
    },
  };
}

export function useRepoPulls(repos: GitRepository[], state?: GitPullState) {
  const client = useApiClient();
  const refetchInterval = useRepoInterval();
  const results = useQueries({
    queries: repos.map((r) => ({
      ...gitReader(client, workspaceScope(r)).pulls(state),
      refetchInterval,
    })),
  });
  const rows = results
    .flatMap((result, i) =>
      (result.data ?? []).map((pull) => ({ pull, repo: repos[i] as GitRepository })),
    )
    .sort((a, b) => Date.parse(b.pull.updatedAt) - Date.parse(a.pull.updatedAt));
  return {
    rows,
    loading: results.some((r) => r.isPending),
    failed: results.some((r) => r.isError),
  };
}
