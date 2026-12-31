import { type GitRepository, restoreGitRepository } from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useApiClient } from '../../../../core/api-context';
import { BranchIcon } from '../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { gitReader, workspaceScope } from '../../api/reader';
import { mirrorOptions, statsOptions } from '../../api/workspace';
import { ClonePopover, FirstPush, GuestLink } from '../../components/clone';
import { CommitLink } from '../../components/commit-summary';
import { bytes, errorText, isEmpty, Pending, relative } from '../../components/common';

export function RepoRow({ repo, all }: { repo: GitRepository; all: GitRepository[] }) {
  const client = useApiClient();
  const cache = useQueryClient();
  const scope = workspaceScope(repo);
  const reader = gitReader(client, scope);
  const enabled = !repo.deletedAt && repo.state === 'ready';
  const stats = useQuery({ ...statsOptions(client, scope), enabled }).data;
  const latest = useQuery({ ...reader.commits({ ref: 'HEAD', limit: 1 }), enabled });
  const mirror = useQuery({ ...mirrorOptions(client, scope), enabled });
  const pulls = useQuery({ ...reader.pulls('open'), enabled });
  const releases = useQuery({ ...reader.releases(1), enabled });
  const newest = releases.data?.items[0];
  const parent = all.find((r) => r.id === repo.forkParentRepositoryId);
  const restore = useMutation({
    mutationKey: [...reader.key, 'restore'],
    mutationFn: () => restoreGitRepository({ client, path: scope }),
    onSuccess: () => cache.invalidateQueries({ queryKey: [repo.workspaceId, 'repos', 'list'] }),
  });
  const commit = latest.data?.items[0];
  return (
    <article className="repo-card space-y-2.5">
      <div className="repo-bar">
        <BranchIcon size={16} className="text-[var(--sm-tint-indigo-fg)]" />
        <h2 className="text-[16px]">
          {repo.deletedAt ? (
            repo.name
          ) : (
            <Link to={`/repos/${repo.id}`} className="hover:underline">
              {repo.name}
            </Link>
          )}
        </h2>
        <Badge tone={repo.visibility === 'public' ? 'ok' : 'neutral'}>
          {repo.visibility === 'public' ? '公开' : '私有'}
        </Badge>
        {repo.archivedAt && <Badge tone="warn">已归档</Badge>}
        {repo.deletedAt && <Badge tone="error">已软删</Badge>}
        {mirror.data && <Badge tone="warn">镜像只读</Badge>}
        {repo.forkParentRepositoryId && (
          <Badge>派生自 {parent?.name ?? repo.forkParentRepositoryId}</Badge>
        )}
        <span className="repo-sub ml-auto">{relative(repo.updatedAt)}更新</span>
      </div>
      <p className="repo-sub">{repo.description || '暂无描述'}</p>
      {repo.deletedAt ? (
        <div className="repo-bar">
          <Button variant="secondary" disabled={restore.isPending} onClick={() => restore.mutate()}>
            恢复仓库
          </Button>
          {restore.error && <span className="repo-error">{errorText(restore.error)}</span>}
        </div>
      ) : (
        <>
          {!enabled ? (
            <p className="repo-sub">仓库尚未就绪</p>
          ) : commit ? (
            <div className="repo-well">
              <CommitLink scope={scope} commit={commit} />
            </div>
          ) : isEmpty(latest.error) || latest.data ? (
            <details>
              <summary className="repo-link">空仓库 · 待首次推送 · 查看指引</summary>
              <FirstPush repo={repo} />
            </details>
          ) : (
            <Pending error={latest.error} />
          )}
          <div className="repo-bar repo-sub">
            <span className="sm-mono">{repo.defaultBranch}</span>
            {stats && (
              <span>
                {stats.branchCount} 分支 · {stats.tagCount} 标签 ·{' '}
                <span className="sm-mono">{bytes(stats.storageBytes)}</span>
              </span>
            )}
            {pulls.data && (
              <Link className="hover:underline" to={`/repos/${repo.id}/pulls`}>
                {pulls.data.length} 个开放请求
              </Link>
            )}
            {newest && (
              <Link className="sm-mono hover:underline" to={`/repos/${repo.id}/releases`}>
                {newest.draft ? '草稿 · ' : ''}
                {newest.tagName}
              </Link>
            )}
            <span className="ml-auto" />
            <GuestLink repo={repo} />
            <ClonePopover repo={repo} />
          </div>
        </>
      )}
    </article>
  );
}
