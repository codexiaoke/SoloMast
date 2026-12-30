import type { ProjectIteration, ProjectMilestone } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useWorkItems } from '../../../../../core/work-items-api';
import { useWorkspace } from '../../../../../core/workspace-context';
import { AlertIcon, CalendarIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { WorkItemMeta } from '../../../../../shared/components/ui/work-item-meta';
import { iterationDates, iterationTasks, planStates } from '../project-plan';
import { IterationReleases } from './iteration-releases';
import { MilestoneTimeline } from './milestone-timeline';

function IterationWork({ projectId, ids }: { projectId: string; ids: string[] }) {
  const { workspace } = useWorkspace();
  const query = useWorkItems(workspace.id, { projectId });
  if (!query.data)
    return (
      <p className="text-[13px]">{query.isError ? '关联工作项加载失败' : '正在读取工作项…'}</p>
    );
  const { items, missing, done, total, percent } = iterationTasks(ids, query.data);
  return (
    <section className="space-y-3">
      <header className="flex flex-wrap items-center gap-3">
        <h3 className="text-[14px] font-semibold">关联工作项</h3>
        {total > 0 && (
          <>
            <span className="text-xs text-[var(--sm-text-muted)]">
              {done} / {total} 已完成
            </span>
            {items.length > total && (
              <span className="text-xs text-[var(--sm-text-muted)]">
                {items.length - total} 已取消
              </span>
            )}
            <div className="ml-auto flex items-center gap-2">
              <span className="h-[5px] w-24 overflow-hidden rounded-full bg-[var(--sm-hairline-strong)]">
                <span
                  className="block h-full rounded-full bg-[var(--sm-tint-indigo-fg)]"
                  style={{ width: `${percent}%` }}
                />
              </span>
              <span className="sm-mono text-xs">{percent}%</span>
            </div>
          </>
        )}
      </header>
      <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
        {items.map((item) => (
          <Link
            key={item.id}
            to="/projects/$projectId/work-items"
            params={{ projectId }}
            search={{ item: item.id }}
            className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2.5 text-[13px] hover:text-[var(--sm-tint-indigo-fg)]"
          >
            <span className="min-w-0 flex-1 basis-48 [overflow-wrap:anywhere]">{item.title}</span>
            <WorkItemMeta item={item} />
          </Link>
        ))}
        {missing > 0 && (
          <p className="py-2 text-xs text-[var(--sm-text-muted)]">{missing} 项已不可用</p>
        )}
      </div>
    </section>
  );
}

export function IterationDetail({
  projectId,
  row,
  milestones,
}: {
  projectId: string;
  row: ProjectIteration;
  milestones: ProjectMilestone[];
}) {
  const state = planStates[row.status];
  return (
    <article className="min-w-0 space-y-6 pb-12 text-[13px] [overflow-wrap:anywhere]">
      <header className="space-y-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <h2 className="text-xl font-semibold tracking-tight">{row.title}</h2>
          <Badge tone={state.tone}>{state.label}</Badge>
        </div>
        {row.goal && <p className="whitespace-pre-wrap text-[14px] leading-relaxed">{row.goal}</p>}
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-[var(--sm-text-muted)]">
          <span className="inline-flex items-center gap-1.5">
            <CalendarIcon size={13} />
            {iterationDates(row)}
          </span>
          <span>
            {row.agentName} 更新于{' '}
            {new Date(row.updatedAt).toLocaleString('zh-CN', {
              dateStyle: 'medium',
              timeStyle: 'short',
            })}
          </span>
        </div>
      </header>
      {row.blocker && (
        <div className="flex items-start gap-2 rounded-md bg-[var(--sm-tint-amber-bg)] px-3 py-2.5 text-[var(--sm-tint-amber-fg)]">
          <span className="mt-0.5">
            <AlertIcon size={14} />
          </span>
          <span className="whitespace-pre-wrap">
            <strong>阻塞原因　</strong>
            {row.blocker}
          </span>
        </div>
      )}
      {row.workItemIds.length ? (
        <IterationWork projectId={projectId} ids={row.workItemIds} />
      ) : (
        <p className="text-[var(--sm-text-muted)]">尚未关联工作项</p>
      )}
      {milestones.length > 0 && (
        <section className="space-y-3">
          <h3 className="text-[14px] font-semibold">里程碑</h3>
          <MilestoneTimeline projectId={projectId} milestones={milestones} />
        </section>
      )}
      <dl className="space-y-3 border-t border-[var(--sm-hairline)] pt-4">
        {(
          [
            ['交付内容', row.delivery],
            ['验收结论', row.acceptance],
          ] as const
        ).map(([label, text]) => (
          <div key={label} className="grid grid-cols-[5rem_minmax(0,1fr)] gap-3 leading-relaxed">
            <dt className="font-medium">{label}</dt>
            <dd className={text ? 'whitespace-pre-wrap' : 'text-[var(--sm-text-muted)]'}>
              {text || '暂无记录'}
            </dd>
          </div>
        ))}
      </dl>
      {row.releases.length > 0 && (
        <section className="space-y-3 border-t border-[var(--sm-hairline)] pt-4">
          <h3 className="text-[14px] font-semibold">发布记录</h3>
          <IterationReleases projectId={projectId} iterations={[row]} />
        </section>
      )}
    </article>
  );
}
