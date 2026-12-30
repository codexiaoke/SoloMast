import { listProjectIterations, type ProjectMilestone } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useApiClient } from './api-context';
import { useWorkspace } from './workspace-context';

/** One server snapshot provides the sidebar counts, overview and iteration details. */
export function useProjectPlan(projectId: string) {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  return useQuery({
    queryKey: [workspace.id, 'projects', 'iterations', projectId],
    enabled: Boolean(workspace.id && projectId),
    staleTime: 0,
    refetchOnWindowFocus: true,
    queryFn: ({ signal }) =>
      listProjectIterations({ client, path: { workspaceId: workspace.id, projectId }, signal }),
  });
}

/** Canceled commitments remain visible in history but do not depress completion. */
export function milestoneProgress(milestones: readonly Pick<ProjectMilestone, 'status'>[]) {
  const total = milestones.filter((m) => m.status !== 'canceled').length;
  const done = milestones.filter((m) => m.status === 'reached').length;
  return { done, total, percent: total ? Math.round((done * 100) / total) : 0 };
}
