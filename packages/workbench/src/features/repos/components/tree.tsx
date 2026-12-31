import type { GitTreeEntry } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { FileTextIcon, FolderIcon } from '../../../shared/components/icons/glyphs';
import { Badge } from '../../../shared/components/ui/badge';
import { target } from '../navigation';
import { FirstPush } from './clone';
import { LatestBanner } from './commit-summary';
import { bytes, isEmpty, MarkdownView, Pending } from './common';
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
        className="repo-row sm-mono flex min-h-[34px] w-full cursor-pointer items-center gap-2 py-1.5 text-[12.5px] hover:bg-[var(--sm-bg-hover)]"
      >
        <FolderIcon size={14} className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
        <span className="truncate">{item.name}</span>
        <span className="repo-sub ml-auto">{expanded ? '−' : '+'}</span>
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
        if (item.type === 'commit') {
          return (
            <p key={item.path} className="repo-row sm-mono text-[12.5px]">
              {item.name} · 子模块 {item.oid.slice(0, 8)}
            </p>
          );
        }
        return (
          <Link
            key={item.path}
            {...target(scope, 'code', {
              ref: refName,
              path: item.path,
              view: folder ? 'tree' : 'blob',
            })}
            aria-current={item.path === search.path ? 'page' : undefined}
            className="repo-row flex min-h-[36px] items-center gap-2.5 py-1.5 text-[13px] hover:bg-[var(--sm-bg-hover)] aria-[current=page]:bg-[var(--sm-bg-selected)]"
          >
            <Icon
              size={14}
              className={
                folder
                  ? 'shrink-0 text-[var(--sm-tint-indigo-fg)]'
                  : 'shrink-0 text-[var(--sm-text-muted)]'
              }
            />
            <span className="sm-mono flex-1 truncate text-[12.5px]" title={item.name}>
              {item.name}
            </span>
            {!compact && (
              <>
                {item.mode === '100755' && <Badge>可执行</Badge>}
                {item.mode === '120000' && <Badge>软链</Badge>}
                <span className="repo-sub sm-mono w-20 text-right text-[12px]">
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
    <article id="repo-readme" className="repo-card scroll-mt-16 overflow-hidden p-0">
      <div className="flex items-center gap-2 border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-4 py-2">
        <FileTextIcon size={13} className="text-[var(--sm-text-muted)]" />
        <h2 className="sm-mono text-[12.5px] font-semibold">{path}</h2>
      </div>
      <div className="px-5 py-4">
        <MarkdownView content={blob.data.content} path={path} />
      </div>
    </article>
  );
}

export function TreeView({ create }: { create?: () => void }) {
  const { scope, reader, refName, readRef, repo, search } = useRepo();
  const tree = useQuery(reader.tree(readRef, search.path));
  const latest = useQuery(reader.commits({ ref: readRef, path: search.path, limit: 1 }));
  const insights = useQuery({ ...reader.insights(readRef), enabled: !search.path });
  const commit = latest.data?.items[0];
  const readme = tree.data?.entries.find((e) => e.type === 'blob' && /^readme\.md$/i.test(e.name));
  return (
    <>
      {tree.data ? (
        <section className="repo-card overflow-hidden p-0">
          {commit ? (
            <LatestBanner
              commit={commit}
              commitCount={!search.path ? insights.data?.commitCount : undefined}
              commitCountCapped={!search.path ? insights.data?.commitCountCapped : undefined}
            />
          ) : (
            <Pending error={latest.error} />
          )}
          {search.path && (
            <Link
              className="repo-row repo-link flex w-full text-[12.5px]"
              {...target(scope, 'code', {
                ref: refName,
                path: search.path.split('/').slice(0, -1).join('/') || undefined,
              })}
            >
              .. 返回上级目录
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
    </>
  );
}
