import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { PreviewDataBanner } from '../../../../shared/components/ui/preview-banner';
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

/** Focused AI views driven cleanly by the L2 contextual sidebar with zero duplicate page tabs. */
export function AgentsCenterPage({ initialTab = 'agents' }: AgentsCenterPageProps) {
  const state = useAgentsPage(initialTab);
  const staleCount = state.agents.filter((a) => a.state === 'stale').length;

  return (
    <PageShell
      title={VIEW_TITLES[state.tab]}
      actions={
        state.tab === 'agents' && staleCount > 0 ? (
          <Badge tone="warn">{staleCount} 个待核实</Badge>
        ) : undefined
      }
    >
      {state.tab === 'agents' ? (
        <div className="space-y-3">
          <PreviewDataBanner
            milestone="外部 MCP / CLI Agent 接力与独立凭证将在 M4（B12–B13）接入后端"
            detail="「云端会话」与「模型管理」已接通真实 PostgreSQL 与 SSE"
          />
          <AgentWorkSection
            agents={state.agents}
            onToggleRevoke={state.handleToggleAgent}
            onOpenProject={state.openProject}
          />
        </div>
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
        <div className="space-y-3">
          <PreviewDataBanner
            milestone="外部 MCP Token 签发与配置将在 M4（B12）接入真实后端"
            detail="当前展示标准接入配置模板预览"
          />
          <McpSetupSection onCopy={state.copySnippet} />
        </div>
      ) : null}
    </PageShell>
  );
}
