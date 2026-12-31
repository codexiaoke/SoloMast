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
  return (
    <aside className="repo-stack">
      <section className="repo-card space-y-3">
        <h2 className="repo-bar">
          <StatusDot tone="ok" pulse />
          最近提交动态
        </h2>
        {commits.slice(0, 5).map(({ repo, commit }) => (
          <div className="border-l-2 border-[var(--sm-tint-indigo-border)] pl-3" key={repo.id}>
            <CommitLink repoName={repo.name} scope={workspaceScope(repo)} commit={commit} />
          </div>
        ))}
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
      <section className="repo-card space-y-3">
        <h2>待处理合并请求</h2>
        {pulls.rows.slice(0, 5).map(({ repo, pull }) => (
          <Link
            className="block truncate hover:underline"
            key={`${repo.id}:${pull.number}`}
            to={`/repos/${repo.id}/pulls`}
            search={{ pr: pull.number }}
          >
            {pull.title}
            <span className="repo-sub block">
              {repo.name} · #{pull.number}
            </span>
          </Link>
        ))}
        {!pulls.rows.length && (
          <p className="repo-sub">
            {pulls.loading
              ? '正在汇总…'
              : pulls.failed
                ? '部分仓库暂不可用'
                : '活跃仓库暂无开放请求'}
          </p>
        )}
        <Link to="/repos/pulls" className="repo-link">
          查看全部合并请求 →
        </Link>
      </section>
      <section className="repo-card space-y-2">
        <h2>托管引擎</h2>
        <div className="repo-bar">
          <StatusDot tone={service.data?.state === 'running' ? 'ok' : 'neutral'} />
          {gitHostLabel(service.data?.state ?? host?.state)}
          <span className="sm-mono repo-sub">{host?.gitVersion}</span>
        </div>
        {host ? (
          <>
            <div>钩子检查 · {host.hooksHealthy ? '正常' : '异常'}</div>
            <div>
              可用空间{' '}
              <span className="sm-mono">
                {bytes(host.storageAvailableBytes)} / {bytes(host.storageTotalBytes)}
              </span>
            </div>
            <div className="h-1 overflow-hidden rounded-full bg-[var(--sm-bg-pill)]">
              <div
                className="h-full bg-[var(--sm-tint-cyan-fg)]"
                style={{
                  width: `${(100 * host.storageAvailableBytes) / Math.max(1, host.storageTotalBytes)}%`,
                }}
              />
            </div>
          </>
        ) : (
          <p className="repo-sub">{diagnostics.isLoading ? '正在诊断…' : '暂无可见诊断数据'}</p>
        )}
        <Link className="repo-link" to="/infrastructure" search={{ tab: 'apps' }}>
          诊断详情 →
        </Link>
      </section>
    </aside>
  );
}
