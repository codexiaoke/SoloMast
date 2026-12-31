import * as git from '@solomast/api-client';
import { queryOptions } from '@tanstack/react-query';

export type WorkspaceScope = { mode: 'workspace'; workspaceId: string; repositoryId: string };
export type RepoScope = WorkspaceScope | { mode: 'public'; workspaceId: string; name: string };
export function workspaceScope(
  repo: Pick<git.GitRepository, 'id' | 'workspaceId'>,
): WorkspaceScope {
  return { mode: 'workspace', workspaceId: repo.workspaceId, repositoryId: repo.id };
}
export function repoKey(scope: RepoScope) {
  return scope.mode === 'public'
    ? (['public', 'repos', scope.workspaceId, scope.name] as const)
    : ([scope.workspaceId, 'repos', scope.repositoryId] as const);
}

type HistoryFilter = NonNullable<git.ListGitCommitsData['query']>;
export function gitReader(client: git.SoloMastApiClient, scope: RepoScope) {
  const { workspaceId } = scope;
  const key = repoKey(scope);
  const guest =
    scope.mode === 'public'
      ? { client, credentials: 'omit' as const, path: { workspaceId, name: scope.name } }
      : null;
  const member = {
    client,
    path: { workspaceId, repositoryId: scope.mode === 'workspace' ? scope.repositoryId : '' },
  };
  const meta = { skipAuthRedirect: !!guest };
  function read<T>(kind: string, params: unknown, load: (signal: AbortSignal) => Promise<T>) {
    return queryOptions({
      queryKey: [...key, kind, params],
      meta,
      // Public URLs are reusable after rename or deletion. Do not retain a prior visitor's files on unmount.
      gcTime: guest ? 0 : undefined,
      queryFn: ({ signal }) => load(signal),
    });
  }
  function history(query: HistoryFilter, signal: AbortSignal) {
    return guest
      ? git.listPublicGitCommits({ ...guest, query, signal })
      : git.listGitCommits({ ...member, query, signal });
  }
  return {
    key,
    meta,
    history,
    repository: () =>
      read<git.PublicGitRepository | git.GitRepository>('info', null, (signal) =>
        guest
          ? git.getPublicGitRepository({ ...guest, signal })
          : git.getGitRepository({ ...member, signal }),
      ),
    branches: () =>
      read('branches', null, (signal) =>
        guest
          ? git.listPublicGitBranches({ ...guest, signal })
          : git.listGitBranches({ ...member, signal }),
      ),
    tags: () =>
      read('tags', null, (signal) =>
        guest
          ? git.listPublicGitTags({ ...guest, signal })
          : git.listGitTags({ ...member, signal }),
      ),
    tree: (ref: string, path?: string) =>
      read('tree', { ref, path }, (signal) => {
        const query = { ref, path };
        return guest
          ? git.getPublicGitTree({ ...guest, query, signal })
          : git.getGitTree({ ...member, query, signal });
      }),
    blob: (ref: string, path: string) =>
      read('blob', { ref, path }, (signal) => {
        const query = { ref, path, maxBytes: 4 * 1024 * 1024 };
        return guest
          ? git.getPublicGitBlob({ ...guest, query, signal })
          : git.getGitBlob({ ...member, query, signal });
      }),
    blame: (ref: string, path: string) =>
      read('blame', { ref, path }, (signal) => {
        const query = { ref, path };
        return guest
          ? git.getPublicGitBlame({ ...guest, query, signal })
          : git.getGitBlame({ ...member, query, signal });
      }),
    insights: (ref?: string) =>
      read('insights', ref ?? '', (signal) => {
        const query = ref ? { ref } : undefined;
        return guest
          ? git.getPublicGitInsights({ ...guest, query, signal })
          : git.getGitInsights({ ...member, query, signal });
      }),
    commits: (query: HistoryFilter) => read('commits', query, (signal) => history(query, signal)),
    commit: (ref: string) =>
      read('commit', ref, (signal) =>
        guest
          ? git.getPublicGitCommit({ ...guest, path: { ...guest.path, ref }, signal })
          : git.getGitCommit({ ...member, path: { ...member.path, ref }, signal }),
      ),
    compare: (query: git.CompareGitRefsData['query']) =>
      read('compare', query, (signal) =>
        guest
          ? git.comparePublicGitRefs({ ...guest, query, signal })
          : git.compareGitRefs({ ...member, query, signal }),
      ),
    search: (ref: string, q: string) =>
      read('search', { ref, q }, (signal) => {
        const query = { ref, q, ignoreCase: true };
        return guest
          ? git.searchPublicGitCode({ ...guest, query, signal })
          : git.searchGitCode({ ...member, query, signal });
      }),
    archive: (ref: string, format: git.GitArchiveFormat) => {
      const opts = { query: { ref, format }, parseAs: 'blob' as const };
      return guest
        ? git.getPublicGitArchive({ ...guest, ...opts })
        : git.getGitArchive({ ...member, ...opts });
    },
    pulls: (state?: git.GitPullState) =>
      read('pulls', state, async (signal) => {
        async function pages(filter?: git.GitPullState) {
          const items: (git.PublicGitPullRequest | git.GitPullRequest)[] = [];
          for (;;) {
            const query = { state: filter, limit: 100, offset: items.length };
            const page = guest
              ? await git.listPublicGitPullRequests({ ...guest, query, signal })
              : await git.listGitPullRequests({ ...member, query, signal });
            items.push(...page.items);
            if (page.items.length < 100) return items;
          }
        }
        if (!guest) return pages(state);
        // Public visibility and non-draft status are separate restrictions in the current API.
        if (state === 'draft') return [];
        const groups = await Promise.all(
          (state ? [state] : (['open', 'closed', 'merged'] as const)).map(pages),
        );
        return groups
          .flat()
          .filter((p) => p.state !== 'draft')
          .sort((a, b) => b.number - a.number);
      }),
    pull: (number: number) =>
      read<git.GitPullRequestDetail | git.PublicGitPullRequest>('pull', number, async (signal) => {
        if (!guest)
          return git.getGitPullRequest({ ...member, path: { ...member.path, number }, signal });
        const item = await git.getPublicGitPullRequest({
          ...guest,
          path: { ...guest.path, number },
          signal,
        });
        if (item.state === 'draft')
          throw new git.ApiClientError({
            status: 404,
            code: 'PULL_REQUEST_NOT_FOUND',
            message: 'Pull request not found.',
          });
        return item;
      }),
    pullDiff: (number: number, headOid: string, baseOid: string) =>
      read('pull-diff', { number, headOid, baseOid }, (signal) =>
        guest
          ? git.getPublicGitPullRequestDiff({ ...guest, path: { ...guest.path, number }, signal })
          : git.getGitPullRequestDiff({ ...member, path: { ...member.path, number }, signal }),
      ),
    threads: (number: number) =>
      read<git.GitPrThreadList | git.PublicGitPrThreadList>('threads', number, (signal) =>
        guest
          ? git.listPublicGitPrThreads({ ...guest, path: { ...guest.path, number }, signal })
          : git.listGitPrThreads({ ...member, path: { ...member.path, number }, signal }),
      ),
    reviews: (number: number) =>
      read<git.GitPrReviewList | git.PublicGitPrReviewList>('reviews', number, (signal) =>
        guest
          ? git.listPublicGitPrReviews({ ...guest, path: { ...guest.path, number }, signal })
          : git.listGitPrReviews({ ...member, path: { ...member.path, number }, signal }),
      ),
    attachment: (releaseId: string, attachmentId: string) => {
      const parseAs = 'blob' as const;
      return guest
        ? git.downloadPublicGitAttachment({
            ...guest,
            parseAs,
            path: { ...guest.path, releaseId, attachmentId },
          })
        : git.downloadGitAttachment({
            ...member,
            parseAs,
            path: { ...member.path, releaseId, attachmentId },
          });
    },
    releases: (limit = 100, offset = 0) =>
      read('releases', { limit, offset }, (signal) => {
        const query = { limit, offset };
        return guest
          ? git.listPublicGitReleases({ ...guest, query, signal })
          : git.listGitReleases({ ...member, query, signal });
      }),
  };
}
export type GitReader = ReturnType<typeof gitReader>;
