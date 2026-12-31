import type { GitRepository } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { Button } from '../../../../shared/components/ui/button';
import { forkOptions } from '../../api/management';
import { Pending, relative } from '../../components/common';
import { type RepoPageProps, useMemberRepo, WorkspaceRepo } from '../../components/repository';
import { CreateFork } from './create-fork';
import { Upstream } from './upstream';

export function RepoForksPage(props: RepoPageProps) {
  return (
    <WorkspaceRepo {...props}>
      <ForkNetwork />
    </WorkspaceRepo>
  );
}
function ForkNetwork() {
  const { client, scope, repo } = useMemberRepo();
  const { switchWorkspace } = useWorkspace();
  const forks = useQuery(forkOptions(client, scope));
  const [show, set] = useState(false);
  const allowed = repo.visibility === 'public' || repo.allowPrivateFork;
  return (
    <>
      {repo.forkParentRepositoryId && <Upstream parentId={repo.forkParentRepositoryId} />}
      <article className="repo-card space-y-3">
        <div className="repo-bar justify-between">
          <h2>下游派生 · {forks.data?.length ?? '—'}</h2>
          {allowed && <Button onClick={() => set(true)}>创建派生</Button>}
        </div>
        {!allowed && (
          <p className="repo-sub">
            私有仓库尚未允许派生。请联系管理员在「仓库设置 → 基本资料」中开启。
          </p>
        )}
        {!forks.data ? (
          <Pending error={forks.error} />
        ) : forks.data.length ? (
          forks.data.map((r: GitRepository) => (
            <Link
              className="repo-row repo-bar hover:bg-[var(--sm-bg-hover)]"
              key={r.id}
              to={`/repos/${r.id}`}
              onClick={() => {
                if (r.workspaceId !== scope.workspaceId) switchWorkspace(r.workspaceId);
              }}
            >
              <strong>{r.name}</strong>
              {r.visibility === 'private' ? '私有' : '公开'}
              <span className="sm-mono">{r.defaultBranch}</span>
              <span className="repo-sub ml-auto">{relative(r.updatedAt)}更新</span>
            </Link>
          ))
        ) : (
          <p className="repo-sub">暂无派生仓库</p>
        )}
      </article>
      {show && <CreateFork close={() => set(false)} />}
    </>
  );
}
