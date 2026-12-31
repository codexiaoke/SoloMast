import type { GitBlob } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { Button } from '../../../shared/components/ui/button';
import { target } from '../navigation';
import { Archives } from './clone';
import { bytes, Copy, download, MarkdownView, Pending } from './common';
import { useRepo } from './repository';
import { Blame, Source } from './source';
import { FileTree } from './tree';

interface FileProps {
  change?: (kind: 'update' | 'delete', blob: GitBlob) => void;
}
export function FileView({ change }: FileProps) {
  const { reader, refName, search, scope } = useRepo();
  const path = search.path ?? '';
  const directory = path.split('/').slice(0, -1).join('/');
  const query = useQuery(reader.blob(refName, path));

  const [open, setOpen] = useState(true);
  const [preview, setPreview] = useState(!search.line);
  const blob = query.data;
  if (!blob) return <Pending error={query.error} />;
  const blame = search.view === 'blame';
  const markdown = /\.(md|markdown)$/i.test(path);
  const full = !blob.binary && !blob.truncated;
  return (
    <div
      className={
        'grid min-w-0 grid-cols-1 items-start gap-3 ' +
        (open ? 'lg:grid-cols-[210px_minmax(0,1fr)]' : '')
      }
    >
      {open && (
        <aside className="repo-card max-h-56 overflow-auto p-0 lg:max-h-[70vh]">
          <h2 className="p-3">文件树</h2>
          {directory && (
            <Link
              className="repo-row repo-link block"
              {...target(scope, 'code', { ref: refName, path: directory })}
            >
              返回目录
            </Link>
          )}
          <FileTree />
        </aside>
      )}
      <section className="repo-card overflow-hidden p-0">
        <div className="repo-bar border-b border-[var(--sm-hairline)] p-2">
          <Button variant="ghost" size="sm" onClick={() => setOpen(!open)}>
            {open ? '收起目录' : '展开目录'}
          </Button>
          <span className="repo-sub sm-mono mr-auto">{bytes(blob.size)}</span>
          {markdown && !blame && full && (
            <Button size="sm" variant="secondary" onClick={() => setPreview(!preview)}>
              {preview ? '源码' : '预览'}
            </Button>
          )}
          {full && (
            <>
              <Copy text={blob.content} />
              <Button
                size="sm"
                variant="secondary"
                onClick={() =>
                  download(
                    new Blob([blob.content], { type: 'text/plain' }),
                    path.split('/').at(-1) ?? 'raw',
                  )
                }
              >
                下载原文
              </Button>
              <Link
                className="repo-link"
                {...target(scope, 'code', { ref: refName, path, view: blame ? 'blob' : 'blame' })}
              >
                {blame ? '返回文件' : '追溯 (Blame)'}
              </Link>
              {change && (
                <Button size="sm" variant="secondary" onClick={() => change('update', blob)}>
                  编辑
                </Button>
              )}
            </>
          )}
          {change && (
            <Button size="sm" variant="danger-outline" onClick={() => change('delete', blob)}>
              删除文件
            </Button>
          )}
        </div>
        {blob.truncated && <p className="repo-well">仅显示开头部分，请下载源码包查看完整文件。</p>}
        {blob.binary || blob.truncated ? (
          <div className="p-2">
            <Archives />
          </div>
        ) : null}
        {blob.binary ? (
          <p className="repo-well">二进制文件无法预览，请下载源码包。</p>
        ) : blame ? (
          <Blame blob={blob} />
        ) : markdown && preview && full ? (
          <article className="p-4">
            <MarkdownView content={blob.content} path={path} />
          </article>
        ) : (
          <Source key={search.line} content={blob.content} />
        )}
      </section>
    </div>
  );
}
