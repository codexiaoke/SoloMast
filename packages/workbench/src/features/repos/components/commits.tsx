import type { GitCommit } from '@solomast/api-client';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { SearchIcon } from '../../../shared/components/icons/glyphs';
import { Badge } from '../../../shared/components/ui/badge';
import { Button } from '../../../shared/components/ui/button';
import { target } from '../navigation';
import { CherryPick } from './cherry-pick';
import { CommitBody } from './commit-summary';
import { Copy, Pending } from './common';
import { Comparison, ComparisonForm } from './comparison';
import { Diff } from './diff';
import { RefPicker } from './ref-picker';
import { useRepo } from './repository';

function History({
  showCompare,
  onToggleCompare,
}: {
  showCompare: boolean;
  onToggleCompare: () => void;
}) {
  const { scope, reader, search, refName, readRef } = useRepo();
  const navigate = useNavigate();
  const filter = { ref: readRef, path: search.path, author: search.author, limit: 30 };
  const result = useInfiniteQuery({
    queryKey: [...reader.key, 'history', filter],
    meta: reader.meta,
    gcTime: scope.mode === 'public' ? 0 : undefined,
    initialPageParam: '',
    queryFn: ({ signal, pageParam }) =>
      reader.history({ ...filter, cursor: pageParam || undefined }, signal),
    getNextPageParam: (page) => page.nextCursor || undefined,
  });
  const days = new Map<string, GitCommit[]>();
  for (const c of result.data?.pages.flatMap((p) => p.items) ?? []) {
    const day = new Date(c.committer.when).toLocaleDateString('zh-CN');
    const group = days.get(day) ?? [];
    group.push(c);
    days.set(day, group);
  }
  const hasFilters = Boolean(search.path || search.author);

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <form
          noValidate
          key={JSON.stringify(filter)}
          className="flex flex-wrap items-center gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            const fields = new FormData(e.currentTarget);
            void navigate(
              target(scope, 'commits', {
                ref: refName,
                path: String(fields.get('path') || '') || undefined,
                author: String(fields.get('author') || '').trim() || undefined,
              }),
            );
          }}
        >
          <RefPicker tab="commits" />
          <div className="repo-search-shell w-44 sm:w-52">
            <SearchIcon size={12.5} className="shrink-0 text-[var(--sm-text-muted)]" />
            <input
              name="path"
              className="sm-mono"
              placeholder="路径筛选…"
              aria-label="按路径筛选"
              defaultValue={search.path}
            />
          </div>
          <div className="repo-search-shell w-36 sm:w-44">
            <input
              name="author"
              placeholder="作者或邮箱…"
              aria-label="按作者筛选"
              defaultValue={search.author}
            />
          </div>
          <Button type="submit" size="sm" variant="secondary">
            筛选
          </Button>
          {hasFilters && (
            <Link className="repo-link text-[12px]" {...target(scope, 'commits', { ref: refName })}>
              重置
            </Link>
          )}
        </form>
        <Button
          size="sm"
          variant={showCompare ? 'secondary' : 'ghost'}
          aria-pressed={showCompare}
          onClick={onToggleCompare}
        >
          {showCompare ? '收起对比' : '对比版本'}
        </Button>
      </div>

      {result.isPending || result.error ? (
        <Pending error={result.error} />
      ) : days.size === 0 ? (
        <p className="repo-card text-center text-[var(--sm-text-muted)]">暂无匹配的提交</p>
      ) : null}

      {[...days].map(([day, items]) => (
        <section className="repo-list" key={day}>
          <h2 className="bg-[var(--sm-bg-well)] px-4 py-2 text-[12px] font-semibold text-[var(--sm-text-muted)]">
            {day}
          </h2>
          {items.map((c) => (
            <article
              className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5 transition-colors hover:bg-[var(--sm-bg-hover)]/60"
              key={c.oid}
            >
              <div className="min-w-44 flex-1">
                <Link
                  className="inline-flex min-h-[26px] max-w-full items-center text-[13.5px] font-medium text-[var(--sm-text)] hover:text-[var(--sm-tint-indigo-fg)] hover:underline"
                  {...target(scope, 'commits', { ...search, commit: c.oid })}
                >
                  <span className="truncate">{c.subject}</span>
                </Link>
                <CommitBody commit={c} />
                <p className="repo-sub flex flex-wrap items-center gap-1.5 text-[12px]">
                  <span>{c.author.name}</span>
                  <span>·</span>
                  <span className="sm-mono">
                    {new Date(c.committer.when).toLocaleTimeString('zh-CN')}
                  </span>
                  {c.parents.length > 1 && <Badge tone="accent">合并</Badge>}
                </p>
              </div>
              <span className="repo-sha-group shrink-0">
                <Link
                  className="sm-mono"
                  title={c.oid}
                  {...target(scope, 'commits', { ...search, commit: c.oid })}
                >
                  {c.oid.slice(0, 8)}
                </Link>
                <Copy text={c.oid} label="复制完整 SHA" iconOnly />
              </span>
            </article>
          ))}
        </section>
      ))}

      {result.hasNextPage && (
        <Button
          size="sm"
          disabled={result.isFetching}
          variant="secondary"
          onClick={() => void result.fetchNextPage()}
        >
          加载更多
        </Button>
      )}
    </>
  );
}

