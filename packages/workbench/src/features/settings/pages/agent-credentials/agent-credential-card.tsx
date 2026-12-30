import type { ExternalAgent } from '@solomast/api-client';
import { credentialState, permissionLabel } from '../../../../core/agent-permissions';
import { StatusDot } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { SurfaceCard } from '../../../../shared/components/ui/surface-card';
import type { useProjectsList } from '../../../projects';
import { AgentCredentialScope } from './agent-credential-scope';
import type { CredentialAction } from './use-agent-credentials';

interface Props {
  agent: ExternalAgent;
  projectId?: string;
  projects: ReturnType<typeof useProjectsList>;
  actions: CredentialAction[];
  disabled: boolean;
  onAction: (action: CredentialAction) => void;
}

export function AgentCredentialCard({
  agent,
  projectId,
  projects,
  actions,
  disabled,
  onAction,
}: Props) {
  const status = credentialState(agent);
  const device = agent.deviceLabel.trim();
  return (
    <SurfaceCard className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-[14px] font-semibold [overflow-wrap:anywhere]">{agent.name}</h2>
            <span className="inline-flex items-center gap-1.5 text-xs text-[var(--sm-text-muted)]">
              <StatusDot tone={status === '有效' ? 'ok' : 'warn'} />
              {status}
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px] text-[var(--sm-text-muted)]">
            {device && !agent.name.includes(device) && <span>{device}</span>}
            <code className="sm-mono">{agent.tokenHint}</code>
            <span>权限上限 · {permissionLabel(agent, agent.permissionMode)}</span>
            <span>
              {agent.expiresAt
                ? `${new Date(agent.expiresAt).toLocaleString('zh-CN', { dateStyle: 'short', timeStyle: 'short' })} 到期`
                : '长期有效'}
            </span>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-1 max-sm:[&_button]:min-h-10">
          {actions.map((action) => (
            <Button
              key={action.title}
              size="sm"
              variant="ghost"
              disabled={disabled}
              onClick={() => onAction(action)}
            >
              {action.title}
            </Button>
          ))}
        </div>
      </div>
      <AgentCredentialScope agent={agent} projectId={projectId} query={projects} />
    </SurfaceCard>
  );
}
