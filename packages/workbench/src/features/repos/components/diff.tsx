import type { GitDiffFile } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useId } from 'react';
import { target } from '../navigation';
import { useRepo } from './repository';

// The backend emits numstat and patch in the same Git diff queue order, including quoted paths.
export function splitPatch(patch: string) {
  return patch
    .split(/^(?=diff --git )/m)
    .filter((part) => part.startsWith('diff --git '))
    .map((part) => {
      let left = 0,
        right = 0,
        inHunk = false;
      return part
        .replace(/\n$/, '')
        .split('\n')
        .map((text, index) => {
          const hunk = /^@@ -(\d+)(?:,\d+)? \+(\d+)/.exec(text);
          if (hunk) {
            left = Number(hunk[1]);
            right = Number(hunk[2]);
            inHunk = true;
          }
          const prefix = inHunk ? text[0] : null;
          const oldLine = prefix === '-' || prefix === ' ' ? left++ : undefined;
          const newLine = prefix === '+' || prefix === ' ' ? right++ : undefined;
          return {
            text,
            oldLine,
            newLine,
            index,
            tone:
              prefix === '+'
                ? 'bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]'
                : prefix === '-'
                  ? 'bg-[var(--sm-tint-coral-bg)] text-[var(--sm-tint-coral-fg)]'
                  : hunk
                    ? 'bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]'
                    : '',
          };
        });
    });
}
function Stats({ file }: { file: GitDiffFile }) {
  return (
    <span className="sm-mono shrink-0">
      <span className="text-[var(--sm-tint-emerald-fg)]">+{file.additions}</span>{' '}
      <span className="text-[var(--sm-tint-coral-fg)]">−{file.deletions}</span>
    </span>
  );
}
export type Anchor = { path: string; side: 'left' | 'right'; line: number };
export function Diff({
  comment,
  data,
  oid,
}: {
  comment?: (anchor: Anchor) => void;
  data: { patch: string; files: GitDiffFile[]; truncated: boolean };
  oid: string;
}) {
  const { scope } = useRepo();
  const prefix = useId();
  const pieces = splitPatch(data.patch);
  return (
    <>
      <div className="repo-card space-y-1">
        <h2>变更文件 · {data.files.length}</h2>
        {data.truncated && (
          <p className="text-[var(--sm-tint-amber-fg)]">差异过大，部分补丁未显示。</p>
        )}
        {data.files.map((file, i) => (
          <button
            className="repo-link sm-mono flex w-full justify-between gap-3"
            type="button"
            key={file.path}
            onClick={() => document.getElementById(prefix + i)?.scrollIntoView({ block: 'start' })}
          >
            <span>
              {file.oldPath && file.oldPath !== file.path ? `${file.oldPath} → ` : ''}
              {file.path}
            </span>
            <Stats file={file} />
          </button>
        ))}
      </div>
      {data.files.map((file, i) => (
        <article key={file.path} id={prefix + i} className="repo-card overflow-hidden p-0">
          <div className="repo-bar bg-[var(--sm-bg-well)] p-3">
            <span className="sm-mono flex-1">{file.path}</span>
            <Stats file={file} />
            {file.status !== 'deleted' && (
              <Link
                className="repo-link"
                {...target(scope, 'code', { ref: oid, path: file.path, view: 'blob' })}
              >
                查看文件
              </Link>
            )}
          </div>
          {file.binary ? (
            <p className="repo-row">二进制文件变更</p>
          ) : pieces[i] ? (
            <div className="overflow-auto">
              <pre className="sm-mono w-max min-w-full text-xs leading-5">
                {pieces[i].map((line) => (
                  <span className={`block pr-3 ${line.tone}`} key={line.index}>
                    <span className="inline-block w-12 select-none pr-2 text-right text-[var(--sm-text-muted)]">
                      {line.oldLine}
                    </span>
                    <span className="mr-3 inline-block w-12 select-none border-r border-[var(--sm-hairline)] pr-2 text-right text-[var(--sm-text-muted)]">
                      {line.newLine}
                    </span>
                    {comment && (line.newLine || line.oldLine) && (
                      <button
                        type="button"
                        className="repo-link mr-2 px-1 hover:bg-[var(--sm-bg-selected)]"
                        aria-label={`添加行内评论 ${file.path}:${line.newLine ?? line.oldLine}`}
                        onClick={() =>
                          comment(
                            line.newLine
                              ? { path: file.path, line: line.newLine, side: 'right' }
                              : {
                                  path: file.oldPath || file.path,
                                  line: line.oldLine ?? 1,
                                  side: 'left',
                                },
                          )
                        }
                      >
                        ＋
                      </button>
                    )}
                    {line.text}
                  </span>
                ))}
              </pre>
            </div>
          ) : (
            <p className="repo-row repo-sub">未提供文本补丁</p>
          )}
        </article>
      ))}
    </>
  );
}
