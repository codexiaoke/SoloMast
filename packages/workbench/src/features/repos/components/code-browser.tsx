import type { GitBlob } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { Button } from '../../../shared/components/ui/button';
import type { Draft } from '../api/commit';
import { breadcrumbs, target } from '../navigation';
import { isEmpty, Pending } from './common';
import { EditDialog } from './edit-dialog';
import { FileView } from './file';
import { RefPicker } from './ref-picker';
import { useRepo } from './repository';
import { TreeView } from './tree';

function PathBar() {
  const { search, refName, repo, scope } = useRepo();
  const crumbs = breadcrumbs(search.path ?? '');
  return (
    <nav aria-label="仓库路径" className="repo-bar sm-mono">
      <Link className="repo-link" {...target(scope, 'code', { ref: refName })}>
        {repo.name}
      </Link>
      {crumbs.map((c, i) => (
        <span key={c.path}>
          {' '}
          /{' '}
          {i === crumbs.length - 1 ? (
            c.name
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
    <section className="repo-card p-0">
      <div className="repo-bar p-3">
        <h2>{matches.length} 处匹配</h2>
        {truncated && <span className="repo-sub">仅显示部分结果</span>}
        {skippedBinary && <span className="repo-sub">已跳过二进制文件</span>}
        <Link {...target(scope, 'code', { ref: refName })} className="repo-link ml-auto">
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
            <span className="repo-link">
              {m.path}:{m.line}
            </span>
            <pre className="overflow-auto whitespace-pre-wrap">
              {pos < 0 ? (
                m.text
              ) : (
                <>
                  {m.text.slice(0, pos)}
                  <mark className="bg-[var(--sm-tint-amber-bg)] text-[var(--sm-tint-amber-fg)]">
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
  const { search, repo, reader, scope, refName, writable } = useRepo();
  const navigate = useNavigate();
  const [draft, setDraft] = useState<Draft>();
  const file = !!search.path && (search.view === 'blob' || search.view === 'blame');
  const branches = useQuery(reader.branches());
  const head = branches.data?.items.find((b) => b.name === refName);
  const empty =
    (branches.data?.items.length === 0 || isEmpty(branches.error)) &&
    refName === repo.defaultBranch;
  const canWrite = scope.mode === 'workspace' && writable && (!!head || empty);
  const directory = file ? search.path?.split('/').slice(0, -1).join('/') : search.path;
  const prefix = directory ? `${directory}/` : '';
  function create(kind: 'create' | 'upload', name = '') {
    setDraft({ kind, path: prefix + name, head: head?.oid });
  }
  function change(kind: 'update' | 'delete', blob: GitBlob) {
    setDraft({ kind, path: blob.path, head: blob.commitOid, blob });
  }
  return (
    <>
      <div className="repo-bar">
        <RefPicker tab="code" />
        <form
          key={search.q}
          className="repo-bar flex-1"
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            const q = String(new FormData(e.currentTarget).get('q') ?? '').trim();
            void navigate(target(scope, 'code', { ref: refName, q: q || undefined }));
          }}
        >
          <input
            className="repo-field min-w-36 flex-1"
            name="q"
            type="search"
            aria-label="搜索仓库代码"
            placeholder="搜索仓库代码"
            defaultValue={search.q}
          />
          <Button type="submit" variant="secondary">
            搜索
          </Button>
        </form>
        {canWrite && (
          <>
            <Button variant="secondary" onClick={() => create('upload')}>
              上传文件
            </Button>
            <Button onClick={() => create('create')}>新建文件</Button>
          </>
        )}
      </div>
      <PathBar />
      {search.q ? (
        <SearchResults q={search.q} />
      ) : file ? (
        <FileView key={search.path} change={canWrite ? change : undefined} />
      ) : (
        <TreeView create={canWrite ? () => create('create', 'README.md') : undefined} />
      )}
      {draft && canWrite && scope.mode === 'workspace' && (
        <EditDialog scope={scope} draft={draft} close={() => setDraft(undefined)} />
      )}
    </>
  );
}
