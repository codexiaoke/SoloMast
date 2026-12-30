import { PageShell } from '../../../../shared/components/layout/page-shell';
import { CreateModelDialog } from './dialogs/create-model-dialog';
import { CloudSessionsSection } from './sections/cloud-sessions-section';
import { ModelCenterSection } from './sections/model-center-section';
import { type AgentsCenterTab, useAgentsPage } from './use-agents-page';

const VIEW_TITLES: Record<AgentsCenterTab, string> = {
  sessions: '云端会话',
  models: '模型管理',
};

export interface AgentsCenterPageProps {
  initialTab?: AgentsCenterTab;
}

/** Platform Harness sessions and model management. */
export function AgentsCenterPage({ initialTab = 'models' }: AgentsCenterPageProps) {
  const state = useAgentsPage(initialTab);

  return (
    <PageShell title={VIEW_TITLES[state.tab]}>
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
    </PageShell>
  );
}
