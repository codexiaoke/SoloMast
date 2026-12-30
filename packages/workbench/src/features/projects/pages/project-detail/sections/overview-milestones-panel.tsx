import { Link } from '@tanstack/react-router';
import { milestoneProgress, useProjectPlan } from '../../../../../core/project-plan';
import { planStates } from '../project-plan';
import { MilestoneTimeline } from './milestone-timeline';

interface Props {
  projectId: string;
  iterationsEnabled: boolean;
}

export function OverviewMilestonesPanel({ projectId, iterationsEnabled }: Props) {
  const { data, isError } = useProjectPlan(projectId);
  const milestones = data?.milestones ?? [];
  const active = data?.iterations.filter((i) => i.status === 'active') ?? [];
  const { done, total } = milestoneProgress(milestones);
  const next = milestones.filter((m) => m.status === 'planned' || m.status === 'active');
  const visible = next.length
    ? next.slice(0, 4)
    : milestones
        .filter((m) => m.status === 'reached')
        .sort((a, b) => b.reachedOn.localeCompare(a.reachedOn))
        .slice(0, 3);
  return (
    <section className="space-y-4 border-t border-[var(--sm-hairline)] pt-4">
      <header className="flex flex-wrap items-center gap-2">
        <h2 className="text-[14px] font-semibold">迭代与里程碑</h2>
        {total > 0 && (
          <span className="text-xs text-[var(--sm-text-muted)]">
            {done} / {total} 已达成
          </span>
        )}
        {iterationsEnabled && (
          <Link
            to="/projects/$projectId/iterations"
            params={{ projectId }}
            search={{ plan: milestones.length ? 'milestones' : undefined }}
            className="ml-auto text-xs text-[var(--sm-text-muted)] hover:underline"
          >
            查看全部
          </Link>
        )}
      </header>
      {!data ? (
        <p className="text-[13px] text-[var(--sm-text-muted)]">
          {isError ? '计划加载失败' : '正在读取…'}
        </p>
      ) : null}
      {data && !active.length && !visible.length && (
        <p className="text-[13px] text-[var(--sm-text-muted)]">暂无进行中的迭代或里程碑</p>
      )}
      {active.map((row) => (
        <div
          key={row.id}
          className="flex flex-wrap items-center gap-2 text-[13px] [overflow-wrap:anywhere]"
        >
          <span className="text-xs text-[var(--sm-tint-indigo-fg)]">
            {planStates[row.status].label}
          </span>
          {iterationsEnabled ? (
            <Link
              to="/projects/$projectId/iterations"
              params={{ projectId }}
              search={{ iteration: row.id }}
              className="font-medium hover:underline"
            >
              {row.title}
            </Link>
          ) : (
            row.title
          )}
          {row.blocker && (
            <span className="text-xs text-[var(--sm-tint-amber-fg)]">阻塞 · {row.blocker}</span>
          )}
          <span className="sm-mono ml-auto text-xs text-[var(--sm-text-muted)]">
            {row.targetDate}
          </span>
        </div>
      ))}
      {visible.length > 0 && (
        <MilestoneTimeline
          compact
          projectId={projectId}
          milestones={visible}
          iterations={iterationsEnabled ? data?.iterations : undefined}
        />
      )}
    </section>
  );
}
