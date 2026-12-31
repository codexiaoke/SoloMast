import type { GitCommit } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { ClockIcon } from '../../../shared/components/icons/glyphs';
import type { RepoScope } from '../api/reader';
import { target } from '../navigation';
import { Copy, relative } from './common';
import { useRepo } from './repository';

export function CommitLink({
  scope,
  commit,
  repoName,
}: {
  scope: RepoScope;
  commit: GitCommit;
  repoName?: string;
}) {
  return (
    <Link
      {...target(scope, 'commits', { commit: commit.oid })}
      className="group block min-w-0 rounded-[var(--sm-radius-md)] py-0.5 text-left"
      title={commit.subject}
    >
      <span className="block min-h-[24px] truncate text-[12.5px] font-medium leading-6 text-[var(--sm-text)] group-hover:text-[var(--sm-tint-indigo-fg)] group-hover:underline">
        {commit.subject}
      </span>
      <span className="repo-sub block truncate text-[11.5px]">
        {repoName && <>{repoName} · </>}
        <span className="sm-mono text-[var(--sm-tint-indigo-fg)]">{commit.oid.slice(0, 7)}</span> ·{' '}
        {commit.author.name} · {relative(commit.committer.when)}
      </span>
    </Link>
  );
}

export function LatestBanner({
  commit,
  commitCount,
  commitCountCapped,
}: {
  commit: GitCommit;
  commitCount?: number;
  commitCountCapped?: boolean;
}) {
  const { scope, search, refName } = useRepo();
  const link = target(scope, 'commits', { commit: commit.oid, ref: refName });
  return (
    <div className="flex flex-wrap items-center gap-3 border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3.5 py-2.5">
      <span className="grid size-7 shrink-0 place-items-center rounded-full bg-[var(--sm-tint-indigo-bg)] text-[11.5px] font-semibold text-[var(--sm-tint-indigo-fg)]">
        {Array.from(commit.author.name)[0]?.toUpperCase()}
      </span>
      <div className="min-w-36 flex-1">
        <Link
          {...link}
          className="inline-flex min-h-[24px] max-w-full items-center truncate text-[13px] font-medium text-[var(--sm-text)] hover:underline"
        >
          <span className="truncate">{commit.subject}</span>
        </Link>
        <div className="repo-sub text-[11.5px]">
          {commit.author.name} · {relative(commit.committer.when)}
        </div>
        {commit.body && (
          <details className="repo-sub mt-0.5">
            <summary className="cursor-pointer">提交正文</summary>
            <p className="mt-1 whitespace-pre-wrap">{commit.body}</p>
          </details>
        )}
      </div>
      <div className="flex shrink-0 items-center gap-2.5">
        <span className="repo-sha-group">
          <Link {...link} className="sm-mono" title={commit.oid}>
            {commit.oid.slice(0, 7)}
          </Link>
          <Copy text={commit.oid} label="复制提交 SHA" iconOnly />
        </span>
        <Link
          {...target(scope, 'commits', { path: search.path, ref: refName })}
          className="inline-flex min-h-[28px] items-center gap-1 rounded-[var(--sm-radius-md)] px-1.5 text-[12px] font-medium text-[var(--sm-text-muted)] transition-colors hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
        >
          <ClockIcon size={13} className="shrink-0" />
          {commitCount && commitCount > 0 ? (
            <span>
              <span className="sm-mono font-semibold text-[var(--sm-text)]">
                {commitCountCapped
                  ? `${commitCount.toLocaleString()}+`
                  : commitCount.toLocaleString()}
              </span>{' '}
              次提交
            </span>
          ) : (
            <span>历史</span>
          )}
        </Link>
      </div>
    </div>
  );
}

export function CommitBody({ commit }: { commit: GitCommit }) {
  return commit.body ? (
    <details className="repo-sub mt-0.5">
      <summary className="cursor-pointer">提交正文</summary>
      <p className="mt-1 whitespace-pre-wrap">{commit.body}</p>
    </details>
  ) : null;
}
