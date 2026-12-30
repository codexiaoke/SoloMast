import { useNavigate } from '@tanstack/react-router';
import { useEffect, useMemo, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useCreateManualBackup,
  useObservabilityHub,
  useSetCollectionMode,
} from '../../api/use-observability';

export type ObservabilityTab = 'metrics' | 'logs' | 'backups';
export type LogLevelFilter = 'ALL' | 'INFO' | 'WARN' | 'ERROR';

/** Orchestrates monitoring charts, redacted on-demand log filtering, and backup snapshots. */
export function useObservabilityPage(initialTab: ObservabilityTab = 'metrics') {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTabState] = useState<ObservabilityTab>(initialTab);
  const [logLevel, setLogLevel] = useState<LogLevelFilter>('ALL');
  const [logQuery, setLogQuery] = useState('');

  // Keep active observability sub-view synchronized with L2 contextual sidebar clicks.
  useEffect(() => {
    setTabState(initialTab);
  }, [initialTab]);

  const setTab = (next: ObservabilityTab) => {
    setTabState(next);
    void navigate({ to: '/observability', search: { tab: next }, replace: true });
  };

  const hub = useObservabilityHub(workspace.id);
  const setCollectionMode = useSetCollectionMode(workspace.id);
  const createBackup = useCreateManualBackup(workspace.id);

  const logs = hub.data?.logs ?? [];
  const filteredLogs = useMemo(() => {
    const q = logQuery.trim().toLowerCase();
    return logs.filter((entry) => {
      if (logLevel !== 'ALL' && entry.level !== logLevel) return false;
      if (!q) return true;
      return `${entry.source} ${entry.host} ${entry.message}`.toLowerCase().includes(q);
    });
  }, [logLevel, logQuery, logs]);

  const handleCollectionMode = (mode: 'compact' | 'standard') => {
    setCollectionMode.mutate(mode, {
      onSuccess: () =>
        showToast(
          mode === 'compact'
            ? '已切换为精简采集模式（60s 采样，极低内存占用）'
            : '已切换为标准采集模式（15s 采样，80% 自动降级保护）',
        ),
    });
  };

  const handleBackup = (kind: 'project_db' | 'panel_restore_point') => {
    createBackup.mutate(kind, {
      onSuccess: () =>
        showToast(
          kind === 'panel_restore_point'
            ? '已创建主面板系统恢复点（支持本机 CLI 离线恢复）'
            : '已完成数据库热备份并上传校验至 S3',
        ),
    });
  };

  return {
    tab,
    setTab,
    logLevel,
    setLogLevel,
    logQuery,
    setLogQuery,
    latencySeries: hub.data?.latencySeries ?? [],
    hostResources: hub.data?.hostResources ?? [],
    logs,
    filteredLogs,
    backups: hub.data?.backups ?? [],
    collectionMode: hub.data?.collectionMode ?? 'standard',
    handleCollectionMode,
    handleBackup,
  };
}
