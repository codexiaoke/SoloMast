import {
  type CreateExternalAgentRequest,
  type ExternalAgent,
  formatApiError,
} from '@solomast/api-client';
import { useState } from 'react';
import {
  useCreateExternalAgent,
  useDeleteExternalAgent,
  useRestoreExternalAgent,
  useRevokeExternalAgent,
  useRotateExternalAgentToken,
} from '../../../../core/agents-api';
import { useToastStore } from '../../../../shared/hooks/use-toast';

export interface CredentialAction {
  title: string;
  agent: ExternalAgent;
  warning: string;
  run: () => void;
}

export function useAgentCredentials(workspaceId: string) {
  const createAgent = useCreateExternalAgent(workspaceId);
  const rotate = useRotateExternalAgentToken(workspaceId);
  const revoke = useRevokeExternalAgent(workspaceId);
  const restore = useRestoreExternalAgent(workspaceId);
  const remove = useDeleteExternalAgent(workspaceId);
  const show = useToastStore((s) => s.show);
  const [pending, setPending] = useState<CredentialAction | null>(null);
  const [issued, setIssued] = useState<{ agent: ExternalAgent; token: string } | null>(null);
  const onError = (err: unknown) => show(formatApiError(err, '凭证操作失败'));
  const onSuccess = () => {
    setPending(null);
    show('凭证已更新');
  };
  function create(body: CreateExternalAgentRequest, close: () => void) {
    createAgent.mutate(body, {
      onError,
      onSuccess: (res) => {
        setIssued(res);
        close();
        createAgent.reset();
      },
    });
  }
  function actions(agent: ExternalAgent): CredentialAction[] {
    const toggle = agent.revokedAt ? restore : revoke;
    return [
      {
        agent,
        title: agent.revokedAt ? '恢复凭证' : '停用凭证',
        warning: agent.revokedAt ? '原令牌将恢复访问权限。' : '使用该凭证的 Agent 将无法继续访问。',
        run: () => toggle.mutate(agent.id, { onSuccess, onError }),
      },
      {
        agent,
        title: '轮换令牌',
        warning: agent.revokedAt
          ? '轮换会重新启用凭证，旧令牌立即失效。'
          : '旧令牌立即失效，需要重新配置客户端。',
        run: () =>
          rotate.mutate(agent.id, {
            onError,
            onSuccess: (res) => {
              setIssued(res);
              rotate.reset();
              setPending(null);
            },
          }),
      },
      {
        agent,
        title: '删除凭证',
        warning: '该 Agent 的全部授权和历史回报将永久删除。',
        run: () => remove.mutate(agent.id, { onSuccess, onError }),
      },
    ];
  }
  return {
    pending,
    setPending,
    issued,
    dismiss: () => setIssued(null),
    actions,
    create,
    creating: createAgent.isPending,
    saving: rotate.isPending || remove.isPending || restore.isPending || revoke.isPending,
  };
}
