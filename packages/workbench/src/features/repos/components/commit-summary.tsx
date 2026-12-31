import type { GitCommit } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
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
      className="group block min-w-0 text-left"
      title={commit.subject}
    >
      <span className="block truncate font-medium group-hover:underline">{commit.subject}</span>
      <span className="repo-sub block truncate">
        {repoName && <>{repoName} · </>}
        <span className="sm-mono text-[var(--sm-tint-indigo-fg)]">{commit.oid.slice(0, 8)}</span> ·{' '}
        {commit.author.name} · {relative(commit.committer.when)}
      </span>
    </Link>
  );
}
export function LatestBanner({ commit }: { commit: GitCommit }) {
  const { scope, search, refName } = useRepo();
  const link = target(scope, 'commits', { commit: commit.oid, ref: refName });
  return (
    <div className="repo-bar sticky top-0 z-10 rounded-t-[10px] border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3">
      <span className="grid size-8 shrink-0 place-items-center rounded-full bg-[var(--sm-tint-indigo-bg)] font-semibold text-[var(--sm-tint-indigo-fg)]">
        {Array.from(commit.author.name)[0]?.toUpperCase()}
      </span>
      <div className="min-w-36 flex-1">
        <Link {...link} className="block truncate font-semibold hover:underline">
          {commit.subject}
        </Link>
        <div className="repo-sub">
          {commit.author.name} · {relative(commit.committer.when)}
        </div>
        {commit.body && (
          <details className="repo-sub">
            <summary className="cursor-pointer">提交正文</summary>
            <p className="whitespace-pre-wrap">{commit.body}</p>
          </details>
        )}
      </div>
      <Link {...link} className="repo-link sm-mono">
        {commit.oid.slice(0, 8)}
      </Link>
      <Copy text={commit.oid} label="复制 SHA" />
      <Link
        {...target(scope, 'commits', { path: search.path, ref: refName })}
        className="repo-link"
      >
        查看提交历史
      </Link>
    </div>
  );
}

export function CommitBody({ commit }: { commit: GitCommit }) {
  return commit.body ? (
    <details className="repo-sub">
      <summary className="cursor-pointer">提交正文</summary>
      <p className="whitespace-pre-wrap">{commit.body}</p>
    </details>
  ) : null;
}
