import type { GitBranch, GitTag } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { Badge } from '../../../shared/components/ui/badge';
import { target } from '../navigation';
import { Pending, relative } from './common';
import { useRefs } from './ref-picker';
import { useRepo } from './repository';

export function Branches({
  create,
  branchActions,
  tagActions,
}: {
  create?: (kind: '分支' | '标签') => ReactNode;
  branchActions?: (branch: GitBranch) => ReactNode;
  tagActions?: (tag: GitTag) => ReactNode;
} = {}) {
  const { scope, repo } = useRepo();
  const { branches, tags } = useRefs();

  return (
    <div className="repo-stack">
      <section className="repo-list">
        <div className="flex items-center justify-between gap-2 bg-[var(--sm-bg-well)] px-4 py-2.5">
          <h2 className="repo-heading">分支 · {branches.data?.items.length ?? '—'}</h2>
          {create?.('分支')}
        </div>
        {!branches.data ? (
          <div className="p-3">
            <Pending error={branches.error} />
          </div>
        ) : branches.data.items.length ? (
          branches.data.items.map((b) => (
            <div
              key={b.name + b.oid}
              className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1.5 px-4 py-3 transition-colors hover:bg-[var(--sm-bg-hover)]/60"
            >
              <div className="min-w-0 flex-1 space-y-0.5">
                <div className="flex flex-wrap items-center gap-2">
                  <Link
                    className="repo-link sm-mono font-medium"
                    {...target(scope, 'code', { ref: b.name })}
                  >
                    {b.name}
                  </Link>
                  {b.isDefault ? (
                    <Badge tone="accent">默认</Badge>
                  ) : (
                    <span className="repo-sub sm-mono text-[11.5px]">
                      +{b.ahead} / −{b.behind}
                    </span>
                  )}
                </div>
                <Link
                  className="repo-sub block truncate text-[12px] hover:underline"
                  {...target(scope, 'commits', { commit: b.oid, ref: b.name })}
                >
                  <span className="sm-mono">{b.oid.slice(0, 7)}</span> · {b.subject} ·{' '}
                  {relative(b.committedAt)}
                </Link>
              </div>
              <div className="flex shrink-0 flex-wrap items-center gap-2">
                {!b.isDefault && (
                  <Link
                    className="repo-link text-[12px]"
                    {...target(scope, 'commits', {
                      compare: `${repo.defaultBranch}...${b.name}`,
                    })}
                  >
                    对比默认
                  </Link>
                )}
                {branchActions?.(b)}
              </div>
            </div>
          ))
        ) : (
          <p className="repo-sub px-4 py-6 text-center">暂无分支</p>
        )}
      </section>

      <section className="repo-list">
        <div className="flex items-center justify-between gap-2 bg-[var(--sm-bg-well)] px-4 py-2.5">
          <h2 className="repo-heading">标签 · {tags.data?.items.length ?? '—'}</h2>
          {create?.('标签')}
        </div>
        {!tags.data ? (
          <div className="p-3">
            <Pending error={tags.error} />
          </div>
        ) : tags.data.items.length ? (
          tags.data.items.map((t) => (
            <div
              key={t.name + t.oid}
              className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1.5 px-4 py-3 transition-colors hover:bg-[var(--sm-bg-hover)]/60"
            >
              <div className="min-w-0 flex-1 space-y-0.5">
                <div className="flex flex-wrap items-center gap-2">
                  <Link
                    className="repo-link sm-mono font-medium"
                    {...target(scope, 'code', { ref: `refs/tags/${t.name}` })}
                  >
                    {t.name}
                  </Link>
                  <Badge>{t.annotated ? '附注标签' : '轻量标签'}</Badge>
                </div>
                <p className="repo-sub text-[12px]">
                  <span className="sm-mono">{t.targetOid.slice(0, 7)}</span>
                  {scope.mode === 'workspace' && t.tagger ? ` · ${t.tagger}` : ''}
                  {t.annotated && t.taggedAt ? ` · ${relative(t.taggedAt)}` : ''}
                  {t.message ? ` · ${t.message}` : ''}
                </p>
              </div>
              {tagActions && (
                <div className="flex shrink-0 flex-wrap items-center gap-2">{tagActions(t)}</div>
              )}
            </div>
          ))
        ) : (
          <p className="repo-sub px-4 py-6 text-center">暂无标签</p>
        )}
      </section>
    </div>
  );
}
