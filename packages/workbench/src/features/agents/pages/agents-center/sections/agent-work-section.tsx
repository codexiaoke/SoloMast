import type { ExternalAgent, Project } from '@solomast/api-client';

import { KeyIcon, ShieldIcon, TerminalIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

const CLIENT_LABELS: Record<ExternalAgent['clientType'], string> = {
  claude_code: 'Claude Code',
  codex: 'Codex',
  cursor: 'Cursor',
  custom: '自定义客户端',
};

const PERMISSION_LABELS: Record<ExternalAgent['permissionMode'], string> = {
  read_only: '只读查询',
  develop: '开发协作',
  ops: '运维部署',
};

const REPORT_STATUS_LABELS: Record<string, { label: string; tone: SemanticTone }> = {
  working: { label: '开发中', tone: 'accent' },
  blocked: { label: '受阻待确认', tone: 'warn' },
  handoff: { label: '已交接', tone: 'ok' },
  completed: { label: '已完成', tone: 'ok' },
};

export interface IssuedTokenBanner {
  agentId: string;
  agentName: string;
  token: string;
}

export interface AgentWorkSectionProps {
  agents: readonly ExternalAgent[];
  projects: readonly Project[];
  loading: boolean;
  issuedToken: IssuedTokenBanner | null;
  busyAgentId: string | null;
  onOpenCreate: () => void;
  onOpenMcpSetup: () => void;
  onCopyToken: (token: string) => void;
  onDismissToken: () => void;
  onToggleRevoke: (agent: ExternalAgent) => void;
  onRotateToken: (agent: ExternalAgent) => void;
  onDeleteAgent: (agent: ExternalAgent) => void;
  onOpenProject: (projectId: string) => void;
}

function formatShortTime(iso: string | null | undefined): string {
  if (!iso) return '尚未连接';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

/** Clean External Agent Center showing credentials, authorized scope, and latest handover reports. */
export function AgentWorkSection({
  agents,
  projects,
  loading,
  issuedToken,
  busyAgentId,
  onOpenCreate,
  onOpenMcpSetup,
  onCopyToken,
  onDismissToken,
  onToggleRevoke,
  onRotateToken,
  onDeleteAgent,
  onOpenProject,
}: AgentWorkSectionProps) {
  const projectMap = new Map(projects.map((p) => [p.id, p.name]));
  const activeCount = agents.filter((a) => !a.revokedAt).length;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-[12.5px] text-[var(--sm-text-muted)]">
          共 {agents.length} 个外部 Agent · {activeCount} 个可用
        </span>
        <div className="flex items-center gap-2">
          <Button variant="secondary" size="sm" onClick={onOpenMcpSetup}>
            <KeyIcon size={13} />
            配置 MCP 接入
          </Button>
          <Button variant="primary" size="sm" onClick={onOpenCreate}>
            签发 Agent 凭证
          </Button>
        </div>
      </div>

      {issuedToken ? (
        <SurfaceCard className="space-y-3 border-[var(--sm-accent)] bg-[var(--sm-accent-soft)]">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <p className="text-[13px] font-semibold text-[var(--sm-text)]">
                已为「{issuedToken.agentName}」生成一次性访问令牌
              </p>
              <p className="text-[12px] text-[var(--sm-text-muted)]">
                离开或关闭后无法再次查看明文，请立即复制或前往接入指南自动填充。
              </p>
            </div>
            <div className="flex items-center gap-2">
              <Button variant="primary" size="sm" onClick={() => onCopyToken(issuedToken.token)}>
                复制令牌
              </Button>
              <Button variant="secondary" size="sm" onClick={onOpenMcpSetup}>
                前往接入指南
              </Button>
              <Button variant="ghost" size="sm" onClick={onDismissToken}>
                收起
              </Button>
            </div>
          </div>
          <code className="sm-mono block break-all rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-code)] px-3 py-2 text-[12px] text-[var(--sm-text)]">
            {issuedToken.token}
          </code>
        </SurfaceCard>
      ) : null}

      {loading ? (
        <SurfaceCard>
          <p className="text-[12.5px] text-[var(--sm-text-muted)]">正在加载外部 Agent 列表…</p>
        </SurfaceCard>
      ) : agents.length === 0 ? (
        <EmptyState
          title="还没有接入外部 Agent"
          description="为本机 Claude Code、Codex 或 Cursor 签发最小权限令牌，即可读取项目记忆、同步任务进度与交接笔记。"
          action={
            <Button variant="primary" size="sm" onClick={onOpenCreate}>
              签发第一个凭证
            </Button>
          }
        />
      ) : (
        <div className="grid grid-cols-1 gap-3.5 lg:grid-cols-2">
          {agents.map((agent) => {
            const isRevoked = Boolean(agent.revokedAt);
            const busy = busyAgentId === agent.id;
            const latest = agent.latestReport;
            const reportMeta = latest ? REPORT_STATUS_LABELS[latest.status] : null;
            const statusTone: SemanticTone = isRevoked
              ? 'error'
              : agent.lastSeenAt
                ? 'ok'
                : 'neutral';
            const statusLabel = isRevoked ? '已停用' : agent.lastSeenAt ? '已连接' : '待首次连接';

            return (
              <SurfaceCard key={agent.id} className="flex flex-col justify-between gap-3">
                <div className="space-y-2.5">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <TerminalIcon size={14} className="shrink-0 text-[var(--sm-text-muted)]" />
                        <h3 className="truncate text-[14px] font-semibold text-[var(--sm-text)]">
                          {agent.name}
                        </h3>
                        <Badge tone={statusTone}>{statusLabel}</Badge>
                      </div>
                      <p className="text-[12px] text-[var(--sm-text-muted)]">
                        {CLIENT_LABELS[agent.clientType]}
                        {agent.deviceLabel ? ` · ${agent.deviceLabel}` : ''}
                        {` · ${PERMISSION_LABELS[agent.permissionMode]}`}
                        {` · 令牌 ${agent.tokenHint}`}
                      </p>
                    </div>
                  </div>

                  {latest ? (
                    <div className="space-y-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2.5">
                      <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px]">
                        <div className="flex items-center gap-1.5">
                          {reportMeta ? (
                            <Badge tone={reportMeta.tone}>{reportMeta.label}</Badge>
                          ) : null}
                          {latest.branch ? (
                            <span className="sm-mono text-[var(--sm-text-muted)]">
                              {latest.branch}
                            </span>
                          ) : null}
                        </div>
                        <span className="sm-mono text-[var(--sm-text-muted)]">
                          {formatShortTime(latest.createdAt)}
                        </span>
                      </div>
                      <p className="text-[12.5px] leading-[1.5] text-[var(--sm-text)]">
                        {latest.summary}
                      </p>
                      {latest.handoverNote ? (
                        <p className="text-[12px] text-[var(--sm-text-muted)]">
                          交接提示：{latest.handoverNote}
                        </p>
                      ) : null}
                    </div>
                  ) : (
                    <p className="text-[12px] text-[var(--sm-text-muted)]">
                      暂无进度回报 · 最近活动：{formatShortTime(agent.lastSeenAt)}
                    </p>
                  )}
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-2.5">
                  <div className="flex flex-wrap items-center gap-1.5 text-[11.5px]">
                    {agent.allProjects ? (
                      <Badge tone="neutral">全部项目</Badge>
                    ) : agent.grants.length === 0 ? (
                      <span className="text-[var(--sm-text-muted)]">未授权任何项目</span>
                    ) : (
                      agent.grants.map((grant) => (
                        <button
                          key={grant.id}
                          type="button"
                          onClick={() => onOpenProject(grant.projectId)}
                          className="cursor-pointer rounded bg-[var(--sm-bg-well)] px-2 py-0.5 text-[11.5px] text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]"
                        >
                          {projectMap.get(grant.projectId) ?? '查看项目'}
                        </button>
                      ))
                    )}
                  </div>

                  <div className="flex items-center gap-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={busy}
                      onClick={() => onRotateToken(agent)}
                    >
                      轮换令牌
                    </Button>
                    <Button
                      variant={isRevoked ? 'secondary' : 'danger-outline'}
                      size="sm"
                      disabled={busy}
                      onClick={() => onToggleRevoke(agent)}
                    >
                      {isRevoked ? (
                        '恢复启用'
                      ) : (
                        <>
                          <ShieldIcon size={11} />
                          停用
                        </>
                      )}
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={busy}
                      onClick={() => onDeleteAgent(agent)}
                    >
                      删除
                    </Button>
                  </div>
                </div>
              </SurfaceCard>
            );
          })}
        </div>
      )}
    </div>
  );
}
