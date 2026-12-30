import { listProjectEnvironments } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useApiClient } from '../../../core/api-context';
import { useWorkspace } from '../../../core/workspace-context';

export const deploymentPageSize = 25;

export function useEnvironments(projectId: string, history?: string, offset = 0) {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  const serviceId = history && history !== 'all' ? history : undefined;
  return useQuery({
    queryKey: [workspace.id, 'projects', 'environments', projectId, serviceId, offset],
    enabled: Boolean(workspace.id && projectId),
    staleTime: 0,
    refetchOnWindowFocus: true,
    queryFn: ({ signal }) =>
      listProjectEnvironments({
        client,
        path: { workspaceId: workspace.id, projectId },
        query: { serviceId, offset },
        signal,
      }),
  });
}
