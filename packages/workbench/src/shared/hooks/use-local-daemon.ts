import type { DesktopBridge } from '@solomast/desktop-bridge';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { useWorkspace } from '../../core/workspace-context';

/** Keeps local views in sync with tray events, CLI changes and daemon-side expiry. */
export function useLocalDaemon(desktop: DesktopBridge | null) {
  const { workspace } = useWorkspace();
  const client = useQueryClient();
  const workspaceId = workspace.id;
  const status = useQuery({
    queryKey: [workspaceId, 'daemon', 'status'],
    queryFn: () => desktop?.daemon.getStatus() ?? null,
    enabled: !!desktop,
    refetchInterval: 5000,
    retry: false,
    gcTime: 0,
  });
  useEffect(() => {
    if (!desktop) return;
    return desktop.events.onDaemonStatusChanged(() => {
      // A tray action can remove a connection while retaining its grant.
      void client.invalidateQueries({ queryKey: [workspaceId, 'daemon'] });
    });
  }, [desktop, workspaceId, client]);
  return status;
}
