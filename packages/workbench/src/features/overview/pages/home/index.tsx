import { ActivityBarChart } from '../../../../shared/components/charts/activity-bar-chart';
import { AlertIcon, ClockIcon, PlusIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { StatusDot } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { CardGridSkeleton } from '../../../../shared/components/ui/skeleton';
import { EmptyState, SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { healthTone } from '../../model/status';
import { ProjectMatrixSection } from './sections/project-matrix-section';
import { useHomePage } from './use-home-page';

/** Focused workspace overview: active alerts first, projects front-and-center, activity secondary below. */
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
  } = useHomePage();

  const data = dashboard.data;
  const allProjects = data?.projects ?? [];
  const activeTasks = data?.activeTasks ?? [];
  const failedTasks = data?.pausedTasks ?? [];
  const attentionTasks = [...failedTasks, ...activeTasks];
  const apiTone = healthTone(health.data?.status);

  return (
    <PageShell
      title="概览"
      actions={
        <div className="flex items-center gap-2">
          <span className="hidden items-center gap-1.5 pr-1 text-[12px] text-[var(--sm-text-muted)] sm:inline-flex">
            <StatusDot tone={apiTone} pulse={health.data?.status === 'ok'} />
            {health.isPending ? '检测中' : health.data ? '服务正常' : '服务离线'}
          </span>
          <Button variant="secondary" size="sm" onClick={openIdeas}>
            想法池 ({data?.ideaCount ?? 0})
          </Button>
          <Button variant="primary" size="sm" onClick={openNewProject}>
            <PlusIcon size={13} />
            新建项目
          </Button>
        </div>
      }
    >
      {attentionTasks.length > 0 ? (
        <div className="rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] px-4 py-3">
          <div className="flex items-center justify-between gap-2 pb-2">
            <span className="text-[12px] font-semibold text-[var(--sm-text)]">需要关注的任务</span>
            <button
              type="button"
              onClick={() => openTask()}
              className="cursor-pointer text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
            >
              查看全部 ({data?.allTasksCount ?? 0})
            </button>
          </div>
          <div className="divide-y divide-[var(--sm-hairline)]">
            {attentionTasks.slice(0, 3).map((task) => {
              const isFailed = task.status === 'paused_error';
              return (
                <button
                  key={task.id}
                  type="button"
                  onClick={() => openTask(task.id)}
                  className="flex w-full cursor-pointer items-center justify-between gap-3 py-2 text-left transition-colors hover:text-[var(--sm-text)]"
                >
                  <span className="flex min-w-0 items-center gap-2">
                    {isFailed ? (
                      <AlertIcon size={14} className="shrink-0 text-[var(--sm-tint-amber-fg)]" />
                    ) : (
                      <ClockIcon size={14} className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
                    )}
                    <span className="truncate text-[13px] font-medium text-[var(--sm-text)]">
                      {task.title}
                    </span>
                  </span>
                  <span className="shrink-0 text-[11.5px] text-[var(--sm-text-muted)]">
                    {task.statusLabel} · {task.updatedAt}
                  </span>
                </button>
              );
            })}
          </div>
        </div>
      ) : null}

      {dashboard.isLoading ? (
        <CardGridSkeleton count={3} />
      ) : allProjects.length === 0 ? (
        <SurfaceCard>
          <EmptyState
            title="还没有项目"
            description="点击右上角「新建项目」，或在想法池中将成熟的想法转为正式项目。"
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

      <section className="space-y-2.5 pt-2">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <div className="flex items-baseline gap-2.5">
            <h2 className="text-[13.5px] font-semibold text-[var(--sm-text)]">近 7 日活动</h2>
            <span className="text-[11.5px] text-[var(--sm-text-muted)]">
              项目 {allProjects.length} · 想法 {data?.ideaCount ?? 0} · 后台任务{' '}
              {data?.allTasksCount ?? 0}
            </span>
          </div>
          <span className="text-[11.5px] text-[var(--sm-text-muted)]">点击日期可看当日记录</span>
        </div>
        <ActivityBarChart data={data?.dailyActivity ?? []} onSelectDay={openTimelineDay} />
      </section>
    </PageShell>
  );
}
