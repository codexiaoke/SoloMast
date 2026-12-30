import type { ExternalAgent, Project, ProjectMemory } from '@solomast/api-client';
import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { accessState } from '../../../../../core/agent-permissions';
import { buildProjectModulePath } from '../../../../../core/project-space-types';
import { useWorkItems } from '../../../../../core/work-items-api';
import { ChevronIcon, LockIcon } from '../../../../../shared/components/icons/glyphs';
import { StatusDot } from '../../../../../shared/components/ui/badge';
import { statuses } from '../../../../../shared/components/ui/work-item-meta';
import { AgentDeliveryDrawer } from '../dialogs/agent-delivery-drawer';
import { memoryDate, outcomes, syncLabels } from '../project-memory';

interface Props {
  project: Project;
  agents: ExternalAgent[];
  memories: ProjectMemory[];
  latest?: ProjectMemory;
  onOpen: (id: string) => void;
}

export function HandoffContext({ project, agents, memories, latest, onOpen }: Props) {
  const navigate = useNavigate();
  const tasks = useWorkItems(project.workspaceId, { projectId: project.id });
  const [agent, setAgent] = useState<ExternalAgent | null>(null);
  const recent = (tasks.data ?? [])
    .filter((item) => !item.personalOnly && item.status !== 'canceled')
    .sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt));
  const active = recent.filter((item) => item.status === 'doing' || item.status === 'review');
  const work = active.length ? active : recent;
  const reports = agents
    .flatMap((agent) => {
      const report = agent.latestReport;
      if (
        !report ||
        report.projectId !== project.id ||
        report.id === latest?.metadata.reportId ||
        report.id === latest?.sourceId ||
        accessState(agent, project.id) !== '已授权'
      )
        return [];
      return [{ agent, report }];
    })
    .sort((a, b) => Date.parse(b.report.createdAt) - Date.parse(a.report.createdAt));
  const decisions = memories.filter((r) => r.kind === 'decision').slice(0, 4);
  const link =
    'flex items-center gap-1 text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]';
  return (
    <aside className="min-w-0 space-y-6 border-t border-[var(--sm-hairline)] pt-5 text-[12.5px] lg:border-t-0 lg:border-l lg:pt-2 lg:pl-6">
      {reports.length > 0 && (
        <section className="space-y-3">
          <h2 className="font-semibold">Agent 近况</h2>
          {reports.slice(0, 4).map(({ agent, report }) => {
            const conflict =
              latest &&
              report.branch &&
              report.branch === latest.metadata.branch &&
              latest.metadata.deviceLabel &&
              agent.deviceLabel &&
              agent.deviceLabel !== latest.metadata.deviceLabel &&
              report.syncState !== 'unknown' &&
              latest.metadata.syncState !== 'unknown' &&
              report.syncState !== latest.metadata.syncState;
            return (
              <button
                key={agent.id}
                type="button"
                className="block w-full cursor-pointer space-y-1.5 text-left hover:text-[var(--sm-tint-indigo-fg)]"
                onClick={() => setAgent(agent)}
              >
                <div className="flex items-center gap-1.5">
                  <StatusDot tone={report.status === 'blocked' ? 'error' : 'accent'} />
                  <span className="truncate font-medium">{agent.name}</span>
                  <span className="truncate text-[var(--sm-text-muted)]">{agent.deviceLabel}</span>
                </div>
                <p className="line-clamp-2 leading-relaxed [overflow-wrap:anywhere]">
                  {report.summary}
                </p>
                <p className="text-[11.5px] text-[var(--sm-text-muted)] [overflow-wrap:anywhere]">
                  {report.branch && `${report.branch} · `}
                  {syncLabels[report.syncState]}
                </p>
                {Boolean(conflict) && (
                  <p className="text-[11.5px] text-[var(--sm-tint-amber-fg)]">
                    两台设备的分支状态不同，请核实。
                  </p>
                )}
                <time className="text-[11px] text-[var(--sm-text-muted)]">
                  {memoryDate(report.createdAt)}
                </time>
              </button>
            );
          })}
        </section>
      )}
      <section className="space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="font-semibold">{active.length ? '进行中的工作' : '最近更新'}</h2>
          <Link to={buildProjectModulePath(project.id, 'work_items')} className={link}>
            工作项 <ChevronIcon size={11} />
          </Link>
        </div>
        {work.slice(0, 5).map((item) => (
          <Link
            key={item.id}
            to="/projects/$projectId/work-items"
            params={{ projectId: project.id }}
            search={{ item: item.id }}
            className="flex items-center gap-2 hover:underline"
          >
            <span className="shrink-0 text-[11.5px] text-[var(--sm-text-muted)]">
              {statuses.find((s) => s.id === item.status)?.label}
            </span>
            <span className="truncate" title={item.title}>
              {item.title}
            </span>
          </Link>
        ))}
        {!work.length && (
          <p className="text-[var(--sm-text-muted)]">
            {tasks.isLoading ? '正在读取工作项…' : tasks.isError ? '未能读取工作项' : '暂无工作项'}
          </p>
        )}
      </section>
      {decisions.length > 0 && (
        <section className="space-y-3 border-t border-[var(--sm-hairline)] pt-5">
          <h2 className="font-semibold">近期决策</h2>
          {decisions.map((row) => (
            <button
              type="button"
              key={row.id}
              className="flex w-full cursor-pointer items-start gap-2 text-left hover:text-[var(--sm-tint-indigo-fg)]"
              onClick={() => onOpen(row.id)}
            >
              {row.confirmed && (
                <LockIcon size={12} className="mt-1 shrink-0 text-[var(--sm-text-muted)]" />
              )}
              <span className="line-clamp-2 [overflow-wrap:anywhere]">{row.title}</span>
              <span className="ml-auto shrink-0 text-[11.5px] text-[var(--sm-text-muted)]">
                {outcomes.find((o) => o.id === row.metadata.outcome)?.label}
              </span>
            </button>
          ))}
        </section>
      )}
      {agent && (
        <AgentDeliveryDrawer
          agent={agent}
          projectId={project.id}
          onClose={() => setAgent(null)}
          onManageAgents={() => void navigate({ to: buildProjectModulePath(project.id, 'agents') })}
        />
      )}
    </aside>
  );
}
