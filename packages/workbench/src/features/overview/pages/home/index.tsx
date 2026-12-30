import { ActivityBarChart } from '../../../../shared/components/charts/activity-bar-chart';
import { ClockIcon, PlusIcon, SparkIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { CardGridSkeleton } from '../../../../shared/components/ui/skeleton';
import {
  EmptyState,
  SectionHeader,
  SurfaceCard,
} from '../../../../shared/components/ui/surface-card';
import { healthTone } from '../../model/status';
import { ProjectMatrixSection } from './sections/project-matrix-section';
import { useHomePage } from './use-home-page';

/** Clean overview displaying exclusively real persisted workspace data. */
export function OverviewHomePage() {
  const {
    dashboard,
    health,
    stageFilter,
    setStageFilter,
    filteredProjects,
    openTask,
    openProject,
    openTimelineDay,
    openIdeas,
    openNewProject,
    openModels,
  } = useHomePage();

  const data = dashboard.data;
  const allProjects = data?.projects ?? [];
  const activeTasks = data?.activeTasks ?? [];
  const failedTasks = data?.pausedTasks ?? [];
  const apiTone = healthTone(health.data?.status);

  const metrics = [
    { label: '工作区项目', value: allProjects.length },
    { label: '想法池记录', value: data?.ideaCount ?? 0 },
    { label: '进行中后台任务', value: activeTasks.length },
    { label: '累计后台任务', value: data?.allTasksCount ?? 0 },
  ];

  return (
    <PageShell
      title="概览"
      actions={
        <div className="flex flex-wrap items-center gap-2">
          <Badge tone={apiTone}>
            <SparkIcon size={11} />
            {health.isPending
              ? '检测服务…'
              : health.data
                ? `服务正常 · ${health.data.version}`
                : '服务离线'}
          </Badge>
          <Button variant="secondary" size="sm" onClick={openIdeas}>
            想法池
          </Button>
          <Button variant="primary" size="sm" onClick={openNewProject}>
            <PlusIcon size={13} />
            新建项目
          </Button>
        </div>
      }
    >
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {metrics.map((metric) => (
          <SurfaceCard key={metric.label} className="space-y-1">
            <p className="text-[11.5px] text-[var(--sm-text-muted)]">{metric.label}</p>
            <p className="sm-mono text-[20px] font-semibold text-[var(--sm-text)]">
              {metric.value}
            </p>
          </SurfaceCard>
        ))}
      </div>

      <SurfaceCard className="space-y-3">
        <SectionHeader
          title="近 7 日操作活动"
          subtitle="点击日期柱可跳转操作时间线查看当日记录"
          action={
            <Button variant="secondary" size="sm" onClick={openModels}>
              模型管理
            </Button>
          }
        />
        <ActivityBarChart data={data?.dailyActivity ?? []} onSelectDay={openTimelineDay} />
      </SurfaceCard>

      {dashboard.isLoading ? (
        <CardGridSkeleton count={2} />
      ) : allProjects.length === 0 ? (
        <SurfaceCard>
          <EmptyState
            title="还没有项目"
            description="点击右上角「新建项目」，或者先到「想法池」记录灵感、完成调研后一键立项。"
          />
        </SurfaceCard>
      ) : (
        <ProjectMatrixSection
          projects={filteredProjects}
          totalCount={allProjects.length}
          activeCount={allProjects.filter((p) => p.stageGroup === 'active').length}
          liveCount={allProjects.filter((p) => p.stageGroup === 'live').length}
          stageFilter={stageFilter}
          onStageFilterChange={setStageFilter}
          onSelectProject={openProject}
        />
      )}

      <SurfaceCard className="space-y-3">
        <SectionHeader
          title="后台任务动态"
          badge={
            <Badge tone={failedTasks.length > 0 ? 'warn' : 'neutral'}>
              {activeTasks.length} 运行中 · {failedTasks.length} 失败
            </Badge>
          }
          action={
            <Button variant="secondary" size="sm" onClick={() => openTask()}>
              查看全部任务
            </Button>
          }
        />
        {activeTasks.length === 0 && failedTasks.length === 0 ? (
          <p className="py-4 text-center text-[12px] text-[var(--sm-text-muted)]">
            当前没有进行中或失败的后台任务。
          </p>
        ) : (
          <div className="divide-y divide-[var(--sm-hairline)]">
            {[...failedTasks, ...activeTasks].map((task) => (
              <button
                key={task.id}
                type="button"
                onClick={() => openTask(task.id)}
                className="flex min-h-[42px] w-full cursor-pointer items-center justify-between gap-3 py-2 text-left hover:bg-[var(--sm-bg-hover)]"
              >
                <div className="flex min-w-0 items-center gap-2">
                  <ClockIcon size={14} className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
                  <div className="min-w-0">
                    <p className="truncate text-[12.5px] font-medium text-[var(--sm-text)]">
                      {task.title}
                    </p>
                    <p className="truncate text-[11px] text-[var(--sm-text-muted)]">
                      {task.updatedAt}
                    </p>
                  </div>
                </div>
                <Badge tone={task.status === 'paused_error' ? 'warn' : 'accent'}>
                  {task.statusLabel}
                </Badge>
              </button>
            ))}
          </div>
        )}
      </SurfaceCard>
    </PageShell>
  );
}
