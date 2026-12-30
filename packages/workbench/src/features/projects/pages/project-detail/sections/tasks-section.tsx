import type { ExternalAgent, Project } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useWorkspace } from '../../../../../core/workspace-context';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Button } from '../../../../../shared/components/ui/button';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { EmptyState, SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { WorkItemDetail } from '../dialogs/work-item-detail';
import { useProjectItems } from '../use-project-items';
import { treeView } from '../work-item-tree';
import type { ItemFilters } from '../work-items';
import { WorkItemFilters } from './work-item-filters';
import { WorkItemViews } from './work-item-views';

const initialFilters: ItemFilters = { kind: 'all', search: '', priority: 'all', sort: 'recent' };

interface TasksSectionProps {
  project: Project;
  agents: ExternalAgent[];
  selectedId?: string;
}

export function TasksSection(props: TasksSectionProps) {
  const { user } = useWorkspace();
  if (!user) return null;
  return <ProjectItems key={user.id} {...props} userId={user.id} />;
}

function ProjectItems({
  project,
  agents,
  userId,
  selectedId,
}: TasksSectionProps & { userId: string }) {
  const [filters, updateFilters] = useState(initialFilters);
  const [collapsed, setCollapsed] = useState(new Set<string>());
  const [view, setView] = useState<'list' | 'board'>('list');
  const navigate = useNavigate();
  function openItem(item?: string) {
    void navigate({
      to: '/projects/$projectId/work-items',
      params: { projectId: project.id },
      search: { item },
      replace: !item,
    });
  }
  const { tree, query } = useProjectItems(project, userId, filters.sort);
  const rows = tree.nodes;
  const active = tree.byId.get(selectedId ?? '');
  const visible = treeView(tree, filters, collapsed);
  function setFilters(next: ItemFilters) {
    updateFilters(next);
    setCollapsed(new Set());
  }
  return (
    <PageShell
      title="工作项"
      maxWidthClass="max-w-none"
      actions={
        <SegmentedControl
          ariaLabel="工作项视图"
          value={view}
          options={[
            { id: 'list', label: '列表' },
            { id: 'board', label: '看板' },
          ]}
          onChange={setView}
        />
      }
    >
      <WorkItemFilters
        rows={rows}
        filters={filters}
        onChange={setFilters}
        canCollapse={view === 'list' && visible.branches.size > 0}
        hasCollapsed={collapsed.size > 0}
        onToggle={() => setCollapsed(collapsed.size ? new Set() : visible.branches)}
      />
      {query.isLoading ? (
        <ListRowsSkeleton rows={5} />
      ) : query.isError ? (
        <EmptyState
          title="工作项加载失败"
          description="请检查网络或项目访问权限。"
          action={<Button onClick={() => void query.refetch()}>重试</Button>}
        />
      ) : !visible.matches.size ? (
        <EmptyState
          title={rows.length ? '没有匹配的工作项' : '还没有工作项'}
          description={
            rows.length
              ? '试试其他关键词或筛选条件。'
              : 'Agent 在这个项目中创建的工作项会显示在这里。'
          }
          action={
            rows.length ? (
              <Button variant="secondary" onClick={() => setFilters(initialFilters)}>
                清除筛选
              </Button>
            ) : undefined
          }
        />
      ) : (
        <WorkItemViews
          visible={visible}
          collapsed={collapsed}
          onToggle={(id) => {
            const next = new Set(collapsed);
            if (!next.delete(id)) next.add(id);
            setCollapsed(next);
          }}
          agents={agents}
          view={view}
          onOpen={openItem}
        />
      )}
      {active && (
        <WorkItemDetail
          key={active.item.id}
          row={active}
          agents={agents}
          onOpen={openItem}
          onClose={() => openItem()}
        />
      )}
    </PageShell>
  );
}
