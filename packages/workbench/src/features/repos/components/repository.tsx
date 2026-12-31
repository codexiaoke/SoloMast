import {
  type GitGrant,
  type GitRepository,
  isApiClientError,
  type PublicGitRepository,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { createContext, type ReactNode, useContext } from 'react';
import { useApiClient } from '../../../core/api-context';
import { useWorkspace } from '../../../core/workspace-context';
import { type GitReader, gitReader, type RepoScope, type WorkspaceScope } from '../api/reader';
import { useWriteAccess } from '../api/workspace';
import type { RepoSearch } from '../navigation';
import { Pending } from './common';

export interface RepoPageProps {
  repositoryId: string;
  search: RepoSearch;
}
interface RepoView {
  scope: RepoScope;
  reader: GitReader;
  repo: GitRepository | PublicGitRepository;
  search: RepoSearch;
  refName: string;
  writable: boolean;
  mirror?: boolean;
  isAdmin?: boolean;
  grants?: GitGrant[];
}
export const RepoContext = createContext<RepoView | null>(null);
export function useRepo() {
  const view = useContext(RepoContext);
  if (!view) throw new Error('Missing repository context');
  // Git reports EMPTY_REPOSITORY only for HEAD. Keep the real branch name for writes.
  return { ...view, readRef: view.refName === view.repo.defaultBranch ? 'HEAD' : view.refName };
}

export function useMemberRepo() {
  const view = useRepo();
  const client = useApiClient();
  if (view.scope.mode !== 'workspace' || !('visibility' in view.repo))
    throw new Error('Workspace repository required');
  return { ...view, client, scope: view.scope, repo: view.repo };
}

export function WorkspaceRepo({
  repositoryId,
  search,
  children,
  missing,
  adminOnly,
}: RepoPageProps & { children: ReactNode; missing?: ReactNode; adminOnly?: boolean }) {
  const { workspace } = useWorkspace();
  const scope: WorkspaceScope = { mode: 'workspace', workspaceId: workspace.id, repositoryId };
  const reader = gitReader(useApiClient(), scope);
  const info = useQuery(reader.repository());
  const repo = info.data && 'visibility' in info.data ? info.data : undefined;
  const { writable, mirror, checking, isAdmin, grants } = useWriteAccess(scope, repo);
  if (missing && ((isApiClientError(info.error) && info.error.status === 404) || repo?.deletedAt))
    return missing;
  if (info.isError || !repo)
    return (
      <div className="repo-page">
        <Pending error={info.error} />
      </div>
    );
  const refName = search.ref || repo.defaultBranch;
  return (
    <RepoContext.Provider
      value={{ scope, repo, reader, search, refName, writable, mirror, isAdmin, grants }}
    >
      <div
        key={JSON.stringify([workspace.id, repositoryId, refName, search.path, search.view])}
        className="repo-page repo-stack"
      >
        {!adminOnly && !writable && !checking && (
          <div className="repo-sub">
            {repo.archivedAt
              ? '已归档，只能浏览和下载'
              : mirror
                ? '拉取镜像，只能浏览和下载'
                : repo.state !== 'ready'
                  ? '仓库尚未就绪'
                  : '当前为只读视图，未确认仓库写入权限。'}
          </div>
        )}
        {adminOnly && !isAdmin ? (
          <p className="repo-card">{checking ? '正在检查权限…' : '需要仓库管理员权限'}</p>
        ) : (
          children
        )}
      </div>
    </RepoContext.Provider>
  );
}
