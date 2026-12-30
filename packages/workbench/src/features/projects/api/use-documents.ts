import { getProjectDocument, listProjectDocuments } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useApiClient } from '../../../core/api-context';

export function useDocuments(workspaceId: string, projectId: string, term = '') {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'projects', 'documents', projectId, 'index', term],
    enabled: Boolean(workspaceId && projectId),
    staleTime: 0,
    refetchOnWindowFocus: true,
    queryFn: async ({ signal }) =>
      (
        await listProjectDocuments({
          client,
          path: { workspaceId, projectId },
          query: { q: term || undefined },
          signal,
        })
      ).items,
  });
}

export function useDocument(
  workspaceId: string,
  projectId: string,
  documentId: string,
  version?: number,
) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'projects', 'documents', projectId, documentId, version ?? 'current'],
    enabled: Boolean(workspaceId && projectId && documentId),
    staleTime: 0,
    refetchOnWindowFocus: true,
    queryFn: ({ signal }) =>
      getProjectDocument({
        client,
        path: { workspaceId, projectId, documentId },
        query: { version },
        signal,
      }),
  });
}
