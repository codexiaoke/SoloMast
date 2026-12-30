import type { AgentReport, ExternalAgent, WorkItem } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useWorkItems } from '../../../../../core/work-items-api';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { statuses } from '../../../../../shared/components/ui/work-item-meta';
import { useProjectMemories } from '../../../api/use-project-detail';
import { overlappingWork, reportState } from '../agent-activity';
import { memoryDate, syncLabels } from '../project-memory';

interface Props {
  projectId: string;
  agents: readonly ExternalAgent[];
  reports: readonly AgentReport[];
  onHistory?: (agent: ExternalAgent) => void;
}

function TaskLink({ task, projectId, id }: { task?: WorkItem; projectId: string; id: string }) {
  if (!task)
    return (
      <span className="sm-mono text-xs" title={id}>
        {id}
      </span>
    );
  return (
    <Link
      to="/projects/$projectId/work-items"
      params={{ projectId }}
      search={{ item: id }}
      className="text-[var(--sm-text)] hover:text-[var(--sm-tint-indigo-fg)] hover:underline"
    >
      {task.title}{' '}
      <span className="text-xs text-[var(--sm-text-muted)]">
        · {statuses.find((s) => s.id === task.status)?.label}
      </span>
    </Link>
  );
}

export function AgentReports({ projectId, agents, reports, onHistory }: Props) {
  const { workspace } = useWorkspace();
  const tasks = useWorkItems(workspace.id, { projectId });
  const memories = useProjectMemories(workspace.id, projectId);
  const byId = new Map(agents.map((a) => [a.id, a]));
  const items = new Map(tasks.data?.filter((t) => !t.personalOnly).map((t) => [t.id, t]));
  const handoffs = new Map(
    memories.data?.filter((m) => m.sourceType === 'agent_report').map((m) => [m.sourceId, m.id]),
  );
  const overlaps = onHistory ? overlappingWork(agents, projectId) : [];
  const taskLink = (id: string) => (
    <TaskLink key={id} task={items.get(id)} id={id} projectId={projectId} />
  );
  return (
    <div className="min-w-0 text-[13px] [overflow-wrap:anywhere]">
      {overlaps.length > 0 && (
        <aside className="mb-3 space-y-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-4 py-3">
          <h3 className="font-semibold text-[var(--sm-tint-amber-fg)]">工作范围可能重叠</h3>
          {overlaps.map((group) => (
            <p key={group.kind + group.value}>
              {group.names.join('、')} ·{' '}
              {group.kind === 'task' ? taskLink(group.value) : <code>{group.value}</code>}
            </p>
          ))}
          <p className="text-xs text-[var(--sm-text-muted)]">
            依据最近 24 小时各 Agent 的最后一次回报，尚未核对 Git 改动。
          </p>
        </aside>
      )}
      <div className="divide-y divide-[var(--sm-hairline)]">
        {reports.map((report) => {
          const agent = byId.get(report.agentId);
          const state = reportState[report.status];
          const memoryId = handoffs.get(report.id);
          return (
            <article key={report.id} className="space-y-2.5 py-4 first:pt-2">
              <header className="flex flex-wrap items-center gap-x-2 gap-y-1">
                <h3 className="text-[14px] font-semibold">{agent?.name ?? 'Agent'}</h3>
                <Badge tone={state.tone}>{state.label}</Badge>
                <span className="basis-full text-xs text-[var(--sm-text-muted)] max-sm:order-last sm:basis-auto">
                  {agent?.deviceLabel}
                </span>
                <time
                  dateTime={report.createdAt}
                  className="ml-auto text-xs tabular-nums text-[var(--sm-text-muted)]"
                >
                  {memoryDate(report.createdAt)}
                </time>
                {onHistory && agent && (
                  <Button size="sm" variant="ghost" onClick={() => onHistory(agent)}>
                    历史回报
                  </Button>
                )}
              </header>
              <p className="whitespace-pre-wrap text-[14px] leading-relaxed">{report.summary}</p>
              <div className="space-y-1.5 text-[var(--sm-text-muted)]">
                {report.workItemId && <div>工作项　{taskLink(report.workItemId)}</div>}
                {!!report.dependsOn?.length && (
                  <div className="flex flex-wrap gap-x-3 gap-y-1">
                    依赖　{report.dependsOn.map(taskLink)}
                  </div>
                )}
                {(report.branch || report.syncState !== 'unknown') && (
                  <div className="flex flex-wrap gap-2 text-xs">
                    <code>{report.branch}</code>
                    {syncLabels[report.syncState]}
                  </div>
                )}
                {report.files?.length === 1 && (
                  <div className="text-xs">
                    涉及文件　<code>{report.files[0]}</code>
                  </div>
                )}
                {report.files && report.files.length > 1 && (
                  <details className="text-xs">
                    <summary className="cursor-pointer hover:text-[var(--sm-text)]">
                      涉及 {report.files.length} 个文件 · <code>{report.files[0]}</code>
                    </summary>
                    {report.files.slice(1).map((path) => (
                      <code key={path} className="mt-1 block pl-3">
                        {path}
                      </code>
                    ))}
                  </details>
                )}
                {report.artifacts && (
                  <p className="whitespace-pre-wrap">
                    交付物　<span className="text-[var(--sm-text)]">{report.artifacts}</span>
                  </p>
                )}
                {report.handoverNote && (
                  <p className="whitespace-pre-wrap">
                    下一步　<span className="text-[var(--sm-text)]">{report.handoverNote}</span>
                  </p>
                )}
              </div>
              {report.status === 'handoff' && memoryId && (
                <Link
                  to="/projects/$projectId/memory"
                  params={{ projectId }}
                  search={{ view: 'handoff', record: memoryId }}
                  className="inline-flex text-xs text-[var(--sm-tint-indigo-fg)] hover:underline"
                >
                  查看交接简报 →
                </Link>
              )}
            </article>
          );
        })}
      </div>
    </div>
  );
}
