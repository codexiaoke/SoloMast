import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';

import { useDesktopBridge } from '../../../../core/desktop-context';
import { usePanelHealth } from '../../api/use-health';

/** Coordinates data queries and desktop-only actions for the Overview home page. */
export function useHomePage() {
  const desktop = useDesktopBridge();
  const healthQuery = usePanelHealth();
  const [selectedDir, setSelectedDir] = useState<string | null>(null);

  const daemonQuery = useQuery({
    queryKey: ['desktop', 'daemon-status'],
    enabled: desktop !== null,
    queryFn: async () => {
      if (!desktop) {
        throw new Error('Desktop bridge unavailable.');
      }
      return desktop.getDaemonStatus();
    },
  });

  const handlePickProjectDir = async () => {
    if (!desktop) return;
    const res = await desktop.pickProjectDirectory();
    if (!res.canceled && res.directoryPath) {
      setSelectedDir(res.directoryPath);
    }
  };

  return {
    health: healthQuery.data,
    isLoading: healthQuery.isLoading,
    errorMessage: healthQuery.error instanceof Error ? healthQuery.error.message : null,
    refetchHealth: () => {
      void healthQuery.refetch();
    },
    isDesktop: desktop !== null,
    daemonStatus: daemonQuery.data,
    selectedDir,
    handlePickProjectDir,
  };
}
