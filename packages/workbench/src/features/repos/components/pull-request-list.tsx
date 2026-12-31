import type {
  GitPullRequest,
  GitPullState,
  GitRepository,
  PublicGitPullRequest,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useApiClient } from '../../../core/api-context';
import { Badge } from '../../../shared/components/ui/badge';
import { Button } from '../../../shared/components/ui/button';
import { forkOptions } from '../api/management';
import type { RepoScope, WorkspaceScope } from '../api/reader';
import { target } from '../navigation';
import { relative } from './common';

type Pull = GitPullRequest | PublicGitPullRequest;
const states = { open: '打开中', draft: '草稿', merged: '已合并', closed: '已关闭', all: '全部' };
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
    <div className="repo-bar">
      {(Object.keys(states) as Filter[]).map((id) => (
        <Button
          size="sm"
          key={id}
          variant={state === id ? 'secondary' : 'ghost'}
          aria-pressed={state === id}
          onClick={() => set(id)}
        >
          {states[id]}
        </Button>
      ))}
      <input
        type="search"
        className="repo-field flex-1"
        aria-label="搜索合并请求"
        placeholder="搜索标题、编号或分支"
        value={q}
        onChange={(e) => search(e.target.value)}
      />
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
      className="repo-card block space-y-1 hover:bg-[var(--sm-bg-hover)]"
    >
      <div className="repo-bar">
        <PullStatus state={pull.state} />
        <span className="repo-sub">
          {name} #{pull.number}
        </span>
        <h2>{pull.title}</h2>
        <span className="repo-sub ml-auto">{relative(pull.updatedAt)}更新</span>
      </div>
      <PullRefs pull={pull} scope={scope} repos={repos} />
    </Link>
  );
}
