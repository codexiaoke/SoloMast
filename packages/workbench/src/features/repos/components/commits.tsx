import type { GitCommit } from '@solomast/api-client';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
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

function History() {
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
  return (
    <>
      <form
        noValidate
        key={JSON.stringify(filter)}
        className="repo-bar"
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
        <input
          name="path"
          className="repo-field sm-mono min-w-32 flex-1"
          placeholder="文件或目录路径"
          aria-label="按路径筛选"
          defaultValue={search.path}
        />
        <input
          name="author"
          className="repo-field min-w-32 flex-1"
          placeholder="作者或邮箱"
          aria-label="按作者筛选"
          defaultValue={search.author}
        />
        <Button type="submit" variant="secondary">
          筛选
        </Button>
        <Link className="repo-link" {...target(scope, 'commits', { ref: refName })}>
          重置
        </Link>
      </form>
      {result.isPending || result.error ? (
        <Pending error={result.error} />
      ) : days.size === 0 ? (
        <p className="repo-card">暂无匹配的提交</p>
      ) : null}
      {[...days].map(([day, items]) => (
        <section className="repo-card overflow-hidden p-0" key={day}>
          <h2 className="bg-[var(--sm-bg-well)] px-4 py-2">{day}</h2>
          {items.map((c) => (
            <article className="repo-row repo-bar" key={c.oid}>
              <div className="min-w-40 flex-1">
                <Link
                  className="font-semibold hover:underline"
                  {...target(scope, 'commits', { ...search, commit: c.oid })}
                >
                  {c.subject}
                </Link>
                <CommitBody commit={c} />
                <p className="repo-sub">
                  {c.author.name} · {new Date(c.committer.when).toLocaleTimeString('zh-CN')} ·{' '}
                  {c.parents.length} 个父提交{' '}
                  {c.parents.length > 1 && <Badge tone="accent">合并</Badge>}
                </p>
              </div>
              <Link
                className="repo-link sm-mono"
                title={c.oid}
                {...target(scope, 'commits', { ...search, commit: c.oid })}
              >
                {c.oid.slice(0, 8)}
              </Link>
              <Copy text={c.oid.slice(0, 8)} label="短 SHA" />
              <Copy text={c.oid} label="完整 SHA" />
            </article>
          ))}
        </section>
      ))}
      {result.hasNextPage && (
        <Button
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
      <article className="repo-card space-y-2">
        <h1 className="text-lg font-semibold">{c.subject}</h1>
        <CommitBody commit={c} />
        <div className="repo-bar">
          <span className="sm-mono">{c.oid}</span>
          <Copy text={c.oid} />
        </div>
        {(
          [
            ['作者', c.author],
            ['提交者', c.committer],
          ] as const
        ).map(([role, p]) => (
          <p key={role} className="repo-sub">
            {role} · {p.name} {scope.mode === 'workspace' && p.email} ·{' '}
            {new Date(p.when).toLocaleString('zh-CN')}
          </p>
        ))}
        <div className="repo-bar">
          父提交 {c.parents.length}
          {c.parents.map((parent) => (
            <Link
              key={parent}
              className="repo-link sm-mono"
              {...target(scope, 'commits', { commit: parent, ref: refName })}
            >
              {parent.slice(0, 8)}
            </Link>
          ))}
          <Link className="repo-link ml-auto" {...target(scope, 'code', { ref: c.oid })}>
            浏览此版本
          </Link>
          {scope.mode === 'workspace' && writable && (
            <CherryPick key={c.oid} scope={scope} commit={c} />
          )}
        </div>
      </article>
      <Diff data={result.data} oid={c.oid} />
    </>
  );
}
export function Commits() {
  const { scope, search, refName } = useRepo();
  return (
    <>
      {(search.compare || search.commit) && (
        <Link
          className="repo-link"
          {...target(scope, 'commits', { ref: refName, author: search.author, path: search.path })}
        >
          ← 返回提交历史
        </Link>
      )}
      {search.commit ? (
        <Revision oid={search.commit} />
      ) : (
        <>
          <ComparisonForm key={search.compare ?? refName} />
          {search.compare ? <Comparison value={search.compare} /> : <History />}
        </>
      )}
    </>
  );
}
