import type { ExternalAgent } from '@solomast/api-client';
import { useState } from 'react';
import { PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import type { projectAgentAccess } from '../agent-activity';
import { AgentAccessRow } from '../components/agent-access-row';
import { AgentGrant, type GrantProject } from '../components/agent-grant';

export function AddAgent({ available, ...project }: GrantProject & { available: ExternalAgent[] }) {
  const [selectedId, setSelectedId] = useState('');
  const selected = available.find((a) => a.id === selectedId);
  const first = available[0];
  const close = () => setSelectedId('');
  if (!first) return null;
  return (
    <>
      <Button onClick={() => setSelectedId(first.id)}>
        <PlusIcon size={14} />
        添加 Agent
      </Button>
      {selected && (
        <AgentGrant
          key={selected.id}
          agent={selected}
          selection={{ available, onChange: setSelectedId }}
          onClose={close}
          {...project}
        />
      )}
    </>
  );
}

export function AgentAccess({
  access: { assigned, available, history },
  onHistory,
  ...project
}: GrantProject & {
  access: ReturnType<typeof projectAgentAccess>;
  onHistory: (agent: ExternalAgent) => void;
}) {
  const { projectId } = project;
  return (
    <div className="space-y-2">
      <section className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
        {assigned.length === 0 && (
          <p className="py-6 text-[13px] text-[var(--sm-text-muted)]">
            {available.length
              ? '本项目尚未授权任何 Agent。'
              : '暂无可用的 Agent，请先在设置中签发凭证。'}
          </p>
        )}
        {assigned.map((agent) => {
          const grant = agent.grants.find((g) => g.projectId === projectId);
          return (
            <AgentAccessRow
              key={[agent.id, grant?.id, grant?.permissionMode, grant?.expiresAt].join('/')}
              agent={agent}
              grant={grant}
              onHistory={onHistory}
              {...project}
            />
          );
        })}
      </section>
      {history.length > 0 && (
        <section className="space-y-1 pt-3">
          <h3 className="text-[12px] text-[var(--sm-text-muted)]">已撤权的 Agent</h3>
          {history.map((agent) => (
            <div key={agent.id} className="flex items-center justify-between gap-2 text-[13px]">
              <span className="[overflow-wrap:anywhere]">{agent.name}</span>
              <Button size="sm" variant="ghost" onClick={() => onHistory(agent)}>
                历史回报
              </Button>
            </div>
          ))}
        </section>
      )}
    </div>
  );
}
