import {
  type DeviceAction,
  type DeviceHost,
  inviteDevice,
  listDevices,
  operateDevice,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { createContext, useContext } from 'react';
import { useApiClient } from '../../../core/api-context';
import { useWorkspace } from '../../../core/workspace-context';
import { useRefreshModeStore } from '../../../shared/hooks/use-refresh-mode';

// The request must reflect the privileges shown when the user initiated the operation.
export const RootAccess = createContext(false);

const key = (ws: string) => [ws, 'devices'] as const;

/** The shell and the device page observe the same workspace registry. */
export function useDeviceInventory(workspaceId: string, live = false) {
  const client = useApiClient();
  const mode = useRefreshModeStore((s) => s.mode);
  return useQuery({
    queryKey: [...key(workspaceId), 'hosts'],
    enabled: !!workspaceId,
    queryFn: ({ signal }) => listDevices({ client, path: { workspaceId }, signal }),
    staleTime: 4000,
    refetchInterval: mode === 'manual' ? false : live && mode !== 'low_data' ? 5000 : 30000,
    refetchOnWindowFocus: mode !== 'manual',
    refetchOnReconnect: mode !== 'manual',
    retry: false,
  });
}
export function useInvitation() {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  return useMutation({
    mutationFn: () => inviteDevice({ client, path: { workspaceId: workspace.id } }),
    gcTime: 0,
    retry: false,
  });
}
export function useInspect(
  deviceId: string,
  action: DeviceAction['action'],
  target = '',
  enabled = true,
) {
  return useInspection(deviceId, action, target, enabled, useContext(RootAccess));
}

/** Reads a directory using the privileges reported by the selected host. */
export function useDeviceDirectory(device: DeviceHost, target: string) {
  return useInspection(
    device.id,
    'files',
    target,
    device.online && !device.paused,
    device.rootAccess,
  );
}

function useInspection(
  deviceId: string,
  action: DeviceAction['action'],
  target: string,
  enabled: boolean,
  rootAccess: boolean,
) {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  return useQuery({
    queryKey: [...key(workspace.id), deviceId, action, target, rootAccess],
    enabled,
    queryFn: ({ signal }) =>
      operateDevice({
        client,
        signal,
        path: { workspaceId: workspace.id, deviceId },
        body: { action, target, rootAccess },
      }),
    retry: false,
    gcTime: 0,
    staleTime: 0,
    refetchInterval: ['services', 'processes', 'ports'].includes(action)
      ? 10000
      : action === 'terminals'
        ? 4000
        : false,
  });
}
export function useDeviceAction(deviceId: string) {
  const client = useApiClient();
  const rootAccess = useContext(RootAccess);
  const cache = useQueryClient();
  const { workspace } = useWorkspace();
  return useMutation({
    mutationFn: (body: DeviceAction) =>
      operateDevice({
        client,
        path: { workspaceId: workspace.id, deviceId },
        body: { ...body, rootAccess },
      }),
    retry: false,
    gcTime: 0,
    onSuccess: (_, body) => {
      if (body.action === 'read' || body.action === 'download' || body.action === 'fileRevision')
        return;
      const group = body.action.startsWith('terminal')
        ? 'terminals'
        : ['start', 'stop', 'restart'].includes(body.action)
          ? 'services'
          : 'files';
      // Refresh the two affected parents only. Expanded sibling folders keep their own queries.
      if (group === 'files' && body.action !== 'revoke') {
        const dirs = new Set(
          [body.target, body.destination]
            .filter((p): p is string => !!p)
            .map((p) => p.split('/').slice(0, -1).join('/') || (p.startsWith('/') ? '/' : '')),
        );
        return cache.invalidateQueries({
          queryKey: [...key(workspace.id), deviceId, 'files'],
          predicate: (query) => dirs.has(String(query.queryKey[4])),
        });
      }
      // Revocation also removes the device from the shell registry.
      return cache.invalidateQueries({
        queryKey:
          body.action === 'revoke' ? key(workspace.id) : [...key(workspace.id), deviceId, group],
      });
    },
  });
}
