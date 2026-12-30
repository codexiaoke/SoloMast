import { PageShell } from '../../../../shared/components/layout/page-shell';
import { CreateAgentDialog } from './dialogs/create-agent-dialog';
import { CreateModelDialog } from './dialogs/create-model-dialog';
import { AgentWorkSection } from './sections/agent-work-section';
import { CloudSessionsSection } from './sections/cloud-sessions-section';
import { McpSetupSection } from './sections/mcp-setup-section';
import { ModelCenterSection } from './sections/model-center-section';
import { type AgentsCenterTab, useAgentsPage } from './use-agents-page';

const VIEW_TITLES: Record<AgentsCenterTab, string> = {
  agents: 'Agent 中心',
  sessions: '云端会话',
  models: '模型管理',
  mcp: 'MCP 接入',
};

export interface AgentsCenterPageProps {
  initialTab?: AgentsCenterTab;
}

/** Unified AI workspace hosting Model Center, Cloud Sessions, External Agent Center, and Remote MCP Setup. */
export function AgentsCenterPage({ initialTab = 'models' }: AgentsCenterPageProps) {
  const state = useAgentsPage(initialTab);

  return (
    <PageShell title={VIEW_TITLES[state.tab]}>
      {state.tab === 'agents' ? (
        <AgentWorkSection
          agents={state.externalAgents}
          projects={state.projects}
          loading={state.loadingAgents}
          issuedToken={state.issuedToken}
          busyAgentId={state.busyAgentId}
          onOpenCreate={() => state.setCreateAgentOpen(true)}
          onOpenMcpSetup={() => state.setTab('mcp')}
          onCopyToken={(token) => state.handleCopyText('访问令牌', token)}
          onDismissToken={() => state.setIssuedToken(null)}
          onToggleRevoke={state.handleToggleRevokeAgent}
          onRotateToken={state.handleRotateAgentToken}
          onDeleteAgent={state.handleDeleteAgent}
          onOpenProject={state.handleOpenProject}
        />
      ) : null}

      {state.tab === 'sessions' ? (
        <CloudSessionsSection
          models={state.models}
          sessions={state.sessions}
          selectedSessionId={state.selectedSessionId}
          sessionDetail={state.sessionDetail}
          loadingList={state.loadingSessions}
          loadingDetail={state.loadingSessionDetail}
          creatingSession={state.creatingSession}
          sendingMessage={state.sendingMessage}
          compactingSession={state.compactingSession}
          onSelectSession={state.setSelectedSessionId}
          onCreateSession={state.handleCreateSession}
          onSendMessage={state.handleSendMessage}
          onSwitchModel={state.handleSwitchSessionModel}
          onCompactSession={state.handleCompactSession}
        />
      ) : null}

      {state.tab === 'models' ? (
        <>
          <ModelCenterSection
            models={state.models}
            usage={state.usage}
            loading={state.loadingModels}
            probingModelId={state.probingModelId}
            probeResults={state.probeResults}
            onOpenCreateModel={() => state.setCreateModelOpen(true)}
            onToggleEnabled={state.handleToggleModelEnabled}
            onProbe={state.handleProbeModel}
            onDelete={state.handleDeleteModel}
          />
          <CreateModelDialog
            open={state.createModelOpen}
            submitting={state.creatingModel}
            secrets={state.secrets}
            onClose={() => state.setCreateModelOpen(false)}
            onSubmit={state.handleCreateModel}
          />
        </>
      ) : null}

      {state.tab === 'mcp' ? (
        <McpSetupSection
          agents={state.externalAgents}
          issuedToken={state.issuedToken}
          onCopy={state.handleCopyText}
          onOpenCreateAgent={() => state.setCreateAgentOpen(true)}
        />
      ) : null}

      <CreateAgentDialog
        open={state.createAgentOpen}
        submitting={state.creatingAgent}
        projects={state.projects}
        onClose={() => state.setCreateAgentOpen(false)}
        onSubmit={state.handleCreateAgent}
      />
    </PageShell>
  );
}
