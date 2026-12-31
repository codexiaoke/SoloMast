import type {
  GitPullRequest,
  GitPullState,
  GitRepository,
  PublicGitPullRequest,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useApiClient } from '../../../core/api-context';
import { SearchIcon } from '../../../shared/components/icons/glyphs';
import { Badge } from '../../../shared/components/ui/badge';
import { SegmentedControl } from '../../../shared/components/ui/surface-card';
import { forkOptions } from '../api/management';
import type { RepoScope, WorkspaceScope } from '../api/reader';
import { target } from '../navigation';
import { relative } from './common';

type Pull = GitPullRequest | PublicGitPullRequest;
const states: Record<Filter, string> = {
  open: '打开中',
  draft: '草稿',
  merged: '已合并',
  closed: '已关闭',
  all: '全部',
};
export type Filter = GitPullState | 'all';

export function PullFilters({
  state,
  set,
  q,
  search,
}: {
  state: Filter;
  set: (s: Filter) => void;
  q: string;
  search: (q: string) => void;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5">
      <SegmentedControl<Filter>
        ariaLabel="按状态筛选合并请求"
        value={state}
        onChange={set}
        options={(Object.keys(states) as Filter[]).map((id) => ({ id, label: states[id] }))}
      />
      <div className="repo-search-shell w-full sm:w-64">
        <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
        <input
          type="search"
          aria-label="搜索合并请求"
          placeholder="搜索标题、编号或分支…"
          value={q}
          onChange={(e) => search(e.target.value)}
        />
      </div>
    </div>
  );
}

export function matchesPull(p: Pull, q: string) {
  return [p.title, `#${p.number}`, p.sourceBranch, p.targetBranch, p.description]
    .join(' ')
    .toLowerCase()
    .includes(q.trim().toLowerCase());
}

export function PullStatus({ state }: { state: GitPullState }) {
  return (
    <Badge tone={state === 'open' ? 'ok' : state === 'merged' ? 'accent' : 'neutral'}>
      {states[state]}
    </Badge>
  );
}

export function PullRefs({
  pull,
  scope,
  repos,
}: {
  pull: Pull;
  scope: RepoScope;
  repos?: GitRepository[];
}) {
  const id =
    scope.mode === 'workspace' &&
    'sourceRepositoryId' in pull &&
    pull.sourceRepositoryId !== scope.repositoryId
      ? pull.sourceRepositoryId
      : undefined;
  const name = repos?.find((r) => r.id === id)?.name;
  return (
    <span className="sm-mono repo-sub">
      {id && scope.mode === 'workspace' && <>{name ?? <ForkName scope={scope} id={id} />}:</>}
      {pull.sourceBranch} → {pull.targetBranch}
    </span>
  );
}

function ForkName({ scope, id }: { scope: WorkspaceScope; id: string }) {
  const forks = useQuery(forkOptions(useApiClient(), scope));
  return forks.data?.find((r) => r.id === id)?.name ?? '外部仓库';
}

export function PullRow({
  pull,
  scope,
  name,
  repos,
}: {
  pull: Pull;
  scope: RepoScope;
  name?: string;
  repos?: GitRepository[];
}) {
  return (
    <Link
      {...target(scope, 'pulls', { pr: pull.number })}
      className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1.5 px-4 py-3 transition-colors hover:bg-[var(--sm-bg-hover)]/70"
    >
      <div className="min-w-0 flex-1 space-y-1">
        <div className="flex flex-wrap items-center gap-2">
          <PullStatus state={pull.state} />
          <span className="text-[14px] font-semibold text-[var(--sm-text)]">{pull.title}</span>
        </div>
        <div className="repo-sub flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[12px]">
          <span className="sm-mono">
            {name ? `${name} ` : ''}#{pull.number}
          </span>
          <span>·</span>
          <PullRefs pull={pull} scope={scope} repos={repos} />
        </div>
      </div>
      <span className="repo-sub shrink-0 text-[12px]">{relative(pull.updatedAt)}更新</span>
    </Link>
  );
}
