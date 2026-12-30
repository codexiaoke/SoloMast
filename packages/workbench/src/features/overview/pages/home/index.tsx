import { ActivityBarChart } from '../../../../shared/components/charts/activity-bar-chart';
import {
  AlertIcon,
  CheckCircleIcon,
  ClockIcon,
  PlusIcon,
} from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { StatusDot } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { CardGridSkeleton } from '../../../../shared/components/ui/skeleton';
import { EmptyState, SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { statuses } from '../../../../shared/components/ui/work-item-meta';
import { healthTone } from '../../model/status';
import { ProjectMatrixSection } from './sections/project-matrix-section';
import { useHomePage } from './use-home-page';

/** Focused workspace overview: today's tasks and active projects lead, activity chart secondary below. */
export function OverviewHomePage() {
  const {
    dashboard,
    health,
    stageFilter,
    setStageFilter,
    filteredProjects,
    projectNameMap,
    todayItems,
    handleToggleTodayItem,
    openItem,
    openTask,
    openProject,
    openTimelineDay,
    openMyWork,
    openIdeas,
    openNewProject,
  } = useHomePage();

  const data = dashboard.data;
  const allProjects = data?.projects ?? [];
  const attentionTasks = [...(data?.pausedTasks ?? []), ...(data?.activeTasks ?? [])];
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
        <div className="rounded-[var(--sm-radius-lg)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-4 py-2.5">
          {attentionTasks.slice(0, 2).map((task) => {
            const isFailed = task.status === 'paused_error';
            return (
              <button
                key={task.id}
                type="button"
                onClick={() => openTask(task.id)}
                className="flex w-full cursor-pointer items-center justify-between gap-3 py-1 text-left"
              >
                <span className="flex min-w-0 items-center gap-2 text-[12.5px] font-medium text-[var(--sm-tint-amber-fg)]">
                  {isFailed ? (
                    <AlertIcon size={14} className="shrink-0" />
                  ) : (
                    <ClockIcon size={14} className="shrink-0" />
                  )}
                  <span className="truncate">{task.title}</span>
                </span>
                <span className="shrink-0 text-[11.5px] text-[var(--sm-tint-amber-fg)] opacity-85">
                  {task.statusLabel}
                </span>
              </button>
            );
          })}
        </div>
      ) : null}

      {todayItems.length > 0 ? (
        <section className="space-y-2.5">
          <div className="flex items-center justify-between gap-2">
            <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">今日待办</h2>
            <button
              type="button"
              onClick={openMyWork}
              className="cursor-pointer text-[12px] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
            >
              全部日程 →
            </button>
          </div>
          <div className="divide-y divide-[var(--sm-hairline)] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-elevated)]">
            {todayItems.map((item) => (
              <div
                key={item.id}
                className="flex items-center justify-between gap-3 px-4 py-2.5 transition-colors hover:bg-[var(--sm-bg-hover)]"
              >
                <div className="flex min-w-0 items-center gap-2.5">
                  {item.projectId ? (
                    <button
                      type="button"
                      onClick={() => openItem(item.projectId ?? '', item.id)}
                      className="flex min-w-0 cursor-pointer items-center gap-2.5 text-left text-[13px] font-medium hover:underline"
                    >
                      <StatusDot
                        tone={
                          statuses.find((option) => option.id === item.status)?.tone ?? 'neutral'
                        }
                      />
                      <span className="truncate">{item.title}</span>
                    </button>
                  ) : (
                    <>
                      <button
                        type="button"
                        aria-label={`完成「${item.title}」`}
                        onClick={() => handleToggleTodayItem(item)}
                        className="inline-flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded-full border border-[var(--sm-hairline-strong)] text-transparent hover:border-[var(--sm-focus-ring)] hover:text-[var(--sm-tint-emerald-fg)]"
                      >
                        <CheckCircleIcon size={11} />
                      </button>
                      <span className="truncate text-[13px] font-medium text-[var(--sm-text)]">
                        {item.title}
                      </span>
                    </>
                  )}
                </div>
                <div className="flex shrink-0 items-center gap-2.5 text-[11.5px] text-[var(--sm-text-muted)]">
                  {item.projectId && projectNameMap.get(item.projectId) ? (
                    <button
                      type="button"
                      onClick={() => openProject(item.projectId ?? '')}
                      className="cursor-pointer hover:text-[var(--sm-text)] hover:underline"
                    >
                      {projectNameMap.get(item.projectId)}
                    </button>
                  ) : null}
                  {item.plannedDate ? (
                    <span className="sm-mono">{item.plannedDate.slice(5)}</span>
                  ) : null}
                </div>
              </div>
            ))}
          </div>
        </section>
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
