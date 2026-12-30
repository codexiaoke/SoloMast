import type { AgentProjectGrant, ExternalAgent } from '@solomast/api-client';
import { useState } from 'react';
import { accessState, permissionLabel } from '../../../../../core/agent-permissions';
import { ClockIcon } from '../../../../../shared/components/icons/glyphs';
import { StatusDot } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { memoryDate } from '../project-memory';
import { AgentGrant, type GrantProject } from './agent-grant';

export function AgentAccessRow({
  agent,
  grant,
  onHistory,
  ...project
}: GrantProject & {
  agent: ExternalAgent;
  grant?: AgentProjectGrant;
  onHistory: (agent: ExternalAgent) => void;
}) {
  const [open, setOpen] = useState(false);
  const status = accessState(agent, project.projectId);
  const device = agent.deviceLabel.trim();
  const expires = [agent.expiresAt, agent.allProjects ? null : grant?.expiresAt]
    .filter((date): date is string => !!date)
    .sort((a, b) => Date.parse(a) - Date.parse(b))[0];
  const mode = agent.allProjects ? agent.permissionMode : grant?.permissionMode;
  const permission = mode && permissionLabel(agent, mode);
  return (
    <article aria-label={agent.name} className="space-y-3 py-3.5">
      <div className="flex flex-wrap items-center justify-between gap-x-5 gap-y-2">
        <div className="min-w-0 flex-1 basis-[240px] space-y-1 [overflow-wrap:anywhere]">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <StatusDot tone={status === '已授权' ? 'ok' : 'warn'} />
            <h3 className="text-[13.5px] font-semibold">{agent.name}</h3>
            <span className="text-[12px] text-[var(--sm-text-muted)]">{permission}</span>
            {device && !agent.name.includes(device) && (
              <span className="text-[12px] text-[var(--sm-text-muted)]">{device}</span>
            )}
          </div>
          <div className="sm-tabular text-[12px] text-[var(--sm-text-muted)]">
            {status === '已授权'
              ? expires
                ? `有效至 ${memoryDate(expires)}`
                : '长期有效'
              : status}
            {agent.allProjects && ' · 全部项目统一授权'}
          </div>
        </div>
        <div className="ml-auto flex flex-wrap items-center justify-end gap-2 max-sm:[&_button]:min-h-10">
          {agent.latestReport && (
            <Button size="sm" variant="ghost" onClick={() => onHistory(agent)}>
              <ClockIcon size={13} />
              历史回报
            </Button>
          )}
          {!agent.allProjects && grant && (
            <Button
              size="sm"
              variant="secondary"
              aria-haspopup="dialog"
              onClick={() => setOpen(true)}
            >
              {status === '已停用' || status === '凭证已过期' ? '撤回授权' : '编辑'}
            </Button>
          )}
        </div>
      </div>
      {open && grant && !agent.allProjects && (
        <AgentGrant agent={agent} grant={grant} onClose={() => setOpen(false)} {...project} />
      )}
    </article>
  );
}
