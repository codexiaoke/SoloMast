import {
  getProjectLogSource,
  listLogSources,
  listProjects,
  queryWorkspaceLogs,
  rotateProjectLogKey,
  type UpdateLogSourceRequest,
  updateProjectLogSource,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';

export const LOG_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export interface LogSearchParams {
  projectId?: string;
  level?: 'all' | 'debug' | 'info' | 'warn' | 'error' | 'fatal';
  environment?: string;
  traceId?: string;
  q?: string;
  limit?: number;
  offset?: number;
}

export function useWorkspaceLogs(workspaceId: string, params: LogSearchParams) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'logcenter', 'entries', params],
    queryFn: () =>
      queryWorkspaceLogs({
        client,
        path: { workspaceId },
        query: {
          projectId: params.projectId || undefined,
          level: params.level && params.level !== 'all' ? params.level : undefined,
          environment: params.environment || undefined,
          traceId: params.traceId || undefined,
          q: params.q || undefined,
          limit: params.limit ?? 50,
          offset: params.offset ?? 0,
        },
      }),
    enabled: Boolean(workspaceId),
  });
}

export function useLogSources(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'logcenter', 'sources'],
    queryFn: async () => (await listLogSources({ client, path: { workspaceId } })).items,
    enabled: Boolean(workspaceId),
  });
}

export function useLogProjects(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'logcenter', 'projects'],
    queryFn: async () =>
      (await listProjects({ client, path: { workspaceId }, query: { limit: 100 } })).items,
    enabled: Boolean(workspaceId),
  });
}

export function useProjectLogSource(workspaceId: string, projectId: string, enabled: boolean) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'logcenter', 'source', projectId],
    queryFn: () => getProjectLogSource({ client, path: { workspaceId, projectId } }),
    enabled: Boolean(workspaceId && projectId && enabled),
  });
}

export function useLogSourceMutations(workspaceId: string) {
  const client = useApiClient();
  const qc = useQueryClient();
  const invalidate = (projectId: string) => {
    void qc.invalidateQueries({ queryKey: [workspaceId, 'logcenter'] });
    void qc.invalidateQueries({ queryKey: [workspaceId, 'logcenter', 'source', projectId] });
  };

  const updateSourceMut = useMutation({
    mutationFn: ({ projectId, body }: { projectId: string; body: UpdateLogSourceRequest }) =>
      updateProjectLogSource({ client, path: { workspaceId, projectId }, body }),
    onSuccess: (_res, vars) => invalidate(vars.projectId),
  });

  const rotateKeyMut = useMutation({
    mutationFn: (projectId: string) =>
      rotateProjectLogKey({ client, path: { workspaceId, projectId } }),
    onSuccess: (_res, projectId) => invalidate(projectId),
  });

  return { updateSourceMut, rotateKeyMut };
}
