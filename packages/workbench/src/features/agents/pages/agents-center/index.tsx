import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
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
  const {
    tab,
    agents,
    providers,
    handleSetDefaultModel,
    handleProbeProvider,
    handleToggleAgent,
    openProject,
    compressSession,
    copySnippet,
  } = useAgentsPage(initialTab);

  const staleCount = agents.filter((a) => a.state === 'stale').length;

  return (
    <PageShell
      title={VIEW_TITLES[tab]}
      actions={
        tab === 'agents' && staleCount > 0 ? (
          <Badge tone="warn">{staleCount} 个待核实</Badge>
        ) : undefined
      }
    >
      {tab === 'agents' ? (
        <AgentWorkSection
          agents={agents}
          onToggleRevoke={handleToggleAgent}
          onOpenProject={openProject}
        />
      ) : null}

      {tab === 'sessions' ? <CloudSessionsSection onCompressSession={compressSession} /> : null}

      {tab === 'models' ? (
        <ModelCenterSection
          providers={providers}
          onSelectDefault={handleSetDefaultModel}
          onProbe={handleProbeProvider}
        />
      ) : null}

      {tab === 'mcp' ? <McpSetupSection onCopy={copySnippet} /> : null}
    </PageShell>
  );
}