function Revision({ oid }: { oid: string }) {
  const { scope, reader, writable, refName } = useRepo();
  const result = useQuery(reader.commit(oid));
  if (!result.data) return <Pending error={result.error} />;
  const c = result.data.commit;
  return (
    <>
      <article className="repo-card space-y-2.5">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <h1 className="text-[17px] font-semibold leading-snug">{c.subject}</h1>
          <span className="repo-sha-group shrink-0">
            <Link className="sm-mono" {...target(scope, 'code', { ref: c.oid })} title={c.oid}>
              {c.oid.slice(0, 10)}
            </Link>
            <Copy text={c.oid} label="复制提交 SHA" iconOnly />
          </span>
        </div>
        <CommitBody commit={c} />
        <div className="repo-sub flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px]">
          <span>
            作者 · {c.author.name} {scope.mode === 'workspace' && c.author.email} ·{' '}
            {new Date(c.author.when).toLocaleString('zh-CN')}
          </span>
          {c.parents.length > 0 && (
            <span className="inline-flex items-center gap-1.5">
              父提交
              {c.parents.map((parent) => (
                <Link
                  key={parent}
                  className="repo-link sm-mono text-[12px]"
                  {...target(scope, 'commits', { commit: parent, ref: refName })}
                >
                  {parent.slice(0, 8)}
                </Link>
              ))}
            </span>
          )}
        </div>
        <div className="repo-bar border-t border-[var(--sm-hairline)] pt-2">
          <Link className="repo-link text-[12.5px]" {...target(scope, 'code', { ref: c.oid })}>
            浏览此版本文件 →
          </Link>
          {scope.mode === 'workspace' && writable && (
            <span className="ml-auto">
              <CherryPick key={c.oid} scope={scope} commit={c} />
            </span>
          )}
        </div>
      </article>
      <Diff data={result.data} oid={c.oid} />
    </>
  );
}

export function Commits() {
  const { scope, search, refName } = useRepo();
  const [compareOpen, setCompareOpen] = useState(Boolean(search.compare));
  const showCompare = Boolean(search.compare) || compareOpen;
  return (
    <>
      {(search.compare || search.commit) && (
        <Link
          className="repo-link text-[12.5px]"
          {...target(scope, 'commits', { ref: refName, author: search.author, path: search.path })}
        >
          ← 返回提交历史
        </Link>
      )}
      {search.commit ? (
        <Revision oid={search.commit} />
      ) : (
        <>
          {showCompare && (
            <div className="repo-card py-2.5">
              <ComparisonForm key={search.compare ?? refName} />
            </div>
          )}
          {search.compare ? (
            <Comparison value={search.compare} />
          ) : (
            <History
              showCompare={showCompare}
              onToggleCompare={() => setCompareOpen((prev) => !prev)}
            />
          )}
        </>
      )}
    </>
  );
}
