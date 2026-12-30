import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useAgentsCenter,
  useProbeModelProvider,
  useSelectDefaultModel,
  useToggleAgentHubState,
} from '../../api/use-agents-center';

export type AgentsCenterTab = 'agents' | 'sessions' | 'models' | 'mcp';

/** Orchestrates Agent Work Center, Cloud Harness sessions, Models, and MCP/CLI onboarding. */
export function useAgentsPage(initialTab: AgentsCenterTab = 'agents') {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTabState] = useState<AgentsCenterTab>(initialTab);
  const center = useAgentsCenter(workspace.id);
  const selectDefaultModel = useSelectDefaultModel(workspace.id);
  const probeProvider = useProbeModelProvider(workspace.id);
  const toggleAgentState = useToggleAgentHubState(workspace.id);

  // Sync active tab whenever the contextual L2 sidebar navigates to a different AI sub-view.
  useEffect(() => {
    setTabState(initialTab);
  }, [initialTab]);

  const setTab = (next: AgentsCenterTab) => {
    setTabState(next);
    void navigate({ to: '/agents', search: { tab: next }, replace: true });
  };

  const handleSetDefaultModel = (providerId: string, providerName: string, model?: string) => {
    selectDefaultModel.mutate(
      { providerId, model },
      {
        onSuccess: () =>
          showToast(`已手动切换默认云端模型：${providerName}${model ? ` · ${model}` : ''}`),
      },
    );
  };

  const handleProbeProvider = (providerId: string, providerName: string) => {
    probeProvider.mutate(providerId, {
      onSuccess: () => showToast(`${providerName} 连通测试通过`),
    });
  };

  const handleToggleAgent = (agentId: string, agentName: string, revoke: boolean) => {
    toggleAgentState.mutate(
      { agentId, revoke },
      {
        onSuccess: () => {
          showToast(
            revoke ? `已紧急吊销 ${agentName} 独立凭证` : `已恢复 ${agentName} 临时授权`,
            revoke
              ? {
                  actionLabel: '撤销',
                  onAction: () => toggleAgentState.mutate({ agentId, revoke: false }),
                }
              : undefined,
          );
        },
      },
    );
  };

  const openProject = (projectId: string) => {
    void navigate({
      to: '/projects/$projectId',
      params: { projectId },
      search: { tab: 'handover' },
    });
  };

  return {
    tab,
    setTab,
    agents: center.data?.agents ?? [],
    providers: center.data?.providers ?? [],
    handleSetDefaultModel,
    handleProbeProvider,
    handleToggleAgent,
    openProject,
    compressSession: (title: string) => showToast(`已完成「${title.slice(0, 18)}」上下文压缩`),
    copySnippet: (label: string) => showToast(`已复制 ${label} 接入配置模板（令牌占位已脱敏）`),
  };
}
