import type { GitTreeEntry } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { FileTextIcon, FolderIcon } from '../../../shared/components/icons/glyphs';
import { target } from '../navigation';
import { FirstPush } from './clone';
import { LatestBanner } from './commit-summary';
import { bytes, isEmpty, MarkdownView, Pending } from './common';
import { Inspector } from './inspector';
import { useRepo } from './repository';

function Folder({ item }: { item: GitTreeEntry }) {
  const { search } = useRepo();
  const [expanded, set] = useState(search.path?.startsWith(`${item.path}/`) ?? false);
  return (
    <>
      <button
        type="button"
        aria-expanded={expanded}
        onClick={() => set(!expanded)}
        className="repo-row sm-mono flex w-full cursor-pointer items-center gap-2 py-2 hover:bg-[var(--sm-bg-hover)]"
      >
        <FolderIcon size={15} className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
        <span className="truncate">{item.name}</span>
        <span className="ml-auto">{expanded ? '−' : '+'}</span>
      </button>
      {expanded && (
        <div className="ml-3 border-l border-[var(--sm-hairline)]">
          <FileTree path={item.path} />
        </div>
      )}
    </>
  );
}

export function FileTree({ path }: { path?: string }) {
  const { reader, readRef } = useRepo();
  const query = useQuery(reader.tree(readRef, path));
  if (!query.data) return <Pending error={query.error} />;
  return <FileList items={query.data.entries} compact />;
}

function FileList({ items, compact = false }: { items: GitTreeEntry[]; compact?: boolean }) {
  const { scope, refName, search } = useRepo();
  return (
    <div>
      {items.map((item) => {
        const folder = item.type === 'tree';
        if (compact && folder) return <Folder key={item.path} item={item} />;
        const Icon = folder ? FolderIcon : FileTextIcon;
        if (item.type === 'commit')
          return (
            <p key={item.path} className="repo-row sm-mono">
              {item.name} · 子模块 {item.oid.slice(0, 8)}
            </p>
          );
        return (
          <Link
            key={item.path}
            {...target(scope, 'code', {
              ref: refName,
              path: item.path,
              view: folder ? 'tree' : 'blob',
            })}
            aria-current={item.path === search.path ? 'page' : undefined}
            className="repo-row sm-mono flex items-center gap-2 py-2 hover:bg-[var(--sm-bg-hover)] aria-[current=page]:bg-[var(--sm-bg-selected)]"
          >
            <Icon
              size={15}
              className={
                folder
                  ? 'shrink-0 text-[var(--sm-tint-indigo-fg)]'
                  : 'shrink-0 text-[var(--sm-text-muted)]'
              }
            />
            <span className="flex-1 truncate" title={item.name}>
              {item.name}
            </span>
            {!compact && (
              <>
                <span className="repo-sub hidden sm:block">{item.mode}</span>
                <span className="repo-sub w-20 text-right">
                  {folder ? '目录' : bytes(item.size)}
                </span>
              </>
            )}
          </Link>
        );
      })}
    </div>
  );
}
function Readme({ path, oid }: { path: string; oid: string }) {
  const { reader } = useRepo();
  const blob = useQuery(reader.blob(oid, path));
  if (!blob.data) return <Pending error={blob.error} />;
  if (blob.data.binary || blob.data.truncated) return null;
  return (
    <article className="repo-card">
      <h2 className="sm-mono border-b border-[var(--sm-hairline)] pb-3">{path}</h2>
      <MarkdownView content={blob.data.content} path={path} />
    </article>
  );
}
export function TreeView({ create }: { create?: () => void }) {
  const { scope, reader, refName, readRef, repo, search } = useRepo();
  const tree = useQuery(reader.tree(readRef, search.path));
  const latest = useQuery(reader.commits({ ref: readRef, path: search.path, limit: 1 }));
  const commit = latest.data?.items[0];
  const readme = tree.data?.entries.find((e) => e.type === 'blob' && /^readme\.md$/i.test(e.name));
  return (
    <div className="repo-split">
      <div className="repo-stack">
        {tree.data ? (
          <section className="repo-card p-0">
            {commit ? <LatestBanner commit={commit} /> : <Pending error={latest.error} />}
            {search.path && (
              <Link
                className="repo-row repo-link block"
                {...target(scope, 'code', {
                  ref: refName,
                  path: search.path.split('/').slice(0, -1).join('/') || undefined,
                })}
              >
                .. 返回上级
              </Link>
            )}
            <FileList items={tree.data.entries} />
            {!tree.data.entries.length && <p className="repo-row repo-sub">目录为空</p>}
          </section>
        ) : isEmpty(tree.error) && 'setupHints' in repo ? (
          <FirstPush repo={repo} create={create} />
        ) : (
          <Pending error={tree.error} />
        )}
        {readme && tree.data && <Readme path={readme.path} oid={tree.data.commitOid} />}
      </div>
      <Inspector />
    </div>
  );
}
