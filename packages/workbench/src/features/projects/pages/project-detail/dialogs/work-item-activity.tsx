import { useProjectAgentActivity } from '../../../../../core/agents-api';
import { CheckCircleIcon } from '../../../../../shared/components/icons/glyphs';
import { type ItemRow, itemActivity } from '../work-items';

const reportLabels = { working: '工作中', blocked: '受阻', handoff: '已交接', completed: '已完成' };

export function WorkItemActivity({ row }: { row: ItemRow }) {
  const { fields, item } = row;
  const { subtasks } = fields;
  const reports = useProjectAgentActivity(item.workspaceId, item.projectId ?? '');
  const feed = itemActivity(reports.data?.reports ?? [], item.projectId ?? '', fields, item.id);
  return (
    <>
      {!!subtasks.length && (
        <section className="space-y-2">
          <h3 className="text-[13px] font-semibold">
            检查清单{' '}
            <span className="sm-mono ml-1 text-[11px] text-[var(--sm-text-muted)]">
              {subtasks.filter((s) => s.done).length}/{subtasks.length}
            </span>
          </h3>
          {subtasks.map((s) => (
            <div key={s.id} className="flex items-start gap-2 text-[13px] [overflow-wrap:anywhere]">
              <span className="sr-only">{s.done ? '已完成' : '未完成'}</span>
              {s.done ? (
                <CheckCircleIcon
                  size={14}
                  className="mt-0.5 shrink-0 text-[var(--sm-tint-emerald-fg)]"
                />
              ) : (
                <span
                  aria-hidden
                  className="mt-2 mx-1 size-1.5 shrink-0 rounded-full bg-[var(--sm-text-muted)]"
                />
              )}
              <span className={s.done ? 'text-[var(--sm-text-muted)] line-through' : ''}>
                {s.title}
              </span>
            </div>
          ))}
        </section>
      )}
      {reports.isError && <p className="text-xs text-[var(--sm-text-muted)]">项目回报加载失败</p>}
      {!!feed.length && (
        <section className="space-y-4 border-t border-[var(--sm-hairline)] pt-4">
          <h3 className="text-[13px] font-semibold">动态</h3>
          {feed.map((entry) => (
            <article key={entry.id} className="space-y-1 text-[13px] [overflow-wrap:anywhere]">
              <div className="flex flex-wrap items-center gap-2 text-[11.5px] text-[var(--sm-text-muted)]">
                <strong>
                  {'text' in entry
                    ? '本机评论'
                    : `${reports.data?.agents.find((a) => a.id === entry.agentId)?.name ?? 'Agent'} · ${entry.workItemId ? '工作项回报' : '项目回报'} · ${reportLabels[entry.status]}`}
                </strong>
                {'branch' in entry && <span className="sm-mono">{entry.branch}</span>}
                <time dateTime={entry.createdAt}>
                  {new Date(entry.createdAt).toLocaleString('zh-CN')}
                </time>
              </div>
              <p className="whitespace-pre-wrap">{'text' in entry ? entry.text : entry.summary}</p>
            </article>
          ))}
        </section>
      )}
    </>
  );
}
