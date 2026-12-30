import {
  type CommitProjectImportItem,
  commitProjectImport,
  createProject,
  type ImportCandidateInput,
  previewProjectImport,
} from '@solomast/api-client';
import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { projectKeys } from './query-keys';

export interface ManualProjectInput {
  name: string;
  goal: string;
  repo: string;
  sourceMode: 'git' | 'local' | 'standalone';
}

/** Previews a batch of Git repository or directory candidates with server-side duplicate detection. */
export function usePreviewProjectImport(workspaceId: string) {
  const client = useApiClient();
  return useMutation({
    mutationFn: (candidates: ImportCandidateInput[]) =>
      previewProjectImport({
        client,
        path: { workspaceId },
        body: { candidates },
      }),
  });
}

/** Commits user-confirmed batch project creations and duplicate merges atomically. */
export function useCommitProjectImport(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (items: CommitProjectImportItem[]) =>
      commitProjectImport({
        client,
        path: { workspaceId },
        body: { items },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: projectKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'overview'] });
    },
  });
}

/** Registers a real project directly via POST /api/v1/workspaces/{workspaceId}/projects. */
export function useRegisterManualProject(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: ManualProjectInput) => {
      const created = await createProject({
        client,
        path: { workspaceId },
        body: {
          name: input.name.trim(),
          summary: input.goal.trim(),
          repoUrl: input.repo.trim() || undefined,
          stage: 'discovery',
          metadata: { sourceMode: input.sourceMode },
        },
      });
      return created.id;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: projectKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'overview'] });
    },
  });
}
