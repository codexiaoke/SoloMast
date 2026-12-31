import {
  type CreateDistributionAppRequest,
  type CreateDistributionReleaseRequest,
  createDistributionApp,
  createDistributionRelease,
  type DistributionArch,
  type DistributionFileItem,
  type DistributionPlatform,
  deleteDistributionApp,
  deleteDistributionFile,
  deleteDistributionRelease,
  listDistributionApps,
  listDistributionReleases,
  listProjects,
  previewDistributionUpdate,
  type UpdateCheckRequest,
  type UpdateDistributionAppRequest,
  type UpdateDistributionReleaseRequest,
  updateDistributionApp,
  updateDistributionRelease,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiBaseUrl, useApiClient } from '../../../core/api-context';

export const REL_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-border-hover)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export function useDistributionApps(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'releases', 'apps'],
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listDistributionApps({ client, path: { workspaceId }, signal });
      return res.items;
    },
  });
}

export function useDistributionProjects(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'releases', 'projects'],
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listProjects({
        client,
        path: { workspaceId },
        query: { limit: 100 },
        signal,
      });
      return res.items;
    },
  });
}

export function useDistributionReleases(workspaceId: string, appId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'releases', 'list', appId],
    enabled: Boolean(workspaceId && appId),
    queryFn: async ({ signal }) => {
      const res = await listDistributionReleases({
        client,
        path: { workspaceId, appId },
        signal,
      });
      return res.items;
    },
  });
}

export function useDistributionMutations(workspaceId: string) {
  const client = useApiClient();
  const baseUrl = useApiBaseUrl();
  const qc = useQueryClient();

  const invalidate = () => {
    void qc.invalidateQueries({ queryKey: [workspaceId, 'releases'] });
  };

  const createAppMut = useMutation({
    mutationFn: (body: CreateDistributionAppRequest) =>
      createDistributionApp({ client, path: { workspaceId }, body }),
    onSuccess: invalidate,
  });

  const updateAppMut = useMutation({
    mutationFn: ({ appId, body }: { appId: string; body: UpdateDistributionAppRequest }) =>
      updateDistributionApp({ client, path: { workspaceId, appId }, body }),
    onSuccess: invalidate,
  });

  const deleteAppMut = useMutation({
    mutationFn: (appId: string) => deleteDistributionApp({ client, path: { workspaceId, appId } }),
    onSuccess: invalidate,
  });

  const createReleaseMut = useMutation({
    mutationFn: ({ appId, body }: { appId: string; body: CreateDistributionReleaseRequest }) =>
      createDistributionRelease({ client, path: { workspaceId, appId }, body }),
    onSuccess: invalidate,
  });

  const updateReleaseMut = useMutation({
    mutationFn: ({
      appId,
      releaseId,
      body,
    }: {
      appId: string;
      releaseId: string;
      body: UpdateDistributionReleaseRequest;
    }) => updateDistributionRelease({ client, path: { workspaceId, appId, releaseId }, body }),
    onSuccess: invalidate,
  });

  const deleteReleaseMut = useMutation({
    mutationFn: ({ appId, releaseId }: { appId: string; releaseId: string }) =>
      deleteDistributionRelease({ client, path: { workspaceId, appId, releaseId } }),
    onSuccess: invalidate,
  });

  const uploadFileMut = useMutation({
    mutationFn: async (input: {
      appId: string;
      releaseId: string;
      file: globalThis.File;
      platform: DistributionPlatform;
      arch: DistributionArch;
    }): Promise<DistributionFileItem> => {
      const params = new URLSearchParams({
        filename: input.file.name,
        platform: input.platform,
        arch: input.arch,
      });
      const url = `${baseUrl}/api/v1/workspaces/${workspaceId}/distributions/${input.appId}/releases/${input.releaseId}/files?${params.toString()}`;
      const resp = await fetch(url, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': input.file.type || 'application/octet-stream' },
        body: input.file,
      });
      if (!resp.ok) {
        let msg = '上传安装包失败';
        try {
          const errBody = (await resp.json()) as { message?: string };
          if (errBody.message) msg = errBody.message;
        } catch {
          // Ignore non-JSON error responses.
        }
        throw new Error(msg);
      }
      return (await resp.json()) as DistributionFileItem;
    },
    onSuccess: invalidate,
  });

  const deleteFileMut = useMutation({
    mutationFn: ({
      appId,
      releaseId,
      fileId,
    }: {
      appId: string;
      releaseId: string;
      fileId: string;
    }) => deleteDistributionFile({ client, path: { workspaceId, appId, releaseId, fileId } }),
    onSuccess: invalidate,
  });

  const previewUpdateMut = useMutation({
    mutationFn: ({ appId, body }: { appId: string; body: UpdateCheckRequest }) =>
      previewDistributionUpdate({ client, path: { workspaceId, appId }, body }),
  });

  return {
    createAppMut,
    updateAppMut,
    deleteAppMut,
    createReleaseMut,
    updateReleaseMut,
    deleteReleaseMut,
    uploadFileMut,
    deleteFileMut,
    previewUpdateMut,
  };
}
