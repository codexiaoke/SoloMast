import { useNavigate } from '@tanstack/react-router';
import { useMemo, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { PlusIcon, SearchIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { EmptyState, SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { useProjectsList } from '../../api/use-project-detail';
import { ProjectCardGrid } from './sections/project-card-grid';

/** Directory page listing real PostgreSQL workspace projects with stage filtering and search. */
export function ProjectListPage() {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const [stage, setStage] = useState<'all' | 'active' | 'live'>('all');
  const [query, setQuery] = useState('');

  const listQuery = useProjectsList(workspace.id);
  const projects = listQuery.data ?? [];

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return projects.filter((p) => {
      if (stage !== 'all' && p.stageGroup !== stage) return false;
      if (!q) return true;
      return `${p.name} ${p.goal} ${p.hostSummary}`.toLowerCase().includes(q);
    });
  }, [projects, query, stage]);

  return (
    <PageShell
      eyebrow="产品与交付生命周期"
      title="全部项目"
      description="从 PostgreSQL 实时读取当前工作区项目；支持从想法池一键幂等立项或手动新建项目。"
      actions={
        <>
          <Badge tone="ok">{projects.length} 个真实项目</Badge>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => void navigate({ to: '/ideas', search: {} })}
          >
            打开想法池
          </Button>
          <Button
            variant="primary"
            size="sm"
            onClick={() => void navigate({ to: '/projects/import' })}
          >
            <PlusIcon size={13} />
            新建 / 接入项目
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <SegmentedControl
          ariaLabel="按交付阶段筛选全部项目"
          value={stage}
          onChange={setStage}
          options={[
            { id: 'all', label: '全部', count: projects.length },
            {
              id: 'active',
              label: '推进中',
              count: projects.filter((p) => p.stageGroup === 'active').length,
            },
            {
              id: 'live',
              label: '已上线 / 归档',
              count: projects.filter((p) => p.stageGroup === 'live').length,
            },
          ]}
        />
        <div className="sm-input-shell flex w-full items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 sm:w-64">
          <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="搜索项目名、Slug 或目标…"
            aria-label="筛选全部项目"
            className="sm-bare-input min-h-[26px] w-full border-0 bg-transparent text-[12px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
        </div>
      </div>

      {listQuery.isLoading ? (
        <p className="py-8 text-center text-[12px] text-[var(--sm-text-muted)]">
          正在加载工作区项目列表…
        </p>
      ) : filtered.length === 0 ? (
        <EmptyState
          title={projects.length === 0 ? '当前工作区还没有项目' : '没有匹配筛选条件的项目'}
          description="点击右上角「新建 / 接入项目」直接登记，或在「想法池」把验证过的想法一键转为项目。"
        />
      ) : (
        <ProjectCardGrid
          projects={filtered}
          onSelectProject={(projectId) =>
            void navigate({
              to: '/projects/$projectId',
              params: { projectId },
              search: { tab: 'handover' },
            })
          }
        />
      )}
    </PageShell>
  );
}
