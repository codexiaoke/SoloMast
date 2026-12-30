import type { AgentHubRecord } from '../../../../../core/platform-store';
import { DistributionBar } from '../../../../../shared/components/charts/progress-charts';
import { AlertIcon, ShieldIcon, TerminalIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

const AGENT_TONES: Record<AgentHubRecord['state'], { label: string; tone: SemanticTone }> = {
  active: { label: '在线回报', tone: 'ok' },
  stale: { label: '超期未回报 · 待核实', tone: 'warn' },
  idle: { label: '空闲', tone: 'neutral' },
  revoked: { label: '已吊销凭证', tone: 'error' },
};

const KIND_LABELS: Record<AgentHubRecord['kind'], string> = {
  external_mcp: '外部 MCP',
  external_cli: '外部 CLI',
  cloud_harness: '内置 Go Harness',
};

export interface AgentWorkSectionProps {
  agents: readonly AgentHubRecord[];
  onToggleRevoke: (agentId: string, name: string, revoke: boolean) => void;
  onOpenProject: (projectId: string) => void;
}

/** Global Agent Work Center summarizing reports, handover notes, token distribution, and revocations. */
export function AgentWorkSection({ agents, onToggleRevoke, onOpenProject }: AgentWorkSectionProps) {
  const tokenSegments = agents.map((agent, index) => ({
    id: agent.id,
    label: `${agent.name} (${agent.tokensTodayK}k)`,
    count: agent.tokensTodayK,
    tone: (index === 0 ? 'indigo' : index === 1 ? 'amber' : 'emerald') as
      | 'indigo'
      | 'amber'
      | 'emerald',
  }));

  return (
    <div className="space-y-4">
      <SurfaceCard className="space-y-3">
        <SectionHeader
          title="今日 Agent Token 消耗分布"
          subtitle="面板仅记录回报进度与授权边界，绝不替开发者强制调度外部开发 Agent"
        />
        <DistributionBar segments={tokenSegments} />
      </SurfaceCard>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {agents.map((agent) => {
          const meta = AGENT_TONES[agent.state];
          const isRevoked = agent.state === 'revoked';
          return (
            <SurfaceCard key={agent.id} className="flex flex-col justify-between gap-3.5">
              <div className="space-y-2.5">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <TerminalIcon size={14} className="text-[var(--sm-tint-indigo-fg)]" />
                      <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">
                        {agent.name}
                      </h3>
                      <Badge tone={meta.tone}>{meta.label}</Badge>
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <PropPill>{KIND_LABELS[agent.kind]}</PropPill>
                      <PropPill mono>{agent.device}</PropPill>
                      <PropPill>{agent.expiry}</PropPill>
                    </div>
                  </div>

                  {agent.kind !== 'cloud_harness' ? (
                    isRevoked ? (
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => onToggleRevoke(agent.id, agent.name, false)}
                      >
                        恢复授权
                      </Button>
                    ) : (
                      <Button
                        variant="danger-outline"
                        size="sm"
                        onClick={() => onToggleRevoke(agent.id, agent.name, true)}
                      >
                        <ShieldIcon size={12} />
                        紧急撤权
                      </Button>
                    )
                  ) : null}
                </div>

                <p className="text-[12.5px] leading-[1.55] text-[var(--sm-text)]">
                  {agent.summary}
                </p>

                <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2 text-[11.5px] text-[var(--sm-text-muted)]">
                  {agent.state === 'stale' ? (
                    <span className="inline-flex items-center gap-1.5 font-medium text-[var(--sm-tint-amber-fg)]">
                      <AlertIcon size={13} />
                      上次有效回报：{agent.lastReportAt} · {agent.handoverNote}
                    </span>
                  ) : (
                    <span>交接提示：{agent.handoverNote}</span>
                  )}
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-2.5 text-[11.5px] text-[var(--sm-text-muted)]">
                <span>
                  授权范围：
                  <strong className="font-medium text-[var(--sm-text)]">{agent.scope}</strong>
                </span>
                <button
                  type="button"
                  onClick={() => onOpenProject(agent.projectId)}
                  className="inline-flex min-h-[24px] cursor-pointer items-center rounded px-2 text-[11.5px] font-medium text-[var(--sm-tint-indigo-fg)] hover:bg-[var(--sm-bg-hover)]"
                >
                  进入 {agent.projectName} →
                </button>
              </div>
            </SurfaceCard>
          );
        })}
      </div>
    </div>
  );
}
