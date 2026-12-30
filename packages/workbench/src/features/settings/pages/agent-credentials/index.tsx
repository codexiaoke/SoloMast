import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { hasProjectGrant } from '../../../../core/agent-permissions';
import { useAgentCredentialList } from '../../../../core/agents-api';
import { useWorkspace } from '../../../../core/workspace-context';
import { ArrowLeftIcon, PlusIcon, TerminalIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { ListRowsSkeleton } from '../../../../shared/components/ui/skeleton';
import { EmptyState } from '../../../../shared/components/ui/surface-card';
import { useProjectsList } from '../../../projects';
import { AgentCredentialCard } from './agent-credential-card';
import { AgentCredentialScope } from './agent-credential-scope';
import { CreateAgentDialog } from './create-agent-dialog';
import { McpSetupSection } from './mcp-setup-section';
import { useAgentCredentials } from './use-agent-credentials';

export function AgentCredentialsPage({ projectId }: { projectId?: string }) {
  const { workspace } = useWorkspace();
  // Switching workspaces must also dispose of the one-time token and open confirmations.
  return <Credentials key={workspace.id} workspaceId={workspace.id} projectId={projectId} />;
}

function Credentials({ workspaceId, projectId }: { workspaceId: string; projectId?: string }) {
  const [createOpen, setCreateOpen] = useState(false);
  const [setupOpen, setSetupOpen] = useState(false);
  const query = useAgentCredentialList(workspaceId);
  const projects = useProjectsList(workspaceId);
  const source = projects.data?.find((p) => p.id === projectId);
  const creds = useAgentCredentials(workspaceId);
  const { pending, issued } = creds;
  const agents = query.data ?? [];
  const ordered = source
    ? [...agents].sort(
        (a, b) => Number(hasProjectGrant(b, source.id)) - Number(hasProjectGrant(a, source.id)),
      )
    : agents;
  const pendingAgent = agents.find((agent) => agent.id === pending?.agent.id);
  const close = () => creds.setPending(null);
  return (
    <PageShell
      title="Agent 凭证"
      description="轮换或停用凭证会影响该 Agent 的所有授权项目。"
      maxWidthClass="max-w-[1080px]"
      actions={
        <>
          {!issued && (
            <Button
              variant="secondary"
              aria-expanded={setupOpen}
              onClick={() => setSetupOpen(!setupOpen)}
            >
              <TerminalIcon size={14} /> MCP 接入配置
            </Button>
          )}
          <Button disabled={!!issued || projects.isLoading} onClick={() => setCreateOpen(true)}>
            <PlusIcon size={14} /> 新建凭证
          </Button>
        </>
      }
    >
      {source && (
        <Link
          to="/projects/$projectId/agents"
          params={{ projectId: source.id }}
          search={{ agentView: 'access' }}
          className="inline-flex w-fit max-w-full [overflow-wrap:anywhere] items-center gap-1.5 text-[12px] text-[var(--sm-text-muted)] hover:text-[var(--sm-tint-indigo-fg)]"
        >
          <ArrowLeftIcon size={13} /> 返回「{source.name}」的项目授权
        </Link>
      )}
      {(issued || setupOpen) && (
        <McpSetupSection
          key={issued?.agent.id ?? 'setup'}
          projects={projects.data ?? []}
          projectId={source?.id}
          issued={issued}
          onDismiss={() => {
            creds.dismiss();
            setSetupOpen(false);
          }}
        />
      )}
      {query.isLoading ? (
        <ListRowsSkeleton rows={3} />
      ) : query.isError ? (
        <EmptyState
          title="凭证加载失败"
          description="请检查网络或工作空间权限。"
          action={<Button onClick={() => void query.refetch()}>重试</Button>}
        />
      ) : !agents.length ? (
        <EmptyState
          title="暂无 Agent 凭证"
          description="为电脑上的 Codex、Claude Code 或 Cursor 签发凭证后，即可通过 MCP 连接 SoloMast。"
        />
      ) : (
        ordered.map((agent) => (
          <AgentCredentialCard
            key={agent.id}
            agent={agent}
            projectId={source?.id}
            projects={projects}
            actions={creds.actions(agent)}
            disabled={!!issued || creds.saving}
            onAction={creds.setPending}
          />
        ))
      )}
      {createOpen && (
        <CreateAgentDialog
          open
          projectId={source?.id}
          projects={projects.data ?? []}
          submitting={creds.creating}
          onClose={() => setCreateOpen(false)}
          onSubmit={(body) => creds.create(body, () => setCreateOpen(false))}
        />
      )}
      {pending && pendingAgent && (
        <Modal
          open
          onClose={close}
          title={`${pending.title} · ${pendingAgent.name}`}
          footer={
            <>
              <Button variant="secondary" onClick={close}>
                取消
              </Button>
              <Button variant="danger-outline" disabled={creds.saving} onClick={pending.run}>
                确认{pending.title}
              </Button>
            </>
          }
        >
          <p className="mb-3 text-[13px] leading-relaxed">{pending.warning}</p>
          <AgentCredentialScope
            agent={pendingAgent}
            projectId={source?.id}
            query={projects}
            confirming
          />
        </Modal>
      )}
    </PageShell>
  );
}
