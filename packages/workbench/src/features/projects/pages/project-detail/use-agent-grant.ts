import {
  type ExternalAgent,
  formatApiError,
  isApiClientError,
  type UpsertAgentProjectGrantRequest,
} from '@solomast/api-client';
import {
  useDeleteAgentProjectGrant,
  useUpsertAgentProjectGrant,
} from '../../../../core/agents-api';
import { useToastStore } from '../../../../shared/hooks/use-toast';

export function useAgentGrant(agent: ExternalAgent, projectId: string, onClose: () => void) {
  const save = useUpsertAgentProjectGrant(agent.workspaceId);
  const remove = useDeleteAgentProjectGrant(agent.workspaceId);
  const show = useToastStore((s) => s.show);
  const target = { projectId, agentId: agent.id };

  function success(message: string) {
    onClose();
    show(message);
  }

  return {
    savingGrant: save.isPending || remove.isPending,
    saveError: grantError(save.error),
    removeError: grantError(remove.error),
    resetRemove: remove.reset,
    submit: (body: UpsertAgentProjectGrantRequest) =>
      save.mutate(
        { ...target, body },
        {
          onSuccess: () => success(body.grantId ? '已保存项目授权' : '已授权本项目'),
        },
      ),
    revoke: () =>
      remove.mutate(target, { onSuccess: () => success('已撤回该 Agent 在本项目的权限') }),
  };
}

function grantError(error: unknown) {
  if (!error) return '';
  if (isApiClientError(error) && error.code === 'AGENT_GRANT_NOT_FOUND') {
    return '这条授权已失效，请刷新页面后查看当前授权。';
  }
  return formatApiError(error, '未能更新项目授权，请重试。');
}
