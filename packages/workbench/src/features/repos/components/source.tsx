import type { GitBlob } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useCallback, useState } from 'react';
import { Button } from '../../../shared/components/ui/button';
import { target } from '../navigation';
import { Pending, relative } from './common';
import { useRepo } from './repository';

export function Source({ content }: { content: string }) {
  const { search } = useRepo();
  const [offset, setOffset] = useState(Math.floor(((search.line ?? 1) - 1) / 1000) * 1000);
  const reveal = useCallback((el: HTMLSpanElement | null) => {
    el?.scrollIntoView({ block: 'center' });
  }, []);
  const lines = content.split('\n');
  if (lines.at(-1) === '') lines.pop();
  const start = offset >= lines.length ? 0 : offset;
  return (
    <>
      {lines.length > 1000 && (
        <div className="repo-bar p-2">
          <Button
            size="sm"
            variant="secondary"
            disabled={!start}
            onClick={() => setOffset(start - 1000)}
          >
            上一页
          </Button>
          <span className="sm-mono">
            {start + 1}–{Math.min(lines.length, start + 1000)} / {lines.length}
          </span>
          <Button
            size="sm"
            variant="secondary"
            disabled={start + 1000 >= lines.length}
            onClick={() => setOffset(start + 1000)}
          >
            下一页
          </Button>
        </div>
      )}
      <pre className="sm-mono overflow-auto py-2 text-[12.5px] leading-[21px]">
        {lines.slice(start, start + 1000).map((text, i) => {
          const n = start + i + 1;
          return (
            <span
              key={n}
              ref={n === search.line ? reveal : undefined}
              className={
                'block min-w-max pr-3 ' +
                (n === search.line
                  ? 'bg-[var(--sm-tint-amber-bg)]'
                  : 'hover:bg-[var(--sm-bg-hover)]')
              }
            >
              <span className="inline-block w-16 select-none pr-4 text-right text-[var(--sm-text-muted)]">
                {n}
              </span>
              {text}
            </span>
          );
        })}
      </pre>
    </>
  );
}
export function Blame({ blob }: { blob: GitBlob }) {
  const { reader, scope } = useRepo();
  const blame = useQuery(reader.blame(blob.commitOid, blob.path));
  if (!blame.data) return <Pending error={blame.error} />;
  return (
    <div className="sm-mono overflow-auto py-2 text-xs leading-[23px]">
      {blame.data.lines.map((line, i) => {
        const first = blame.data.lines[i - 1]?.commitOid !== line.commitOid;
        return (
          <div
            className="flex min-w-max whitespace-pre hover:bg-[var(--sm-bg-hover)]"
            key={line.line}
          >
            <span
              className="w-64 truncate border-r border-[var(--sm-hairline)] px-2"
              title={line.summary}
            >
              {first && (
                <>
                  <Link
                    className="repo-link"
                    {...target(scope, 'commits', { commit: line.commitOid })}
                  >
                    {line.commitOid.slice(0, 8)}
                  </Link>{' '}
                  {line.authorName} · {relative(line.authorTime)}
                </>
              )}
            </span>
            <span className="repo-sub w-14 select-none pr-3 text-right">{line.line}</span>
            {line.text}
          </div>
        );
      })}
    </div>
  );
}
