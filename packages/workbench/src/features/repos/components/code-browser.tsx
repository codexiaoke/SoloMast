import type { GitBlob } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { PlusIcon, SearchIcon } from '../../../shared/components/icons/glyphs';
import { Button } from '../../../shared/components/ui/button';
import type { Draft } from '../api/commit';
import { breadcrumbs, target } from '../navigation';
import { ClonePopover } from './clone';
import { isEmpty, Pending } from './common';
import { EditDialog } from './edit-dialog';
import { FileView } from './file';
import { Inspector } from './inspector';
import { RefPicker, useRefs } from './ref-picker';
import { useRepo } from './repository';
import { TreeView } from './tree';

function PathBar() {
  const { search, refName, repo, scope } = useRepo();
  const crumbs = breadcrumbs(search.path ?? '');
  if (!crumbs.length) return null;
  return (
    <nav aria-label="仓库路径" className="repo-bar sm-mono text-[12.5px]">
      <Link className="repo-link" {...target(scope, 'code', { ref: refName })}>
        {repo.name}
      </Link>
      {crumbs.map((c, i) => (
        <span key={c.path} className="inline-flex items-center gap-1.5">
          <span className="text-[var(--sm-text-muted)]">/</span>
          {i === crumbs.length - 1 ? (
            <span className="font-medium text-[var(--sm-text)]">{c.name}</span>
          ) : (
            <Link className="repo-link" {...target(scope, 'code', { ref: refName, path: c.path })}>
              {c.name}
            </Link>
          )}
        </span>
      ))}
    </nav>
  );
}

function SearchResults({ q }: { q: string }) {
  const { reader, refName, scope } = useRepo();
  const result = useQuery(reader.search(refName, q));
  if (!result.data) return <Pending error={result.error} />;
  const { matches, truncated, skippedBinary, commitOid } = result.data;
  return (
    <section className="repo-card overflow-hidden p-0">
      <div className="repo-bar border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-4 py-2.5">
        <h2>{matches.length} 处匹配</h2>
        {truncated && <span className="repo-sub">仅显示部分结果</span>}
        {skippedBinary && <span className="repo-sub">已跳过二进制文件</span>}
        <Link
          {...target(scope, 'code', { ref: refName })}
          className="repo-link ml-auto text-[12px]"
        >
          退出搜索
        </Link>
      </div>
      {matches.map((m) => {
        const pos = m.text.toLowerCase().indexOf(q.toLowerCase());
        return (
          <Link
            key={JSON.stringify([m.path, m.line])}
            className="repo-row sm-mono block hover:bg-[var(--sm-bg-hover)]"
            {...target(scope, 'code', { ref: commitOid, path: m.path, view: 'blob', line: m.line })}
          >
            <span className="repo-link text-[12px]">
              {m.path}:{m.line}
            </span>
            <pre className="overflow-auto whitespace-pre-wrap text-[12px]">
              {pos < 0 ? (
                m.text
              ) : (
                <>
                  {m.text.slice(0, pos)}
                  <mark className="rounded bg-[var(--sm-tint-amber-bg)] px-0.5 text-[var(--sm-tint-amber-fg)]">
                    {m.text.slice(pos, pos + q.length)}
                  </mark>
                  {m.text.slice(pos + q.length)}
                </>
              )}
            </pre>
          </Link>
        );
      })}
    </section>
  );
}

export function CodeBrowser() {
  const { search, repo, scope, refName, writable } = useRepo();
  const navigate = useNavigate();
  const [draft, setDraft] = useState<Draft>();
  const file = !!search.path && (search.view === 'blob' || search.view === 'blame');
  const { branches, tags } = useRefs();
  const head = branches.data?.items.find((b) => b.name === refName);
  const empty =
    (branches.data?.items.length === 0 || isEmpty(branches.error)) &&
    refName === repo.defaultBranch;
  const canWrite = scope.mode === 'workspace' && writable && (!!head || empty);
  const directory = file ? search.path?.split('/').slice(0, -1).join('/') : search.path;
  const prefix = directory ? `${directory}/` : '';
  const showInspector = !search.q && !file;

  function create(kind: 'create' | 'upload', name = '') {
    setDraft({ kind, path: prefix + name, head: head?.oid });
  }
  function change(kind: 'update' | 'delete', blob: GitBlob) {
    setDraft({ kind, path: blob.path, head: blob.commitOid, blob });
  }

  const toolbar = (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex min-w-0 flex-wrap items-center gap-2.5">
        <RefPicker tab="code" />
        {search.path ? (
          <PathBar />
        ) : (
          <Link
            className="repo-sub inline-flex min-h-[28px] items-center gap-1.5 text-[12px] hover:text-[var(--sm-text)] hover:underline"
            {...target(scope, 'branches')}
          >
            <span className="sm-mono font-medium text-[var(--sm-text)]">
              {branches.data?.items.length ?? '—'}
            </span>
            <span>分支</span>
            <span>·</span>
            <span className="sm-mono font-medium text-[var(--sm-text)]">
              {tags.data?.items.length ?? '—'}
            </span>
            <span>标签</span>
          </Link>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-1.5 max-sm:w-full">
        <form
          key={search.q}
          className="flex items-center gap-1.5 max-sm:flex-1"
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            const q = String(new FormData(e.currentTarget).get('q') ?? '').trim();
            void navigate(target(scope, 'code', { ref: refName, q: q || undefined }));
          }}
        >
          <div className="repo-search-shell w-full sm:w-52">
            <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
            <input
              name="q"
              type="search"
              aria-label="搜索仓库代码"
              placeholder="搜索仓库代码…"
              defaultValue={search.q}
            />
          </div>
          <Button type="submit" size="sm" variant="secondary">
            搜索
          </Button>
        </form>
        {canWrite && (
          <>
            <Button size="sm" variant="secondary" onClick={() => create('upload')}>
              上传文件
            </Button>
            <Button size="sm" variant="secondary" onClick={() => create('create')}>
              <PlusIcon size={13} />
              新建文件
            </Button>
          </>
        )}
        <ClonePopover
          repo={repo}
          onlyHttps={scope.mode === 'public'}
          withArchives
          prominent
          credentialsRepoId={scope.mode === 'workspace' ? scope.repositoryId : undefined}
        />
      </div>
    </div>
  );

  return (
    <>
      {toolbar}
      {showInspector ? (
        <div className="repo-split">
          <div className="repo-stack">
            <TreeView create={canWrite ? () => create('create', 'README.md') : undefined} />
          </div>
          <Inspector />
        </div>
      ) : search.q ? (
        <SearchResults q={search.q} />
      ) : (
        <FileView key={search.path} change={canWrite ? change : undefined} />
      )}
      {draft && canWrite && scope.mode === 'workspace' && (
        <EditDialog scope={scope} draft={draft} close={() => setDraft(undefined)} />
      )}
    </>
  );
}
