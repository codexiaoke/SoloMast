import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type AgentHubRecord,
  type ModelProviderRecord,
  readPlatformV1Dataset,
  updatePlatformV1Dataset,
} from '../../../core/platform-store';
import { updateWorkbenchDataset } from '../../../core/workbench-store';
import { agentsKeys } from './query-keys';

export interface AgentsCenterPayload {
  agents: AgentHubRecord[];
  providers: ModelProviderRecord[];
}

/** Fetches workspace-scoped external Agent reports, cloud Harness state, and model providers. */
export function useAgentsCenter(workspaceId: string) {
  return useQuery<AgentsCenterPayload>({
    queryKey: agentsKeys.center(workspaceId),
    queryFn: async () => {
      const data = readPlatformV1Dataset();
      return { agents: data.agentHub, providers: data.modelProviders };
    },
  });
}

/** Manually switches the default cloud Harness model provider without silent auto-fallback. */
export function useSelectDefaultModel(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ providerId, model }: { providerId: string; model?: string }) => {
      updatePlatformV1Dataset((draft) => {
        for (const provider of draft.modelProviders) {
          provider.isDefault = provider.id === providerId;
          if (provider.id === providerId && model) {
            provider.activeModel = model;
          }
        }
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: agentsKeys.center(workspaceId) });
    },
  });
}

/** Probes model provider connectivity and refreshes observed latency telemetry. */
export function useProbeModelProvider(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (providerId: string) => {
      updatePlatformV1Dataset((draft) => {
        const target = draft.modelProviders.find((p) => p.id === providerId);
        if (!target) return;
        target.status = 'connected';
        target.latencyMs = Math.max(120, Math.round(target.latencyMs * 0.92));
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: agentsKeys.center(workspaceId) });
    },
  });
}

/** Emergency-revokes or restores an Agent token and writes an audit record to Operation Timeline. */
export function useToggleAgentHubState(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ agentId, revoke }: { agentId: string; revoke: boolean }) => {
      let agentName = '';
      let device = '';
      let projectId = 'prj_01j8m2p';
      let projectName = '';
      updatePlatformV1Dataset((draft) => {
        const agent = draft.agentHub.find((a) => a.id === agentId);
        if (!agent) return;
        agentName = agent.name;
        device = agent.device;
        projectId = agent.projectId;
        projectName = agent.projectName;
        agent.state = revoke ? 'revoked' : 'active';
        agent.expiry = revoke ? '已紧急吊销 · 凭证立即失效' : '临时授权 · 已恢复 30 分钟';
      });
      if (agentName) {
        updateWorkbenchDataset((draft) => {
          draft.timeline.unshift({
            id: `evt_01j8${Math.random().toString(36).slice(2, 6)}`,
            dateGroup: '今天 · 2026-12-29',
            time: '刚刚',
            opId: `opr_01j8${Math.random().toString(36).slice(2, 6)}`,
            title: revoke
              ? `在 Agent 工作中心紧急吊销 ${agentName}（${device}）凭证`
              : `恢复 ${agentName}（${device}）受限临时凭证`,
            type: 'security',
            result: 'ok',
            resultLabel: revoke ? '已撤权' : '已恢复',
            projectId,
            projectName,
            device,
            actor: '小克',
            member: '小克',
            redactedPayload: `${revoke ? 'REVOKE' : 'RESTORE'} agent=${agentId} device=${device}`,
            chain: [
              {
                step: revoke ? '独立 Token 吊销' : '重新签发临时 Token',
                status: 'ok',
                time: '刚刚',
                detail: '不影响其他外部 Agent 与管理员会话',
              },
            ],
          });
        });
      }
    },
    onSuccess: () => {
      // Cross-module invalidation keeps Operation Timeline audit feed synchronized.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}
