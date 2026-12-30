import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type BackupSnapshotRecord,
  type LogEntryRecord,
  readPlatformV1Dataset,
  updatePlatformV1Dataset,
} from '../../../core/platform-store';
import {
  type HostResourcePoint,
  type LatencyPoint,
  readWorkbenchDataset,
} from '../../../core/workbench-store';
import { observabilityKeys } from './query-keys';

export interface ObservabilityHubPayload {
  latencySeries: LatencyPoint[];
  hostResources: HostResourcePoint[];
  logs: LogEntryRecord[];
  backups: BackupSnapshotRecord[];
  collectionMode: 'compact' | 'standard';
  adaptiveGuardPct: number;
}

/** Fetches workspace monitoring series, redacted logs, backups, and adaptive protection policy. */
export function useObservabilityHub(workspaceId: string) {
  return useQuery<ObservabilityHubPayload>({
    queryKey: observabilityKeys.hub(workspaceId),
    queryFn: async () => {
      const wb = readWorkbenchDataset();
      const plat = readPlatformV1Dataset();
      return {
        latencySeries: wb.latencySeries,
        hostResources: wb.hostResources,
        logs: plat.logs,
        backups: plat.backups,
        collectionMode: plat.collectionMode,
        adaptiveGuardPct: plat.adaptiveGuardPct,
      };
    },
  });
}

/** Switches host telemetry collection granularity between compact and standard modes. */
export function useSetCollectionMode(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (mode: 'compact' | 'standard') => {
      updatePlatformV1Dataset((draft) => {
        draft.collectionMode = mode;
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: observabilityKeys.hub(workspaceId) });
    },
  });
}

/** Triggers a manual verified backup snapshot (project DB or panel restore point). */
export function useCreateManualBackup(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (kind: 'project_db' | 'panel_restore_point') => {
      updatePlatformV1Dataset((draft) => {
        draft.backups.unshift({
          id: `bkp_01j8${Math.random().toString(36).slice(2, 6)}`,
          target:
            kind === 'panel_restore_point'
              ? 'SoloMast 主面板手动恢复点'
              : 'MailPulse 生产库手动快照',
          kind,
          storage: kind === 'panel_restore_point' ? '仅本地恢复点' : '本地 + S3',
          sizeLabel: kind === 'panel_restore_point' ? '64 MB' : '185 MB',
          createdAt: '刚刚',
          checksum: `sha256:${Math.random().toString(16).slice(2, 6)}…9c1a`,
          verified: true,
          note:
            kind === 'panel_restore_point'
              ? '本机 CLI 可随时回滚主面板，不影响已运行业务容器。'
              : '已通过 SHA-256 校验并加密归档至 S3。',
        });
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: observabilityKeys.hub(workspaceId) });
    },
  });
}
