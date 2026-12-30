import type { ExternalAgent, ProjectAgentActivity } from '@solomast/api-client';
import type { UseQueryResult } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { accessState } from '../../../../../core/agent-permissions';
import { KeyIcon } from '../../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Button } from '../../../../../shared/components/ui/button';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { EmptyState, SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { projectAgentAccess } from '../agent-activity';
import type { GrantProject } from '../components/agent-grant';
import { AgentReports } from '../components/agent-reports';
import { AgentDeliveryDrawer } from '../dialogs/agent-delivery-drawer';
import { AddAgent, AgentAccess } from './agent-access';

const views = [
  { id: 'latest', label: '最近动态' },
  { id: 'deliveries', label: '交付与交接' },
  { id: 'access', label: '项目授权' },
] as const;
type View = (typeof views)[number]['id'];

export function ProjectAgentsSection({
  query,
  view = 'latest',
  ...project
}: GrantProject & { query: UseQueryResult<ProjectAgentActivity>; view?: View }) {
  const navigate = useNavigate();
  function setView(next: View) {
    void navigate({
      to: '/projects/$projectId/agents',
      params: { projectId: project.projectId },
      search: { agentView: next === 'latest' ? undefined : next },
    });
  }
  const [history, setHistory] = useState('');
  const { projectId } = project;
  const { agents, reports } = query.data ?? { agents: [], reports: [] };
  const access = projectAgentAccess(agents, projectId);
  const authorized = access.assigned.filter((a) => accessState(a, projectId) === '已授权');
  const waiting = authorized.filter((a) => !a.latestReport);
  const deliveries = reports.filter(
    (r) => r.status === 'handoff' || r.status === 'completed' || r.artifacts,
  );
  const latest = authorized
    .flatMap((a) => (a.latestReport ? [a.latestReport] : []))
    .sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt));
  const openHistory = (agent: ExternalAgent) => setHistory(agent.id);
  return (
    <PageShell
      title="Agent 协作"
      maxWidthClass="max-w-[1180px]"
      actions={
        <Link
          to="/settings"
          search={{ tab: 'agent-credentials', projectId }}
          className="inline-flex min-h-8 items-center gap-1.5 text-xs text-[var(--sm-text-muted)] hover:text-[var(--sm-tint-indigo-fg)] hover:underline"
        >
          <KeyIcon size={14} />
          设置 → Agent 凭证
        </Link>
      }
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SegmentedControl
          ariaLabel="Agent 协作视图"
          value={view}
          onChange={setView}
          options={views}
        />
        {view === 'access' ? (
          <AddAgent available={access.available} {...project} />
        ) : (
          query.data && (
            <span className="text-xs text-[var(--sm-text-muted)]">
              {view === 'latest'
                ? `${authorized.length} 个已授权 · ${latest.length} 个有回报`
                : '每个 Agent 最近 50 条回报中的交付与交接'}
            </span>
          )
        )}
      </div>
      {query.isLoading ? (
        <ListRowsSkeleton rows={4} />
      ) : query.isError && !query.data ? (
        <EmptyState
          title="协作记录加载失败"
          description="请检查网络或项目权限。"
          action={<Button onClick={() => void query.refetch()}>重试</Button>}
        />
      ) : view === 'access' ? (
        <AgentAccess {...project} access={access} onHistory={openHistory} />
      ) : view === 'deliveries' ? (
        deliveries.length ? (
          <AgentReports projectId={projectId} agents={agents} reports={deliveries} />
        ) : (
          <EmptyState
            title="暂无交付与交接"
            description="Agent 回报的交付物、完成记录和交接简报会显示在这里。"
          />
        )
      ) : !authorized.length ? (
        <EmptyState
          title="还没有授权本项目的 Agent"
          description={
            access.available.length
              ? '为已有的 Agent 授权后，即可在这里查看它回报的进展。'
              : access.assigned.length
                ? '请在项目授权中查看授权状态。'
                : '在设置中为电脑上的 Agent 新建凭证，签发时选择本项目。'
          }
          action={
            access.available.length > 0 && <AddAgent available={access.available} {...project} />
          }
        />
      ) : (
        <div className="space-y-3">
          {latest.length > 0 && (
            <AgentReports
              projectId={projectId}
              agents={authorized}
              reports={latest}
              onHistory={openHistory}
            />
          )}
          {waiting.length > 0 && (
            <section className="space-y-3">
              <h2 className="text-[13px] font-semibold">尚未回报</h2>
              {waiting.map((a) => (
                <div key={a.id} className="flex flex-wrap items-center gap-2 text-[13px]">
                  {a.name}
                  <span className="text-xs text-[var(--sm-text-muted)]">{a.deviceLabel}</span>
                </div>
              ))}
            </section>
          )}
        </div>
      )}
      {query.isRefetchError && (
        <p className="text-xs text-[var(--sm-danger)]">更新失败，当前显示上次读取的记录。</p>
      )}
      {history && (
        <AgentDeliveryDrawer
          agent={agents.find((a) => a.id === history) ?? null}
          projectId={projectId}
          onClose={() => setHistory('')}
        />
      )}
    </PageShell>
  );
}
