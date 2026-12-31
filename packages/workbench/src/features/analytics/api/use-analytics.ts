import {
  getAnalyticsOverview,
  getProjectAnalyticsSource,
  getProjectAnalyticsSummary,
  rotateProjectAnalyticsKey,
  type UpdateAnalyticsSourceRequest,
  updateProjectAnalyticsSource,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';

export const ANA_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export function useAnalyticsOverview(workspaceId: string, days: number) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'analytics', 'overview', days],
    queryFn: () => getAnalyticsOverview({ client, path: { workspaceId }, query: { days } }),
    enabled: Boolean(workspaceId),
  });
}

export function useProjectAnalyticsSummary(workspaceId: string, projectId: string, days: number) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'analytics', 'summary', projectId, days],
    queryFn: () =>
      getProjectAnalyticsSummary({
        client,
        path: { workspaceId, projectId },
        query: { days },
      }),
    enabled: Boolean(workspaceId && projectId),
  });
}

export function useProjectAnalyticsSource(
  workspaceId: string,
  projectId: string,
  enabled: boolean,
) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'analytics', 'source', projectId],
    queryFn: () =>
      getProjectAnalyticsSource({
        client,
        path: { workspaceId, projectId },
      }),
    enabled: Boolean(workspaceId && projectId && enabled),
  });
}

export function useAnalyticsSourceMutations(workspaceId: string) {
  const client = useApiClient();
  const qc = useQueryClient();
  const invalidate = (projectId: string) => {
    void qc.invalidateQueries({ queryKey: [workspaceId, 'analytics'] });
    void qc.invalidateQueries({ queryKey: [workspaceId, 'analytics', 'source', projectId] });
  };

  const updateSourceMut = useMutation({
    mutationFn: ({ projectId, body }: { projectId: string; body: UpdateAnalyticsSourceRequest }) =>
      updateProjectAnalyticsSource({ client, path: { workspaceId, projectId }, body }),
    onSuccess: (_res, vars) => invalidate(vars.projectId),
  });

  const rotateKeyMut = useMutation({
    mutationFn: (projectId: string) =>
      rotateProjectAnalyticsKey({ client, path: { workspaceId, projectId } }),
    onSuccess: (_res, projectId) => invalidate(projectId),
  });

  return { updateSourceMut, rotateKeyMut };
}
