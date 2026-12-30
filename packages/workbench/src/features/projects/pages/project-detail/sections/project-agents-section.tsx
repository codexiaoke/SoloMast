import type { AgentPermissionMode, ExternalAgent } from '@solomast/api-client';
import { useState } from 'react';

import { ShieldIcon, TerminalIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

const PERMISSION_OPTIONS: readonly { id: AgentPermissionMode; label: string }[] = [
  { id: 'read_only', label: '只读查询' },
  { id: 'develop', label: '开发协作' },
  { id: 'ops', label: '运维部署' },
];

export interface ProjectAgentsSectionProps {
  projectId: string;
  agents: readonly ExternalAgent[];
  loading: boolean;
  savingGrant: boolean;
  onUpsertGrant: (agentId: string, permissionMode: AgentPermissionMode) => void;
  onRemoveGrant: (agentId: string) => void;
  onOpenAgentCenter: () => void;
}

/** Per-project external agent permission view allowing inline grant updates and revocations. */
export function ProjectAgentsSection({
  projectId,
  agents,
  loading,
  savingGrant,
  onUpsertGrant,
  onRemoveGrant,
  onOpenAgentCenter,
}: ProjectAgentsSectionProps) {
  const authorized = agents.filter(
    (a) => a.allProjects || a.grants.some((g) => g.projectId === projectId),
  );
  const candidates = agents.filter(
    (a) => !a.allProjects && !a.grants.some((g) => g.projectId === projectId),
  );

  const [selectedAgentId, setSelectedAgentId] = useState('');
  const [selectedMode, setSelectedMode] = useState<AgentPermissionMode>('develop');

  const effectiveCandidateId = selectedAgentId || candidates[0]?.id || '';

  const handleAddGrant = (event: React.FormEvent) => {
    event.preventDefault();
    if (!effectiveCandidateId) return;
    onUpsertGrant(effectiveCandidateId, selectedMode);
    setSelectedAgentId('');
  };

  return (
    <div className="space-y-4">
      <SurfaceCard className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">授予项目权限</h3>
            <p className="text-[12px] text-[var(--sm-text-muted)]">
              仅被授权的外部 Agent 可读取本项目上下文、更新任务或推送交接笔记。
            </p>
          </div>
          <Button variant="secondary" size="sm" onClick={onOpenAgentCenter}>
            管理全部 Agent
          </Button>
        </div>

        {candidates.length > 0 ? (
          <form
            onSubmit={handleAddGrant}
            className="grid grid-cols-1 gap-2.5 sm:grid-cols-[1fr_160px_auto] sm:items-center"
          >
            <PopoverSelect
              ariaLabel="选择待授权 Agent"
              fullWidth
              value={effectiveCandidateId}
              options={candidates.map((a) => ({
                id: a.id,
                label: a.name,
                description: a.deviceLabel || a.tokenHint,
              }))}
              onChange={setSelectedAgentId}
            />
            <PopoverSelect
              ariaLabel="选择项目权限级别"
              fullWidth
              value={selectedMode}
              options={PERMISSION_OPTIONS}
              onChange={(v) => setSelectedMode(v as AgentPermissionMode)}
            />
            <Button
              type="submit"
              variant="primary"
              size="sm"
              className="h-9"
              disabled={savingGrant}
            >
              授予权限
            </Button>
          </form>
        ) : (
          <p className="text-[12px] text-[var(--sm-text-muted)]">
            {agents.length === 0
              ? '工作区尚未签发外部 Agent 凭证，请先前往「Agent 中心」创建。'
              : '工作区内所有外部 Agent 均已拥有本项目权限。'}
          </p>
        )}
      </SurfaceCard>

      {loading ? (
        <SurfaceCard>
          <p className="text-[12.5px] text-[var(--sm-text-muted)]">正在加载项目授权列表…</p>
        </SurfaceCard>
      ) : authorized.length === 0 ? (
        <EmptyState
          title="暂未授权任何外部 Agent"
          description="从上方选择一个已签发的 Agent 授予本项目访问权限，即可让 Claude Code 或 Codex 协作开发。"
          action={
            <Button variant="secondary" size="sm" onClick={onOpenAgentCenter}>
              前往 Agent 中心
            </Button>
          }
        />
      ) : (
        <div className="space-y-2.5">
          {authorized.map((agent) => {
            const explicitGrant = agent.grants.find((g) => g.projectId === projectId);
            const isRevoked = Boolean(agent.revokedAt);
            const projectReport =
              agent.latestReport && agent.latestReport.projectId === projectId
                ? agent.latestReport
                : null;

            return (
              <SurfaceCard key={agent.id} className="space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div className="min-w-0 space-y-0.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <TerminalIcon size={14} className="text-[var(--sm-text-muted)]" />
                      <span className="text-[13.5px] font-semibold text-[var(--sm-text)]">
                        {agent.name}
                      </span>
                      <Badge tone={isRevoked ? 'error' : 'ok'}>
                        {isRevoked ? '凭证已停用' : '已授权'}
                      </Badge>
                      {agent.allProjects && !explicitGrant ? (
                        <Badge tone="neutral">工作区全局授权</Badge>
                      ) : null}
                    </div>
                    <p className="text-[12px] text-[var(--sm-text-muted)]">
                      {agent.deviceLabel ? `${agent.deviceLabel} · ` : ''}
                      令牌 {agent.tokenHint}
                    </p>
                  </div>

                  <div className="flex items-center gap-2">
                    {explicitGrant ? (
                      <>
                        <PopoverSelect
                          ariaLabel={`修改 ${agent.name} 项目权限`}
                          compact
                          value={explicitGrant.permissionMode}
                          options={PERMISSION_OPTIONS}
                          onChange={(next) => onUpsertGrant(agent.id, next as AgentPermissionMode)}
                        />
                        <Button
                          variant="danger-outline"
                          size="sm"
                          disabled={savingGrant}
                          onClick={() => onRemoveGrant(agent.id)}
                        >
                          <ShieldIcon size={11} />
                          撤回权限
                        </Button>
                      </>
                    ) : (
                      <Button variant="ghost" size="sm" onClick={onOpenAgentCenter}>
                        在 Agent 中心管理
                      </Button>
                    )}
                  </div>
                </div>

                {projectReport ? (
                  <p className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12px] text-[var(--sm-text-muted)]">
                    最新回报：{projectReport.summary}
                    {projectReport.branch ? `（分支 ${projectReport.branch}）` : ''}
                  </p>
                ) : null}
              </SurfaceCard>
            );
          })}
        </div>
      )}
    </div>
  );
}
