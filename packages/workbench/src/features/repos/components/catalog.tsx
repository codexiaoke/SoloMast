import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { Badge } from '../../../shared/components/ui/badge';
import { target } from '../navigation';
import { Pending, relative } from './common';
import { useRefs } from './ref-picker';
import { useRepo } from './repository';

export function Branches() {
  const { scope, repo } = useRepo();
  const { branches, tags } = useRefs();
  return (
    <>
      <section className="repo-card space-y-2">
        <h2>分支 · {branches.data?.items.length ?? '—'}</h2>
        {!branches.data ? (
          <Pending error={branches.error} />
        ) : (
          branches.data.items.map((b) => (
            <div key={b.name} className="repo-row">
              <div className="repo-bar">
                <Link className="repo-link sm-mono" {...target(scope, 'code', { ref: b.name })}>
                  {b.name}
                </Link>
                {b.isDefault ? (
                  <Badge>默认</Badge>
                ) : (
                  <>
                    <span className="repo-sub">
                      领先 {b.ahead} · 落后 {b.behind}
                    </span>
                    <Link
                      className="repo-link ml-auto"
                      {...target(scope, 'commits', {
                        compare: `${repo.defaultBranch}...${b.name}`,
                      })}
                    >
                      对比
                    </Link>
                  </>
                )}
              </div>
              <Link
                className="repo-sub hover:underline"
                {...target(scope, 'commits', { commit: b.oid, ref: b.name })}
              >
                <span className="sm-mono">{b.oid.slice(0, 8)}</span> · {b.subject} ·{' '}
                {relative(b.committedAt)}
              </Link>
            </div>
          ))
        )}
        {!branches.data?.items.length && branches.data && <p className="repo-sub">暂无分支</p>}
      </section>
      <section className="repo-card space-y-2">
        <h2>标签 · {tags.data?.items.length ?? '—'}</h2>
        {!tags.data ? (
          <Pending error={tags.error} />
        ) : (
          tags.data.items.map((t) => (
            <div key={t.name} className="repo-row">
              <Link
                className="repo-link sm-mono"
                {...target(scope, 'code', { ref: `refs/tags/${t.name}` })}
              >
                {t.name}
              </Link>
              <p className="repo-sub">
                <span className="sm-mono">{t.targetOid.slice(0, 8)}</span> ·{' '}
                {t.annotated ? '附注标签' : '轻量标签'} {t.message}
              </p>
            </div>
          ))
        )}
        {!tags.data?.items.length && tags.data && <p className="repo-sub">暂无标签</p>}
      </section>
    </>
  );
}
const states = { draft: '草稿', open: '开放中', merged: '已合并', closed: '已关闭' };
export function PullRequests() {
  const { reader, search, scope } = useRepo();
  const list = useQuery(reader.pulls());
  if (!list.data) return <Pending error={list.error} />;
  const rows = [...list.data].sort(
    (a, b) => Number(b.number === search.pr) - Number(a.number === search.pr),
  );
  return (
    <section className="repo-stack">
      <h2 className="repo-heading">合并请求 · {rows.length}</h2>
      {rows.map((pr) => (
        <article
          className={
            'repo-card space-y-2 ' +
            (pr.number === search.pr ? 'border-[var(--sm-focus-ring)]' : '')
          }
          key={pr.number}
        >
          <div className="repo-bar">
            <Badge tone={pr.state === 'open' ? 'ok' : 'neutral'}>{states[pr.state]}</Badge>
            <Link
              {...target(scope, 'pulls', { pr: pr.number })}
              className="font-semibold hover:underline"
            >
              #{pr.number} {pr.title}
            </Link>
            <span className="repo-sub ml-auto">{relative(pr.updatedAt)}</span>
          </div>
          <p className="sm-mono repo-sub">
            {pr.sourceBranch} → {pr.targetBranch}
          </p>
          <p className={pr.number === search.pr ? 'whitespace-pre-wrap' : 'line-clamp-2'}>
            {pr.description}
          </p>
        </article>
      ))}
      {!rows.length && <p className="repo-card">暂无合并请求</p>}
    </section>
  );
}
export function Releases() {
  const { reader, scope } = useRepo();
  const list = useQuery(reader.releases());
  if (!list.data) return <Pending error={list.error} />;
  const items = list.data.items.filter((r) => scope.mode === 'workspace' || !r.draft);
  return (
    <section className="repo-stack">
      <h2 className="repo-heading">版本发布</h2>
      {items.map((r) => (
        <article key={r.id} className="repo-card space-y-2">
          <div className="repo-bar">
            <h2>{r.title || r.tagName}</h2>
            <Badge>{r.draft ? '草稿' : r.prerelease ? '预发布' : '正式版'}</Badge>
            <Link className="repo-link sm-mono" {...target(scope, 'code', { ref: r.commitOid })}>
              {r.tagName}
            </Link>
            <span className="repo-sub ml-auto">{relative(r.publishedAt ?? r.createdAt)}</span>
          </div>
          <p className="whitespace-pre-wrap">{r.body}</p>
        </article>
      ))}
      {!items.length && <p className="repo-card">暂无发布版本</p>}
    </section>
  );
}
