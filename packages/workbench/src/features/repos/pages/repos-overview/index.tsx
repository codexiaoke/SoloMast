import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { PlusIcon, SearchIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { EmptyState, SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { useRepositories } from '../../api/workspace';
import { Pending } from '../../components/common';
import type { OverviewSearch } from '../../navigation';
import { CreateRepoDialog } from './create-repo-dialog';
import { Pulse } from './pulse';
import { RepoRow } from './repo-row';

type FilterKey = NonNullable<OverviewSearch['filter']>;

export function ReposOverviewPage({ search }: { search: OverviewSearch }) {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const [creating, setCreating] = useState(false);
  const [limit, setLimit] = useState(16);
  const { filter = 'all', q = '', sort = 'updated' } = search;
  const query = useRepositories(workspace.id, filter === 'trash', true);
  const repos = query.data ?? [];
  const active = repos.filter((r) => !r.deletedAt);
  const rows = repos.filter((r) => {
    if (filter === 'trash' ? !r.deletedAt : !!r.deletedAt) return false;
    if (filter === 'archived' && !r.archivedAt) return false;
    if ((filter === 'private' || filter === 'public') && filter !== r.visibility) return false;
    return `${r.name} ${r.description}`.toLowerCase().includes(q.trim().toLowerCase());
  });
  if (sort === 'name') rows.sort((a, b) => a.name.localeCompare(b.name));

  function update(next: OverviewSearch) {
    setLimit(16);
    void navigate({ to: '/repos', search: { ...search, ...next }, replace: true });
  }

  return (
    <PageShell
      title="代码仓库"
      maxWidthClass="max-w-[1440px]"
      actions={
        <>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => void navigate({ to: '/repos/imports' })}
          >
            导入仓库
          </Button>
          <Button variant="primary" size="sm" onClick={() => setCreating(true)}>
            <PlusIcon size={13} />
            新建仓库
          </Button>
        </>
      }
    >
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <SegmentedControl<FilterKey>
          ariaLabel="按可见性与状态筛选仓库"
          value={filter}
          onChange={(next) => update({ filter: next })}
          options={[
            { id: 'all', label: '全部', count: active.length },
            {
              id: 'private',
              label: '私有',
              count: active.filter((r) => r.visibility === 'private').length,
            },
            {
              id: 'public',
              label: '公开',
              count: active.filter((r) => r.visibility === 'public').length,
            },
            {
              id: 'archived',
              label: '归档',
              count: active.filter((r) => !!r.archivedAt).length,
            },
            { id: 'trash', label: '回收站' },
          ]}
        />
        <div className="flex flex-1 items-center justify-end gap-2 sm:flex-initial">
          <div className="repo-search-shell w-full sm:w-64">
            <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
            <input
              type="search"
              aria-label="搜索仓库"
              placeholder="搜索名称或描述…"
              value={q}
              onChange={(e) => update({ q: e.target.value || undefined })}
            />
          </div>
          <PopoverSelect
            compact
            align="right"
            ariaLabel="仓库排序"
            options={[
              { id: 'updated', label: '最近更新' },
              { id: 'name', label: '名称' },
            ]}
            value={sort}
            onChange={(next) => update({ sort: next })}
          />
        </div>
      </div>

      <div className="repo-split [--repo-aside:284px]">
        <div className="repo-stack">
          {query.isPending || query.isError ? (
            <Pending error={query.error} />
          ) : !rows.length ? (
            <EmptyState
              title={
                filter === 'trash'
                  ? '回收站为空'
                  : repos.length
                    ? '未找到匹配的仓库'
                    : '当前工作区还没有代码仓库'
              }
              description={
                filter === 'trash'
                  ? '软删除的仓库会保留在这里，可随时恢复。'
                  : '点击右上角「新建仓库」或「导入仓库」开始托管代码。'
              }
            />
          ) : (
            <div className="repo-list">
              {rows.slice(0, limit).map((r) => (
                <RepoRow key={r.id} repo={r} all={repos} />
              ))}
            </div>
          )}
          {rows.length > limit && (
            <Button variant="secondary" size="sm" onClick={() => setLimit(limit + 16)}>
              加载更多（剩余 {rows.length - limit} 个）
            </Button>
          )}
        </div>
        <Pulse workspaceId={workspace.id} repos={repos} />
      </div>
      {creating && (
        <CreateRepoDialog workspaceId={workspace.id} onClose={() => setCreating(false)} />
      )}
    </PageShell>
  );
}
