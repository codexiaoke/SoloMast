import {
  type AiModel,
  type CreateAiModelRequest,
  formatApiError,
  type ProbeAiModelResponse,
} from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useAgentSecretOptions,
  useAIModels,
  useAIUsageSummary,
  useCompactHarnessSession,
  useCreateAIModel,
  useCreateHarnessSession,
  useDeleteAIModel,
  useExternalAgentsPreview,
  useHarnessSessionDetail,
  useHarnessSessions,
  useProbeAIModel,
  useSendHarnessMessage,
  useSwitchHarnessModel,
  useToggleAgentHubState,
  useUpdateAIModel,
} from '../../api/use-agents-center';

export type AgentsCenterTab = 'agents' | 'sessions' | 'models' | 'mcp';

/** Orchestrates real AI Models, Cloud Harness Sessions, and preview external Agents/MCP views. */
export function useAgentsPage(initialTab: AgentsCenterTab = 'agents') {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTabState] = useState<AgentsCenterTab>(initialTab);
  const [createModelOpen, setCreateModelOpen] = useState(false);
  const [probingModelId, setProbingModelId] = useState<string | null>(null);
  const [probeResults, setProbeResults] = useState<Record<string, ProbeAiModelResponse>>({});
  const [selectedSessionId, setSelectedSessionId] = useState('');

  const externalAgents = useExternalAgentsPreview(workspace.id);
  const toggleAgentState = useToggleAgentHubState(workspace.id);

  const modelsQuery = useAIModels(workspace.id);
  const usageQuery = useAIUsageSummary(workspace.id);
  const secretsQuery = useAgentSecretOptions(workspace.id);
  const createModel = useCreateAIModel(workspace.id);
  const updateModel = useUpdateAIModel(workspace.id);
  const deleteModel = useDeleteAIModel(workspace.id);
  const probeModel = useProbeAIModel(workspace.id);

  const sessionsQuery = useHarnessSessions(workspace.id);
  const effectiveSessionId = selectedSessionId || sessionsQuery.data?.[0]?.id || '';
  const sessionDetailQuery = useHarnessSessionDetail(workspace.id, effectiveSessionId);
  const createSession = useCreateHarnessSession(workspace.id);
  const sendMessage = useSendHarnessMessage(workspace.id);
  const switchModel = useSwitchHarnessModel(workspace.id);
  const compactSession = useCompactHarnessSession(workspace.id);

  // Sync active tab whenever the contextual L2 sidebar navigates to a different AI sub-view.
  useEffect(() => {
    setTabState(initialTab);
  }, [initialTab]);

  const setTab = (next: AgentsCenterTab) => {
    setTabState(next);
    void navigate({ to: '/agents', search: { tab: next }, replace: true });
  };

  const handleCreateModel = (body: CreateAiModelRequest) => {
    createModel.mutate(body, {
      onSuccess: (created) => {
        setCreateModelOpen(false);
        showToast(`已注册模型「${created.name}」（${created.modelName}）`);
      },
      onError: (err) => showToast(formatApiError(err, '注册模型失败')),
    });
  };

  const handleToggleModelEnabled = (model: AiModel) => {
    updateModel.mutate(
      { modelId: model.id, body: { enabled: !model.enabled } },
      {
        onSuccess: (updated) =>
          showToast(updated.enabled ? `已启用「${updated.name}」` : `已停用「${updated.name}」`),
        onError: (err) => showToast(formatApiError(err, '更新模型状态失败')),
      },
    );
  };

  const handleProbeModel = (model: AiModel) => {
    setProbingModelId(model.id);
    probeModel.mutate(model.id, {
      onSuccess: (res) => {
        setProbeResults((prev) => ({ ...prev, [model.id]: res }));
        showToast(
          res.ok
            ? `${model.name} 连通正常（${res.latencyMs}ms）`
            : `${model.name} 探测异常：${res.message}`,
        );
      },
      onError: (err) => showToast(formatApiError(err, '连通测试失败')),
      onSettled: () => setProbingModelId(null),
    });
  };

  const handleDeleteModel = (model: AiModel) => {
    deleteModel.mutate(model.id, {
      onSuccess: () => showToast(`已删除模型「${model.name}」`),
      onError: (err) => showToast(formatApiError(err, '删除模型失败')),
    });
  };

  const handleCreateSession = (modelId: string, title: string) => {
    createSession.mutate(
      { modelId, title },
      {
        onSuccess: (created) => {
          setSelectedSessionId(created.id);
          showToast(`已创建私有会话「${created.title}」`);
        },
        onError: (err) => showToast(formatApiError(err, '创建会话失败')),
      },
    );
  };

  const handleSendMessage = (sessionId: string, content: string, pinned: boolean) => {
    sendMessage.mutate(
      { sessionId, body: { content, pinned } },
      {
        onSuccess: (res) => {
          if (res.autoCompacted) {
            showToast('上下文超过阈值，已自动压缩早期未钉选消息');
          }
        },
        onError: (err) => showToast(formatApiError(err, '发送消息失败')),
      },
    );
  };

  const handleSwitchSessionModel = (sessionId: string, modelId: string) => {
    switchModel.mutate(
      { sessionId, modelId },
      {
        onSuccess: () => showToast('已手动切换会话模型并保留全部历史'),
        onError: (err) => showToast(formatApiError(err, '切换模型失败')),
      },
    );
  };

  const handleCompactSession = (sessionId: string) => {
    compactSession.mutate(
      { sessionId, keepRecentMessages: 4 },
      {
        onSuccess: () => showToast('已完成上下文压缩，原消息历史仍完整保留'),
        onError: (err) => showToast(formatApiError(err, '压缩上下文失败')),
      },
    );
  };

  const handleToggleAgent = (agentId: string, agentName: string, revoke: boolean) => {
    toggleAgentState.mutate(
      { agentId, revoke },
      {
        onSuccess: () =>
          showToast(revoke ? `已吊销预览凭证 ${agentName}` : `已恢复预览凭证 ${agentName}`),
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
    agents: externalAgents.data ?? [],
    models: modelsQuery.data ?? [],
    loadingModels: modelsQuery.isLoading,
    usage: usageQuery.data,
    secrets: secretsQuery.data ?? [],
    createModelOpen,
    setCreateModelOpen,
    creatingModel: createModel.isPending,
    probingModelId,
    probeResults,
    sessions: sessionsQuery.data ?? [],
    loadingSessions: sessionsQuery.isLoading,
    selectedSessionId: effectiveSessionId,
    setSelectedSessionId,
    sessionDetail: sessionDetailQuery.data,
    loadingSessionDetail: sessionDetailQuery.isLoading,
    creatingSession: createSession.isPending,
    sendingMessage: sendMessage.isPending,
    compactingSession: compactSession.isPending,
    handleCreateModel,
    handleToggleModelEnabled,
    handleProbeModel,
    handleDeleteModel,
    handleCreateSession,
    handleSendMessage,
    handleSwitchSessionModel,
    handleCompactSession,
    handleToggleAgent,
    openProject,
    copySnippet: (label: string) => showToast(`已复制 ${label} 接入配置模板（令牌占位已脱敏）`),
  };
}
