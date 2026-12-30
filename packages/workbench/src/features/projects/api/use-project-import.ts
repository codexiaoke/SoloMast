import { createProject } from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import {
  type ImportCandidateRecord,
  readPlatformV1Dataset,
  updatePlatformV1Dataset,
} from '../../../core/platform-store';
import { projectKeys } from './query-keys';

export interface ManualProjectInput {
  name: string;
  goal: string;
  repo: string;
  sourceMode: 'git' | 'local' | 'standalone';
}

/** Preview candidate discovery list until M2 host agent directory/container scanning lands. */
export function useImportCandidates(workspaceId: string) {
  return useQuery<ImportCandidateRecord[]>({
    queryKey: [...projectKeys.all(workspaceId), 'import-candidates'] as const,
    enabled: Boolean(workspaceId),
    queryFn: async () => readPlatformV1Dataset().importCandidates,
  });
}

/** Imports a preview discovered candidate by registering a real persisted project in PostgreSQL. */
export function useConfirmCandidateImport(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (candidateId: string) => {
      const candidate = readPlatformV1Dataset().importCandidates.find((c) => c.id === candidateId);
      if (!candidate) {
        return { targetProjectId: '', merged: false };
      }

      const created = await createProject({
        client,
        path: { workspaceId },
        body: {
          name: candidate.name,
          summary: `通过「${candidate.sourceKind}」登记（${candidate.location}）`,
          repoUrl: candidate.location.startsWith('http') ? candidate.location : undefined,
          stage: 'planning',
        },
      });

      updatePlatformV1Dataset((draft) => {
        const target = draft.importCandidates.find((c) => c.id === candidateId);
        if (target) target.imported = true;
      });
      return { targetProjectId: created.id, merged: false };
    },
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
