import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { PlusIcon } from '../../../../shared/components/icons/glyphs';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { useRepositories } from '../../api/workspace';
import { Pending } from '../../components/common';
import type { OverviewSearch } from '../../navigation';
import { CreateRepoDialog } from './create-repo-dialog';
import { Pulse } from './pulse';
import { RepoRow } from './repo-row';

const filters = [
  ['all', '全部'],
  ['private', '私有'],
  ['public', '公开'],
  ['archived', '归档'],
  ['trash', '回收站'],
] as const;

export function ReposOverviewPage({ search }: { search: OverviewSearch }) {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const [creating, setCreating] = useState(false);
  const [limit, setLimit] = useState(12);
  const { filter = 'all', q = '', sort = 'updated' } = search;
  const query = useRepositories(workspace.id, filter === 'trash', true);
  const repos = query.data ?? [];
  const rows = repos.filter((r) => {
    if (filter === 'trash' ? !r.deletedAt : !!r.deletedAt) return false;
    if (filter === 'archived' && !r.archivedAt) return false;
    if ((filter === 'private' || filter === 'public') && filter !== r.visibility) return false;
    return `${r.name} ${r.description}`.toLowerCase().includes(q.trim().toLowerCase());
  });
  if (sort === 'name') rows.sort((a, b) => a.name.localeCompare(b.name));
  function update(next: OverviewSearch) {
    setLimit(12);
    void navigate({ to: '/repos', search: { ...search, ...next }, replace: true });
  }
  return (
    <div className="repo-page repo-stack">
      <header className="repo-bar">
        <h1 className="text-[22px] font-semibold">
          代码仓库{' '}
          <span className="sm-mono repo-sub">
            {rows.length} / {repos.length}
          </span>
        </h1>
        <input
          type="search"
          className="repo-field min-w-36 flex-1"
          aria-label="搜索仓库"
          placeholder="搜索名称或描述"
          value={q}
          onChange={(e) => update({ q: e.target.value || undefined })}
        />
        <Link
          className="rounded-md border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] px-3 py-1"
          to="/repos/imports"
        >
          导入仓库
        </Link>
        <Button onClick={() => setCreating(true)}>
          <PlusIcon size={14} />
          新建仓库
        </Button>
      </header>
      <div className="repo-bar">
        {filters.map(([key, label]) => (
          <Button
            key={key}
            size="sm"
            className="rounded-full"
            variant={filter === key ? 'secondary' : 'ghost'}
            aria-pressed={filter === key}
            onClick={() => update({ filter: key })}
          >
            {label}
          </Button>
        ))}
        <PopoverSelect
          className="ml-auto"
          compact
          align="right"
          ariaLabel="仓库排序"
          options={[
            { id: 'updated', label: '最近更新' },
            { id: 'name', label: '名称' },
          ]}
          value={sort}
          onChange={(sort) => update({ sort })}
        />
      </div>
      <div className="repo-split [--repo-aside:280px]">
        <div className="repo-stack">
          {query.isPending || query.isError ? (
            <Pending error={query.error} />
          ) : !rows.length ? (
            <div className="repo-card py-10 text-center">
              {filter === 'trash'
                ? '回收站为空'
                : repos.length
                  ? '未找到匹配的仓库'
                  : '还没有仓库，请新建或导入仓库。'}
            </div>
          ) : (
            rows.slice(0, limit).map((r) => <RepoRow key={r.id} repo={r} all={repos} />)
          )}
          {rows.length > limit && (
            <Button variant="secondary" onClick={() => setLimit(limit + 12)}>
              加载更多
            </Button>
          )}
        </div>
        <Pulse workspaceId={workspace.id} repos={repos} />
      </div>
      {creating && (
        <CreateRepoDialog workspaceId={workspace.id} onClose={() => setCreating(false)} />
      )}
    </div>
  );
}
