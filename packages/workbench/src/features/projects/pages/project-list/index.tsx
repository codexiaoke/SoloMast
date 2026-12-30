import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useMemo, useState } from 'react';

import { type ProjectRecord, readWorkbenchDataset } from '../../../../core/workbench-store';
import { useWorkspace } from '../../../../core/workspace-context';
import { PlusIcon, SearchIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { projectKeys } from '../../api/query-keys';
import { ProjectCardGrid } from './sections/project-card-grid';

/** Directory page listing all workspace projects with stage filtering, search, and quick import. */
export function ProjectListPage() {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const [stage, setStage] = useState<'all' | 'active' | 'live'>('all');
  const [query, setQuery] = useState('');

  const listQuery = useQuery<ProjectRecord[]>({
    queryKey: [...projectKeys.all(workspace.id), 'list'] as const,
    queryFn: async () => readWorkbenchDataset().projects,
  });

  const projects = listQuery.data ?? [];
  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return projects.filter((p) => {
      if (stage !== 'all' && p.stageGroup !== stage) return false;
      if (!q) return true;
      return `${p.name} ${p.goal} ${p.branch} ${p.hostSummary}`.toLowerCase().includes(q);
    });
  }, [projects, query, stage]);

  return (
    <PageShell
      eyebrow="产品与交付生命周期"
      title="全部项目"
      description="按交付阶段检索所有自研与接回的老项目，点击卡片即可进入接手摘要、任务与部署环境。"
      actions={
        <>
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
            接入已有项目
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
              label: '线上稳定',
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
            placeholder="搜索项目名、分支或目标…"
            aria-label="筛选全部项目"
            className="sm-bare-input min-h-[26px] w-full border-0 bg-transparent text-[12px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
        </div>
      </div>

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
    </PageShell>
  );
}
