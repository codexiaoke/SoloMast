import type { ExternalAgent, ProjectSourceSyncState } from '@solomast/api-client';
import { useState } from 'react';
import { accessState } from '../../../../../core/agent-permissions';
import type { ProjectModuleKey } from '../../../../../core/project-space-types';
import { Badge, StatusDot } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { reportState } from '../agent-activity';
import { AgentDeliveryDrawer } from '../dialogs/agent-delivery-drawer';

export interface OverviewAgentsPanelProps {
  projectId: string;
  authorizedAgents: readonly ExternalAgent[];
  onNavigateTab: (tab: ProjectModuleKey) => void;
}

const SYNC_WARNING_META: Partial<
  Record<ProjectSourceSyncState, { label: string; tone: 'warn' | 'error' }>
> = {
  dirty: { label: '有未提交', tone: 'warn' },
  ahead: { label: '待推送', tone: 'warn' },
  behind: { label: '落后需拉取', tone: 'error' },
};

function formatReportTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

/**
 * Read-only observation list of Agents authorized on this project, showing real MCP-reported
 * work status, device, branch, and latest summary without imposing a web approval gate.
 */
export function OverviewAgentsPanel({
  projectId,
  authorizedAgents,
  onNavigateTab,
}: OverviewAgentsPanelProps) {
  const [inspectAgent, setInspectAgent] = useState<ExternalAgent | null>(null);

  return (
    <section className="space-y-3 border-t border-[var(--sm-hairline)] pt-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-baseline gap-2.5">
          <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">Agent 最近回报</h2>
        </div>
        <button
          type="button"
          onClick={() => onNavigateTab('agents')}
          className="cursor-pointer text-[12px] text-[var(--sm-text-muted)] transition-colors hover:text-[var(--sm-text)]"
        >
          查看协作
        </button>
      </div>

      {authorizedAgents.length === 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-3 py-2">
          <p className="text-[13px] text-[var(--sm-text-muted)]">
            接入后可查看 Agent 回报的进度、设备和分支。
          </p>
          <Button variant="secondary" size="sm" onClick={() => onNavigateTab('agents')}>
            接入 Agent
          </Button>
        </div>
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)]">
          {authorizedAgents.map((agent) => {
            const report = agent.latestReport;
            const access = accessState(agent, projectId);
            const statusMeta =
              access !== '已授权'
                ? { label: access, tone: 'neutral' as const }
                : report
                  ? reportState[report.status]
                  : { label: '未回报', tone: 'neutral' as const };
            const syncWarn = report ? SYNC_WARNING_META[report.syncState] : undefined;

            return (
              <div
                key={agent.id}
                className="-mx-2 grid grid-cols-[minmax(0,1fr)_auto] items-center gap-4 rounded-[var(--sm-radius-md)] px-2 py-3 transition-colors hover:bg-[var(--sm-bg-hover)]"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <StatusDot tone={statusMeta.tone} />
                    <span className="text-[13.5px] font-semibold text-[var(--sm-text)]">
                      {agent.name}
                    </span>
                    <Badge tone={statusMeta.tone}>{statusMeta.label}</Badge>
                    {report?.branch ? (
                      <Badge tone="neutral" className="sm-mono">
                        {report.branch}
                      </Badge>
                    ) : null}
                    {syncWarn ? <Badge tone={syncWarn.tone}>{syncWarn.label}</Badge> : null}
                  </div>

                  <p className="text-[13px] leading-[1.55] text-[var(--sm-text)]">
                    {report ? report.summary : '暂无本项目回报。'}
                  </p>

                  <div className="flex flex-wrap items-center gap-3 text-[11.5px] text-[var(--sm-text-muted)]">
                    <span>设备 {agent.deviceLabel || '未标注'}</span>
                    <span className="sm-mono">
                      {report ? formatReportTime(report.createdAt) : '暂无回报'}
                    </span>
                  </div>
                </div>

                <Button variant="ghost" size="sm" onClick={() => setInspectAgent(agent)}>
                  详情
                </Button>
              </div>
            );
          })}
        </div>
      )}

      <AgentDeliveryDrawer
        agent={inspectAgent}
        projectId={projectId}
        onClose={() => setInspectAgent(null)}
        onManageAgents={() => {
          setInspectAgent(null);
          onNavigateTab('agents');
        }}
      />
    </section>
  );
}
