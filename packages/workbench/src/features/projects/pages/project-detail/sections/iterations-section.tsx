import type { ProjectPlan } from '@solomast/api-client';
import { Link, useNavigate } from '@tanstack/react-router';
import { useEffect } from 'react';
import { milestoneProgress, useProjectPlan } from '../../../../../core/project-plan';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { StatusDot } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { EmptyState, SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';
import { iterationGroups, type PlanSearch, planStates } from '../project-plan';
import { IterationDetail } from './iteration-detail';
import { IterationReleases } from './iteration-releases';
import { MilestoneTimeline } from './milestone-timeline';

interface Props {
  projectId: string;
  search: PlanSearch;
}

export function IterationsSection({ projectId, search }: Props) {
  const { data, isError, refetch } = useProjectPlan(projectId);
  const navigate = useNavigate();
  const empty = data && !data.iterations.length && !data.milestones.length;
  const view = search.plan ?? 'iterations';
  const first = data?.iterations[0]?.id;
  // Keep the visible iteration stable when a parallel Agent adds a more urgent one.
  useEffect(() => {
    if (first && !search.iteration && !search.plan) {
      void navigate({
        to: '/projects/$projectId/iterations',
        params: { projectId },
        search: { iteration: first },
        replace: true,
      });
    }
  }, [first, search.iteration, search.plan, projectId, navigate]);

  return (
    <PageShell
      title="迭代与里程碑"
      actions={
        data && !empty ? (
          <SegmentedControl
            ariaLabel="迭代视图"
            value={view}
            options={[
              { id: 'iterations', label: '迭代', count: data.iterations.length },
              { id: 'milestones', label: '里程碑', count: data.milestones.length },
              {
                id: 'releases',
                label: '发布记录',
                count: data.iterations.reduce((sum, i) => sum + i.releases.length, 0),
              },
            ]}
            onChange={(plan) =>
              void navigate({
                to: '/projects/$projectId/iterations',
                params: { projectId },
                search: {
                  plan: plan === 'iterations' ? undefined : plan,
                  iteration: search.iteration,
                },
              })
            }
          />
        ) : null
      }
    >
      {isError ? (
        <EmptyState
          title="无法读取迭代计划"
          description="请检查网络和项目访问权限。"
          action={<Button onClick={() => void refetch()}>重试</Button>}
        />
      ) : !data ? (
        <ListRowsSkeleton rows={6} />
      ) : empty ? (
        <EmptyState
          title="暂无迭代与里程碑"
          description="Agent 记录计划后，这里会显示迭代进度、关键节点和发布记录。"
        />
      ) : (
        <PlanContent projectId={projectId} search={search} data={data} />
      )}
    </PageShell>
  );
}

function PlanContent({ projectId, search, data }: Props & { data: ProjectPlan }) {
  const { iterations, milestones } = data;
  if (search.plan === 'milestones') {
    const { done, total } = milestoneProgress(milestones);
    return milestones.length ? (
      <section className="mx-auto w-full max-w-[880px] space-y-5 py-2">
        <header className="flex items-center justify-between">
          <h2 className="text-[15px] font-semibold">里程碑时间线</h2>
          {total > 0 && (
            <div className="flex items-center gap-2 text-xs text-[var(--sm-text-muted)]">
              <span>
                {done} / {total} 已达成
              </span>
              {milestones.length > total && <span>{milestones.length - total} 已取消</span>}
            </div>
          )}
        </header>
        <MilestoneTimeline projectId={projectId} iterations={iterations} milestones={milestones} />
      </section>
    ) : (
      <EmptyState title="暂无里程碑" description="项目和迭代的关键节点会按目标日期排列。" />
    );
  }
  if (search.plan === 'releases') {
    return iterations.some((i) => i.releases.length) ? (
      <section className="mx-auto w-full max-w-[880px] py-2">
        <IterationReleases projectId={projectId} iterations={iterations} showSource />
      </section>
    ) : (
      <EmptyState
        title="暂无发布记录"
        description="Agent 记录实际发布后，可以在这里查看版本、渠道和交付内容。"
      />
    );
  }
  const selected = iterations.find((i) => i.id === search.iteration) ?? iterations[0];
  if (!selected)
    return <EmptyState title="暂无迭代" description="已有的项目节点可在里程碑中查看。" />;
  return (
    <div className="grid min-w-0 gap-6 md:grid-cols-[208px_minmax(0,1fr)] lg:grid-cols-[240px_minmax(0,1fr)] lg:gap-8">
      <nav
        aria-label="迭代列表"
        className="flex min-w-0 gap-4 overflow-x-auto border-b border-[var(--sm-hairline)] pb-3 md:sticky md:top-3 md:block md:max-h-[calc(100dvh-132px)] md:space-y-5 md:self-start md:overflow-y-auto md:border-r md:border-b-0 md:pr-4"
      >
        {iterationGroups(iterations).map((group) => (
          <section key={group.status} className="shrink-0">
            <h2 className="mb-1.5 flex items-center gap-2 px-2 text-[12px] font-medium text-[var(--sm-text-muted)]">
              <StatusDot tone={planStates[group.status].tone} />
              {planStates[group.status].label}
              <span className="sm-mono">{group.items.length}</span>
            </h2>
            <div className="flex gap-1 md:flex-col">
              {group.items.map((item) => (
                <Link
                  key={item.id}
                  to="/projects/$projectId/iterations"
                  params={{ projectId }}
                  search={{ iteration: item.id }}
                  aria-current={selected.id === item.id ? 'page' : undefined}
                  className={cn(
                    'block max-w-[210px] rounded-md px-2.5 py-2 text-[13px] hover:bg-[var(--sm-bg-hover)] md:max-w-full',
                    selected.id === item.id &&
                      'bg-[var(--sm-bg-selected)] text-[var(--sm-tint-indigo-fg)]',
                  )}
                >
                  <span className="flex items-center gap-2">
                    <span className="truncate font-medium" title={item.title}>
                      {item.title}
                    </span>
                    {item.blocker && (
                      <span className="shrink-0 text-[11px] text-[var(--sm-tint-amber-fg)]">
                        阻塞
                      </span>
                    )}
                  </span>
                  <span className="mt-1 block text-[11px] text-[var(--sm-text-muted)]">
                    {item.targetDate || '日期待定'} · {item.workItemIds.length} 个工作项
                  </span>
                </Link>
              ))}
            </div>
          </section>
        ))}
      </nav>
      <IterationDetail
        key={selected.id}
        projectId={projectId}
        row={selected}
        milestones={milestones.filter((m) => m.iterationId === selected.id)}
      />
    </div>
  );
}
