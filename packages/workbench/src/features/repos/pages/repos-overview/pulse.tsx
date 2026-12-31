import type { GitRepository } from '@solomast/api-client';
import { useQueries } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useApiClient } from '../../../../core/api-context';
import { gitHostLabel } from '../../../../core/repo-space-types';
import { StatusDot } from '../../../../shared/components/ui/badge';
import { gitReader, workspaceScope } from '../../api/reader';
import { useHost, useRepoInterval, useRepoPulls } from '../../api/workspace';
import { CommitLink } from '../../components/commit-summary';
import { bytes, isEmpty } from '../../components/common';

export function Pulse({ workspaceId, repos }: { workspaceId: string; repos: GitRepository[] }) {
  const client = useApiClient();
  const refetchInterval = useRepoInterval();
  const recent = repos.filter((r) => !r.deletedAt && r.state === 'ready').slice(0, 8);
  const { service, diagnostics } = useHost(workspaceId, true);
  const host = diagnostics.data;
  const pulls = useRepoPulls(recent, 'open');
  const queries = useQueries({
    queries: recent.map((r) => ({
      ...gitReader(client, workspaceScope(r)).commits({ ref: 'HEAD', limit: 1 }),
      refetchInterval,
    })),
  });
  const commits = queries
    .flatMap((q, i) => {
      const commit = q.data?.items[0],
        repo = recent[i];
      return commit && repo ? [{ repo, commit }] : [];
    })
    .sort((a, b) => Date.parse(b.commit.committer.when) - Date.parse(a.commit.committer.when));
  const usedRatio = host
    ? Math.min(
        100,
        Math.max(
          2,
          (100 * (host.storageTotalBytes - host.storageAvailableBytes)) /
            Math.max(1, host.storageTotalBytes),
        ),
      )
    : 0;

  return (
    <aside className="repo-aside-panel">
      <section className="repo-aside-section space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <h2 className="repo-heading flex items-center gap-2">
            <StatusDot tone="ok" pulse />
            最近提交动态
          </h2>
          <span className="sm-mono repo-sub">{commits.length}</span>
        </div>
        <div className="space-y-2.5">
          {commits.slice(0, 5).map(({ repo, commit }) => (
            <div className="border-l-2 border-[var(--sm-tint-indigo-border)] pl-2.5" key={repo.id}>
              <CommitLink repoName={repo.name} scope={workspaceScope(repo)} commit={commit} />
            </div>
          ))}
        </div>
        {!commits.length && (
          <p className="repo-sub">
            {queries.some((q) => q.isPending)
              ? '正在汇总…'
              : queries.some((q) => q.error && !isEmpty(q.error))
                ? '部分仓库暂不可用'
                : '暂无提交'}
          </p>
        )}
      </section>

      <section className="repo-aside-section space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <h2 className="repo-heading">待处理合并请求</h2>
          <Link to="/repos/pulls" className="repo-link text-[12px]">
            全部 →
          </Link>
        </div>
        <div className="space-y-1.5">
          {pulls.rows.slice(0, 5).map(({ repo, pull }) => (
            <Link
              className="block rounded-[var(--sm-radius-md)] px-2 py-1.5 transition-colors hover:bg-[var(--sm-bg-hover)]"
              key={`${repo.id}:${pull.number}`}
              to={`/repos/${repo.id}/pulls`}
              search={{ pr: pull.number }}
            >
              <span className="block truncate text-[12.5px] font-medium text-[var(--sm-text)]">
                {pull.title}
              </span>
              <span className="repo-sub sm-mono block truncate text-[11.5px]">
                {repo.name} · #{pull.number}
              </span>
            </Link>
          ))}
        </div>
        {!pulls.rows.length && (
          <p className="repo-sub">
            {pulls.loading
              ? '正在汇总…'
              : pulls.failed
                ? '部分仓库暂不可用'
                : '活跃仓库暂无开放请求'}
          </p>
        )}
      </section>

      <section className="repo-aside-section space-y-2">
        <div className="flex items-center justify-between gap-2">
          <h2 className="repo-heading">托管引擎</h2>
          <Link className="repo-link text-[12px]" to="/infrastructure" search={{ tab: 'apps' }}>
            诊断 →
          </Link>
        </div>
        <div className="flex items-center justify-between gap-2 text-[12.5px]">
          <span className="flex items-center gap-1.5 font-medium">
            <StatusDot tone={service.data?.state === 'running' ? 'ok' : 'neutral'} />
            {gitHostLabel(service.data?.state ?? host?.state)}
          </span>
          {host?.gitVersion && <span className="sm-mono repo-sub">{host.gitVersion}</span>}
        </div>
        {host ? (
          <>
            <div className="repo-sub flex items-center justify-between text-[12px]">
              <span>钩子状态</span>
              <span
                className={
                  host.hooksHealthy
                    ? 'text-[var(--sm-tint-emerald-fg)]'
                    : 'text-[var(--sm-tint-coral-fg)]'
                }
              >
                {host.hooksHealthy ? '正常' : '异常'}
              </span>
            </div>
            <div className="repo-sub flex items-center justify-between text-[12px]">
              <span>可用空间</span>
              <span className="sm-mono">
                {bytes(host.storageAvailableBytes)} / {bytes(host.storageTotalBytes)}
              </span>
            </div>
            <div className="h-1.5 overflow-hidden rounded-full bg-[var(--sm-bg-pill)]">
              <div
                className="h-full rounded-full bg-[var(--sm-tint-cyan-fg)]"
                style={{ width: `${usedRatio}%` }}
              />
            </div>
          </>
        ) : (
          <p className="repo-sub">{diagnostics.isLoading ? '正在诊断…' : '暂无可见诊断数据'}</p>
        )}
      </section>
    </aside>
  );
}
