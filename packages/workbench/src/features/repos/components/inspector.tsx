import { getGitLfsStatus } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useApiClient } from '../../../core/api-context';
import { buildRepoModulePath, gitHostLabel } from '../../../core/repo-space-types';
import { Badge } from '../../../shared/components/ui/badge';
import { repoKey, type WorkspaceScope } from '../api/reader';
import { statsOptions, useHost } from '../api/workspace';
import { target } from '../navigation';
import { Archives, CloneAddress, GuestLink } from './clone';
import { CommitLink } from './commit-summary';
import { bytes, Pending, relative } from './common';
import { useRefs } from './ref-picker';
import { useRepo } from './repository';

function Storage({ scope }: { scope: WorkspaceScope }) {
  const client = useApiClient();
  const { service } = useHost(scope.workspaceId);
  const stats = useQuery(statsOptions(client, scope)).data;
  const lfs = useQuery({
    queryKey: [...repoKey(scope), 'lfs'],
    retry: false,
    queryFn: ({ signal }) => getGitLfsStatus({ client, signal, path: scope }),
  }).data;
  return (
    <>
      <p className="repo-sub">托管引擎 · {gitHostLabel(service.data?.state)}</p>
      {stats && (
        <p className="repo-sub">
          存储 <span className="sm-mono">{bytes(stats.storageBytes)}</span> · {stats.objectCount}{' '}
          个对象
        </p>
      )}
      {lfs && (
        <p className="repo-sub">
          LFS {lfs.objectCount} 个对象 · <span className="sm-mono">{bytes(lfs.totalBytes)}</span>
        </p>
      )}
    </>
  );
}
export function Inspector() {
  const { scope, repo, reader, readRef, mirror } = useRepo();
  const { branches, tags } = useRefs();
  const latest = useQuery(reader.commits({ ref: readRef, limit: 5 }));
  const releases = useQuery(reader.releases());
  const release = releases.data?.items.find((r) => !r.draft);
  const archived = 'archived' in repo ? repo.archived : !!repo.archivedAt;
  return (
    <aside className="repo-stack">
      <section className="repo-card space-y-3">
        <h2>克隆与下载</h2>
        <CloneAddress repo={repo} command onlyHttps={scope.mode === 'public'} />
        <Archives />
        {scope.mode === 'workspace' && (
          <Link className="repo-link" to={buildRepoModulePath(scope.repositoryId, 'settings')}>
            管理令牌与 SSH 密钥 →
          </Link>
        )}
      </section>
      <section className="repo-card space-y-2">
        <h2>关于仓库</h2>
        <p>{repo.description || '暂无描述'}</p>
        <p className="repo-sub">
          默认分支 · <span className="sm-mono">{repo.defaultBranch}</span>
        </p>
        <Link className="repo-link" {...target(scope, 'branches')}>
          {branches.data?.items.length ?? '—'} 分支 · {tags.data?.items.length ?? '—'} 标签
        </Link>
        {scope.mode === 'workspace' && <Storage scope={scope} />}
        {'visibility' in repo && (
          <>
            {repo.forkParentRepositoryId && (
              <p>
                派生自{' '}
                {repo.forkParentWorkspaceId === repo.workspaceId ? (
                  <Link
                    className="repo-link sm-mono"
                    to={buildRepoModulePath(repo.forkParentRepositoryId)}
                  >
                    {repo.forkParentRepositoryId}
                  </Link>
                ) : (
                  '其他工作区'
                )}
              </p>
            )}
            <GuestLink repo={repo} />
          </>
        )}
      </section>
      <section className="repo-card space-y-3">
        <h2>最近提交</h2>
        {latest.data ? (
          latest.data.items.map((commit) => (
            <CommitLink key={commit.oid} scope={scope} commit={commit} />
          ))
        ) : (
          <Pending error={latest.error} />
        )}
      </section>
      <section className="repo-card space-y-2">
        <h2>仓库状态</h2>
        <div className="repo-bar">
          <Badge tone={archived ? 'warn' : 'neutral'}>{archived ? '已归档' : '未归档'}</Badge>
          {mirror && <Badge tone="warn">镜像只读</Badge>}
        </div>
        {release ? (
          <Link className="repo-link" {...target(scope, 'releases')}>
            {release.tagName} · {release.title} ·{' '}
            {relative(release.publishedAt ?? release.createdAt)}
          </Link>
        ) : (
          <p className="repo-sub">{releases.error ? '版本暂不可用' : '暂无已发布版本'}</p>
        )}
      </section>
    </aside>
  );
}
