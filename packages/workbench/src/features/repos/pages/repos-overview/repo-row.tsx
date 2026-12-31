import { type GitRepository, restoreGitRepository } from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useApiClient } from '../../../../core/api-context';
import { BranchIcon } from '../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { gitReader, workspaceScope } from '../../api/reader';
import { mirrorOptions, statsOptions } from '../../api/workspace';
import { ClonePopover, FirstPush, GuestLink } from '../../components/clone';
import { bytes, errorText, isEmpty, Pending, relative } from '../../components/common';
import { StarAction, TopicPills } from '../../components/inspector-insights';

export function RepoRow({ repo, all }: { repo: GitRepository; all: GitRepository[] }) {
  const client = useApiClient();
  const cache = useQueryClient();
  const showToast = useToastStore((s) => s.show);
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
    onSuccess: () => {
      showToast(`已恢复仓库 ${repo.name}`);
      void cache.invalidateQueries({ queryKey: [repo.workspaceId, 'repos', 'list'] });
    },
  });
  const commit = latest.data?.items[0];

  return (
    <article className="px-4 py-3 transition-colors hover:bg-[var(--sm-bg-hover)]/60">
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <BranchIcon size={14} className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
            <h2 className="text-[14.5px] font-semibold leading-6 text-[var(--sm-text)]">
              {repo.deletedAt ? (
                repo.name
              ) : (
                <Link
                  to={`/repos/${repo.id}`}
                  className="inline-flex min-h-[28px] items-center hover:text-[var(--sm-tint-indigo-fg)] hover:underline"
                >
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
          </div>

          {repo.description && (
            <p className="truncate text-[12.5px] text-[var(--sm-text-muted)]">{repo.description}</p>
          )}
          <TopicPills topics={repo.topics} max={4} />

          {repo.deletedAt ? (
            <div className="repo-bar pt-1">
              <Button
                variant="secondary"
                size="sm"
                disabled={restore.isPending}
                onClick={() => restore.mutate()}
              >
                恢复仓库
              </Button>
              {restore.error && <span className="repo-error">{errorText(restore.error)}</span>}
            </div>
          ) : !enabled ? (
            <p className="repo-sub">仓库尚未就绪</p>
          ) : commit ? (
            <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-[12px]">
              <Link
                to={`/repos/${repo.id}/commits`}
                search={{ commit: commit.oid }}
                className="sm-mono inline-flex min-h-[24px] shrink-0 items-center rounded bg-[var(--sm-bg-well)] px-1.5 text-[11.5px] text-[var(--sm-tint-indigo-fg)] hover:underline"
              >
                {commit.oid.slice(0, 7)}
              </Link>
              <Link
                to={`/repos/${repo.id}/commits`}
                search={{ commit: commit.oid }}
                className="min-w-0 truncate text-[var(--sm-text)] hover:underline"
                title={commit.subject}
              >
                {commit.subject}
              </Link>
              <span className="repo-sub shrink-0">
                · {commit.author.name} · {relative(commit.committer.when)}
              </span>
            </div>
          ) : isEmpty(latest.error) || latest.data ? (
            <details className="pt-0.5">
              <summary className="repo-link text-[12px]">空仓库 · 待首次推送 · 查看指引</summary>
              <div className="mt-2">
                <FirstPush repo={repo} />
              </div>
            </details>
          ) : (
            <Pending error={latest.error} />
          )}
        </div>

        {!repo.deletedAt && (
          <div className="flex shrink-0 flex-col items-end justify-between gap-2 text-[12px]">
            <div className="flex items-center gap-2">
              <GuestLink repo={repo} />
              {enabled && (
                <StarAction scope={scope} starred={repo.starred} count={repo.starCount} compact />
              )}
              <ClonePopover repo={repo} />
            </div>
            <div className="repo-sub flex flex-wrap items-center justify-end gap-x-2.5 gap-y-0.5">
              <span className="sm-mono">{repo.defaultBranch}</span>
              {repo.forkCount > 0 && (
                <Link className="hover:underline" to={`/repos/${repo.id}/forks`}>
                  {repo.forkCount} 派生
                </Link>
              )}
              {stats && (
                <span>
                  {stats.branchCount} 分支 · {stats.tagCount} 标签 ·{' '}
                  <span className="sm-mono">{bytes(stats.storageBytes)}</span>
                </span>
              )}
              {pulls.data && pulls.data.length > 0 && (
                <Link
                  className="font-medium text-[var(--sm-tint-emerald-fg)] hover:underline"
                  to={`/repos/${repo.id}/pulls`}
                >
                  {pulls.data.length} PR
                </Link>
              )}
              {newest && (
                <Link className="sm-mono hover:underline" to={`/repos/${repo.id}/releases`}>
                  {newest.draft ? '草稿 ' : ''}
                  {newest.tagName}
                </Link>
              )}
            </div>
          </div>
        )}
      </div>
    </article>
  );
}
