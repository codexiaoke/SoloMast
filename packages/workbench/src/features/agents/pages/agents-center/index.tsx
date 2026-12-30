import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { CreateModelDialog } from './dialogs/create-model-dialog';
import { CloudSessionsSection } from './sections/cloud-sessions-section';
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

/** Focused AI views: real Model Center and Cloud Sessions plus clean placeholders for unbuilt tabs. */
export function AgentsCenterPage({ initialTab = 'models' }: AgentsCenterPageProps) {
  const state = useAgentsPage(initialTab);

  return (
    <PageShell title={VIEW_TITLES[state.tab]}>
      {state.tab === 'agents' ? (
        <NotConnectedState
          title="外部 Agent 中心暂未接入"
          description="外部 Claude Code / Codex 接力回报与独立凭证管理尚未接入后端。"
          actionLabel="前往模型管理"
          onAction={() => state.setTab('models')}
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
        <NotConnectedState
          title="MCP 接入向导暂未接入"
          description="远程 MCP 凭证签发与客户端配置管理尚未接入后端。"
          actionLabel="前往云端会话"
          onAction={() => state.setTab('sessions')}
        />
      ) : null}
    </PageShell>
  );
}
