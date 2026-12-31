import { useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../shared/components/ui/surface-card';
import { workspaceScope } from '../../api/reader';
import { useRepoPulls, useRepositories } from '../../api/workspace';
import { Pending } from '../../components/common';
import { type Filter, matchesPull, PullFilters, PullRow } from '../../components/pull-request-list';

export function ReposPullsPage() {
  const { workspace } = useWorkspace();
  const list = useRepositories(workspace.id);
  const [state, set] = useState<Filter>('open');
  const [q, search] = useState('');
  const [repoId, select] = useState('');
  const repos = list.data?.filter((r) => r.state === 'ready') ?? [];
  const result = useRepoPulls(
    repos.filter((r) => !repoId || r.id === repoId),
    state === 'all' ? undefined : state,
  );
  const rows = result.rows.filter(({ pull }) => matchesPull(pull, q));
  return (
    <PageShell
      title={`合并请求 · ${rows.length}`}
      maxWidthClass="max-w-[1440px]"
      actions={
        <PopoverSelect
          compact
          align="right"
          ariaLabel="筛选仓库"
          value={repoId}
          onChange={select}
          options={[
            { id: '', label: '全部仓库' },
            ...repos.map((r) => ({ id: r.id, label: r.name })),
          ]}
        />
      }
    >
      <PullFilters {...{ state, set, q, search }} />
      {!list.data ? (
        <Pending error={list.error} />
      ) : (
        <>
          {result.loading && <p className="repo-sub">正在汇总各仓库…</p>}
          {result.failed && <p className="repo-sub">部分仓库暂时无法读取。</p>}
          {!rows.length && !result.loading && !result.failed ? (
            <EmptyState title="暂无匹配的合并请求" description="当前筛选条件下没有合并请求。" />
          ) : (
            rows.length > 0 && (
              <div className="repo-list">
                {rows.map(({ pull, repo }) => (
                  <PullRow
                    key={`${repo.id}:${pull.number}`}
                    pull={pull}
                    scope={workspaceScope(repo)}
                    name={repo.name}
                    repos={repos}
                  />
                ))}
              </div>
            )
          )}
        </>
      )}
    </PageShell>
  );
}
