import { getGitLfsStatus } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useApiClient } from '../../../core/api-context';
import { buildRepoModulePath, gitHostLabel } from '../../../core/repo-space-types';
import { GlobeIcon, SlidersIcon } from '../../../shared/components/icons/glyphs';
import { Badge, StatusDot } from '../../../shared/components/ui/badge';
import { repoKey, type WorkspaceScope } from '../api/reader';
import { statsOptions, useHost } from '../api/workspace';
import { target } from '../navigation';
import { GuestLink } from './clone';
import { bytes, relative } from './common';
import {
  AboutMetaRows,
  ContributorsSection,
  LanguagesSection,
  TopicPills,
} from './inspector-insights';
import { useRepo } from './repository';

function formatHomepage(raw: string) {
  return raw.replace(/^https?:\/\//i, '').replace(/\/$/, '');
}

function StorageRows({ scope }: { scope: WorkspaceScope }) {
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
      <div className="flex items-center justify-between gap-2">
        <dt className="repo-sub">托管引擎</dt>
        <dd className="flex items-center gap-1.5 font-medium text-[var(--sm-text)]">
          <StatusDot tone={service.data?.state === 'running' ? 'ok' : 'neutral'} />
          {gitHostLabel(service.data?.state)}
        </dd>
      </div>
      {stats && (
        <div className="flex items-center justify-between gap-2">
          <dt className="repo-sub">仓库体积</dt>
          <dd className="sm-mono text-[var(--sm-text)]">
            {bytes(stats.storageBytes)} · {stats.objectCount} 对象
          </dd>
        </div>
      )}
      {lfs && (
        <div className="flex items-center justify-between gap-2">
          <dt className="repo-sub">LFS 存储</dt>
          <dd className="sm-mono text-[var(--sm-text)]">
            {lfs.objectCount} 对象 · {bytes(lfs.totalBytes)}
          </dd>
        </div>
      )}
    </>
  );
}

export function Inspector() {
  const { scope, repo, reader, refName, readRef, mirror } = useRepo();
  const insights = useQuery(reader.insights(readRef));
  const releases = useQuery(reader.releases());
  const published = releases.data?.items.filter((r) => !r.draft) ?? [];
  const latestRelease = published[0];
  const archived = 'archived' in repo ? repo.archived : !!repo.archivedAt;

  return (
    <aside className="repo-aside-panel">
      <section className="repo-aside-section space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <h2 className="repo-heading">关于仓库</h2>
          <div className="flex items-center gap-1.5">
            {archived && <Badge tone="warn">已归档</Badge>}
            {mirror && <Badge tone="warn">镜像只读</Badge>}
            {scope.mode === 'workspace' && (
              <Link
                aria-label="仓库设置"
                to={buildRepoModulePath(scope.repositoryId, 'settings')}
                className="inline-flex min-h-[28px] min-w-[28px] items-center justify-center rounded-[var(--sm-radius-md)] text-[var(--sm-text-muted)] transition-colors hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
              >
                <SlidersIcon size={13.5} />
              </Link>
            )}
          </div>
        </div>

        <p className="text-[12.5px] leading-[1.6] text-[var(--sm-text-muted)]">
          {repo.description || '暂无描述'}
        </p>

        {repo.homepage && (
          <a
            href={repo.homepage}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex max-w-full items-center gap-1.5 text-[12.5px] font-medium text-[var(--sm-tint-indigo-fg)] hover:underline"
          >
            <GlobeIcon size={13.5} className="shrink-0 text-[var(--sm-text-muted)]" />
            <span className="truncate">{formatHomepage(repo.homepage)}</span>
          </a>
        )}

        <TopicPills topics={repo.topics} />

        <AboutMetaRows
          scope={scope}
          repo={repo}
          refName={refName}
          community={insights.data?.community}
        />

        {(scope.mode === 'workspace' ||
          ('visibility' in repo && repo.visibility === 'public' && !repo.deletedAt)) && (
          <dl className="space-y-1.5 border-t border-[var(--sm-hairline)] pt-2.5 text-[12px]">
            <div className="flex items-center justify-between gap-2">
              <dt className="repo-sub">默认分支</dt>
              <dd className="sm-mono font-medium text-[var(--sm-text)]">{repo.defaultBranch}</dd>
            </div>
            {scope.mode === 'workspace' && <StorageRows scope={scope} />}
            {'visibility' in repo && repo.forkParentRepositoryId && (
              <div className="flex items-center justify-between gap-2">
                <dt className="repo-sub">派生来源</dt>
                <dd className="min-w-0 truncate">
                  {repo.forkParentWorkspaceId === repo.workspaceId ? (
                    <Link
                      className="repo-link sm-mono min-h-[24px] text-[12px]"
                      to={buildRepoModulePath(repo.forkParentRepositoryId)}
                    >
                      {repo.forkParentRepositoryId}
                    </Link>
                  ) : (
                    <span className="repo-sub">其他工作区</span>
                  )}
                </dd>
              </div>
            )}
            {'visibility' in repo && repo.visibility === 'public' && !repo.deletedAt && (
              <div className="flex items-center justify-between gap-2">
                <dt className="repo-sub">公开门户</dt>
                <dd>
                  <GuestLink repo={repo} />
                </dd>
              </div>
            )}
          </dl>
        )}
      </section>

      <section className="repo-aside-section space-y-2">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <h2 className="repo-heading">版本发布</h2>
            {published.length > 0 && <span className="repo-count-pill">{published.length}</span>}
          </div>
          <Link className="repo-link min-h-[24px] text-[12px]" {...target(scope, 'releases')}>
            全部 →
          </Link>
        </div>
        {latestRelease ? (
          <div className="space-y-1.5">
            <Link
              className="-mx-2 block rounded-[var(--sm-radius-md)] px-2 py-1.5 transition-colors hover:bg-[var(--sm-bg-hover)]"
              {...target(scope, 'releases')}
            >
              <span className="flex flex-wrap items-center gap-1.5 text-[12.5px] font-medium text-[var(--sm-text)]">
                <span className="truncate">{latestRelease.title || latestRelease.tagName}</span>
                <Badge tone="ok">Latest</Badge>
              </span>
              <span className="repo-sub mt-0.5 block text-[11.5px]">
                <span className="sm-mono">{latestRelease.tagName}</span> ·{' '}
                {relative(latestRelease.publishedAt ?? latestRelease.createdAt)}
              </span>
            </Link>
            {published.length > 1 && (
              <Link className="repo-link min-h-[24px] text-[12px]" {...target(scope, 'releases')}>
                + {published.length - 1} 个历史版本
              </Link>
            )}
          </div>
        ) : (
          <p className="repo-sub">{releases.error ? '版本暂不可用' : '暂无已发布版本'}</p>
        )}
      </section>

      {insights.data && (
        <>
          <ContributorsSection insights={insights.data} scope={scope} refName={refName} />
          <LanguagesSection languages={insights.data.languages} />
        </>
      )}
    </aside>
  );
}
