import type { ProjectIteration, ProjectMilestone } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { CheckIcon, FlagIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { getTodayIsoDate } from '../../../../../shared/components/ui/date-picker-calendar';
import { cn } from '../../../../../shared/lib/cn';
import { milestoneOrder, planStates } from '../project-plan';

interface Props {
  projectId: string;
  milestones: ProjectMilestone[];
  iterations?: ProjectIteration[];
  compact?: boolean;
}

export function MilestoneTimeline({ projectId, milestones, iterations, compact }: Props) {
  const today = getTodayIsoDate();
  const titles = new Map(iterations?.map((i) => [i.id, i.title]));
  return (
    <ol className="text-[13px]">
      {milestoneOrder(milestones, today).map(({ item, overdue }) => {
        const state = planStates[item.status];
        const reached = item.status === 'reached';
        const title = titles.get(item.iterationId);
        return (
          <li
            key={item.id}
            id={iterations ? item.id : undefined}
            className="group relative flex scroll-mt-5 gap-3 pb-5 last:pb-0 target:bg-[var(--sm-bg-selected)]"
          >
            <span
              aria-hidden="true"
              className="absolute bottom-0 left-[10px] top-4 w-px bg-[var(--sm-hairline-strong)] group-last:hidden"
            />
            <span
              className={cn(
                'relative flex size-[21px] shrink-0 items-center justify-center rounded-full border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)]',
                reached &&
                  'border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]',
                item.status === 'active' &&
                  'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]',
              )}
            >
              {reached ? <CheckIcon size={13} /> : <FlagIcon size={12} />}
            </span>
            <div className="min-w-0 flex-1 space-y-1.5 [overflow-wrap:anywhere]">
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
                <span
                  className={cn(
                    'font-medium',
                    item.status === 'canceled' && 'text-[var(--sm-text-muted)] line-through',
                  )}
                >
                  {item.title}
                </span>
                <Badge tone={state.tone}>{state.label}</Badge>
                <span
                  className={cn(
                    'sm-mono ml-auto text-[11.5px] text-[var(--sm-text-muted)]',
                    overdue && 'text-[var(--sm-tint-coral-fg)]',
                  )}
                >
                  {overdue ? '已逾期 · ' : item.targetDate ? '目标 ' : ''}
                  {item.targetDate || '日期待定'}
                </span>
              </div>
              <div className="flex flex-wrap gap-x-3 gap-y-1 text-[12px] text-[var(--sm-text-muted)]">
                {iterations &&
                  (title ? (
                    <Link
                      to="/projects/$projectId/iterations"
                      params={{ projectId }}
                      search={{ iteration: item.iterationId }}
                      className="hover:text-[var(--sm-tint-indigo-fg)] hover:underline"
                    >
                      {title}
                    </Link>
                  ) : (
                    <span>项目里程碑</span>
                  ))}
                {item.reachedOn && <span>{item.reachedOn} 达成</span>}
                {!compact && <span>{item.agentName} 记录</span>}
              </div>
              {!compact && item.result && (
                <p className="whitespace-pre-wrap leading-relaxed">{item.result}</p>
              )}
            </div>
          </li>
        );
      })}
    </ol>
  );
}
