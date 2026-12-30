import type {
  HostResourcePoint,
  ProjectAgentRecord,
  ProjectEnvRecord,
} from '../../../../../core/workbench-store';
import { ResourceTelemetryChart } from '../../../../../shared/components/charts/resource-telemetry-chart';
import { GlobeIcon, ShieldIcon, TerminalIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import {
  EmptyState,
  SectionHeader,
  SurfaceCard,
} from '../../../../../shared/components/ui/surface-card';

const ACCESS_OPTIONS: ReadonlyArray<{
  id: ProjectEnvRecord['accessPolicy'];
  label: string;
  description: string;
}> = [
  { id: 'public', label: '公开访问', description: '公网 HTTPS 可直接访问' },
  { id: 'token', label: '令牌保护', description: '凭限时访问令牌预览（防爬虫）' },
  { id: 'member', label: '仅空间成员', description: '需先登录 SoloMast 控制台会话' },
  { id: 'owner', label: '仅限本人', description: '严格限所有者本机访问' },
];

export interface AgentsPanelProps {
  agents: readonly ProjectAgentRecord[];
  onRevoke: (agentId: string, name: string) => void;
  onRestore: (agentId: string, name: string) => void;
}

/** External Agent authorization and independent credential emergency revocation panel. */
export function AgentsPanel({ agents, onRevoke, onRestore }: AgentsPanelProps) {
  if (agents.length === 0) {
    return (
      <EmptyState
        title="当前项目未绑定外部 Agent"
        description="后续可按设备签发独立短期凭证，并严格约束仅限只读或测试部署权限。"
      />
    );
  }

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      {agents.map((agent) => {
        const isRevoked = agent.state === 'revoked';
        const stateTone =
          agent.state === 'active'
            ? 'ok'
            : agent.state === 'stale'
              ? 'warn'
              : isRevoked
                ? 'error'
                : 'neutral';
        const stateLabel =
          agent.state === 'active'
            ? '运行活跃'
            : agent.state === 'stale'
              ? '汇报超时 · 待核实'
              : isRevoked
                ? '已紧急吊销'
                : '空闲';

        return (
          <SurfaceCard key={agent.id} className="space-y-3.5">
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <TerminalIcon size={14} className="text-[var(--sm-tint-indigo-fg)]" />
                  <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">{agent.name}</h3>
                  <Badge tone={stateTone}>{stateLabel}</Badge>
                </div>
                <p className="text-[12px] text-[var(--sm-text-muted)]">
                  运行设备：{agent.device} · 权限范围：{agent.scope}
                </p>
              </div>
              {isRevoked ? (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => onRestore(agent.id, agent.name)}
                >
                  恢复授权
                </Button>
              ) : (
                <Button
                  variant="danger-outline"
                  size="sm"
                  onClick={() => onRevoke(agent.id, agent.name)}
                >
                  <ShieldIcon size={12} />
                  紧急撤权
                </Button>
              )}
            </div>

            <div className="space-y-1.5">
              <div className="flex items-center justify-between text-[11.5px] text-[var(--sm-text-muted)]">
                <span>{agent.expiry}</span>
                <span className="sm-mono">{agent.tokens}</span>
              </div>
              <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--sm-bg-well)]">
                <div
                  style={{ width: `${isRevoked ? 0 : agent.remainingPct}%` }}
                  className="h-full rounded-full bg-[var(--sm-chart-indigo)] transition-all"
                />
              </div>
              <p className="text-[11px] text-[var(--sm-text-muted)]">
                最近一次回报：{agent.lastReport}
              </p>
            </div>
          </SurfaceCard>
        );
      })}
    </div>
  );
}

export interface EnvsPanelProps {
  envs: readonly ProjectEnvRecord[];
  hostResources: readonly HostResourcePoint[];
  onUpdateEnv: (
    envName: string,
    patch: { accessPolicy?: ProjectEnvRecord['accessPolicy']; paused?: boolean },
  ) => void;
}

/** Deployment environments panel pairing Caddy/frp access policies with live 2C2G host telemetry. */
export function EnvsPanel({ envs, hostResources, onUpdateEnv }: EnvsPanelProps) {
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {envs.map((env) => (
          <SurfaceCard key={env.name} className="space-y-3.5">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <GlobeIcon size={14} className="text-[var(--sm-tint-cyan-fg)]" />
                  <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">{env.name}</h3>
                  <Badge tone={env.paused ? 'error' : env.envType === 'prod' ? 'ok' : 'accent'}>
                    {env.paused ? '已暂停对外' : env.version}
                  </Badge>
                </div>
                <p className="sm-mono mt-1 break-all text-[12px] text-[var(--sm-text-muted)]">
                  https://{env.domain}
                </p>
              </div>

              <label className="inline-flex cursor-pointer items-center gap-2 text-[11.5px] text-[var(--sm-text-muted)]">
                <span>暂停访问</span>
                <input
                  type="checkbox"
                  checked={env.paused}
                  onChange={(event) => onUpdateEnv(env.name, { paused: event.target.checked })}
                  className="sm-switch"
                />
              </label>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-3">
              <div className="flex flex-wrap items-center gap-1.5">
                <PropPill mono>{env.host}</PropPill>
                <PropPill tone={env.frpEnabled ? 'warn' : 'neutral'}>{env.tls}</PropPill>
              </div>

              <PopoverSelect
                ariaLabel={`修改 ${env.name} 访问策略`}
                prefixLabel="策略"
                compact
                align="right"
                value={env.accessPolicy}
                options={ACCESS_OPTIONS}
                onChange={(policy) => onUpdateEnv(env.name, { accessPolicy: policy })}
              />
            </div>
          </SurfaceCard>
        ))}
      </div>

      <SurfaceCard className="space-y-3">
        <SectionHeader
          title="宿主节点 2C2G 实时资源曲线"
          subtitle="超过 80% 保护线将自动限制并发构建并保留主面板稳定"
        />
        <ResourceTelemetryChart data={hostResources} />
      </SurfaceCard>
    </div>
  );
}
