import {
  type ConfigChange,
  type ConfigCredential,
  type ConfigEntry,
  type ConfigIssued,
  changeConfiguration,
  configurationCredential,
  configurationHistory,
  isApiClientError,
  listConfigurations,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useApiClient } from '../../../../core/api-context';
import { useWorkspace } from '../../../../core/workspace-context';

export function message(error: unknown) {
  if (!error) return '';
  const errors: Record<string, string> = {
    CONFIG_CHANGED: '配置或目标已变化，请重新打开并预览。',
    CONFIG_INVALID: '请检查名称、格式、取值和范围。文件最大 64 KB，内容必须符合所选格式。',
    CONFIG_SECRET: '检测到可能的明文凭证，请改用密钥或连接引用。',
    CONFIG_HTTPS: '请通过 HTTPS 或本机地址打开配置中心。',
    CONFIG_DENIED: '没有权限，或目标已变更。',
    CONFIG_PENDING_LIMIT: '请先处理已有的待审批配置。',
    CONFIG_LIMIT: '项目配置已达上限，请清理不用的配置。',
  };
  return (isApiClientError(error) && errors[error.code]) || '请求失败，请检查网络和权限后重试。';
}

function useConfigClient() {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  const path = { workspaceId: workspace.id };
  const queryKey = [workspace.id, 'configs'] as const;
  return { client, path, queryKey };
}

export function useIndex(projectId: string) {
  const { client, path, queryKey } = useConfigClient();
  return useQuery({
    queryKey: [...queryKey, 'index', projectId],
    queryFn: ({ signal }) =>
      listConfigurations({ client, path, signal, query: { projectId: projectId || undefined } }),
    gcTime: 0,
    retry: false,
    refetchInterval: 15000,
  });
}
export function useHistory(
  { projectId, environment, serviceId, name }: ConfigEntry,
  enabled: boolean,
) {
  const { client, path, queryKey } = useConfigClient();
  const query = { projectId, environment, serviceId, name };
  return useQuery({
    queryKey: [...queryKey, 'history', query],
    queryFn: ({ signal }) => configurationHistory({ client, path, signal, query }),
    gcTime: 0,
    retry: false,
    enabled,
  });
}
export function useChange() {
  const { client, path, queryKey } = useConfigClient();
  const qc = useQueryClient();
  return useMutation({
    gcTime: 0,
    networkMode: 'always',
    mutationFn: (body: ConfigChange) => changeConfiguration({ client, path, body }),
    onSuccess: async (result) => {
      // A workspace or parent override may change every selected service.
      if (result.state !== 'preview') await qc.invalidateQueries({ queryKey });
    },
    onError: () => void qc.invalidateQueries({ queryKey }),
  });
}

export function useReader(onIssue: (data: ConfigIssued) => void) {
  const { client, path, queryKey } = useConfigClient();
  const qc = useQueryClient();
  return useMutation({
    gcTime: 0,
    networkMode: 'always',
    mutationFn: async (body: ConfigCredential) => {
      // Keep the one-time bearer out of TanStack's mutation cache.
      const data = await configurationCredential({ client, path, body });
      if (data.token) onIssue(data);
    },
    onSuccess: () => qc.invalidateQueries({ queryKey }),
  });
}
