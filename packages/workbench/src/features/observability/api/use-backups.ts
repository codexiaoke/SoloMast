import {
  type CreateWorkspaceBackupRequest,
  createWorkspaceBackup,
  deleteWorkspaceBackup,
  getWorkspaceBackupSchedule,
  listWorkspaceBackups,
  previewWorkspaceBackupRestore,
  type UpdateWorkspaceBackupScheduleRequest,
  updateWorkspaceBackupSchedule,
  verifyWorkspaceBackup,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';

export const BKP_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export const BACKUP_SECTION_LABELS: Record<string, string> = {
  projects: '项目配置与元信息',
  work_items: '任务与里程碑',
  documents: '项目文档与规范',
  ideas: '想法池',
  feedback: '用户反馈',
  errors: '应用异常记录',
  distributions: '软件分发应用',
};

export const ALL_BACKUP_SECTIONS = Object.keys(BACKUP_SECTION_LABELS);

export function formatBackupBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function useWorkspaceBackups(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'backups', 'snapshots'],
    queryFn: async () => (await listWorkspaceBackups({ client, path: { workspaceId } })).items,
    enabled: Boolean(workspaceId),
  });
}

export function useWorkspaceBackupSchedule(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'backups', 'schedule'],
    queryFn: () => getWorkspaceBackupSchedule({ client, path: { workspaceId } }),
    enabled: Boolean(workspaceId),
  });
}

export function useWorkspaceBackupMutations(workspaceId: string) {
  const client = useApiClient();
  const qc = useQueryClient();
  const invalidate = () => void qc.invalidateQueries({ queryKey: [workspaceId, 'backups'] });

  const createMut = useMutation({
    mutationFn: (body: CreateWorkspaceBackupRequest) =>
      createWorkspaceBackup({ client, path: { workspaceId }, body }),
    onSuccess: invalidate,
  });

  const verifyMut = useMutation({
    mutationFn: (backupId: string) =>
      verifyWorkspaceBackup({ client, path: { workspaceId, backupId } }),
    onSuccess: invalidate,
  });

  const previewMut = useMutation({
    mutationFn: (backupId: string) =>
      previewWorkspaceBackupRestore({ client, path: { workspaceId, backupId } }),
  });

  const deleteMut = useMutation({
    mutationFn: (backupId: string) =>
      deleteWorkspaceBackup({ client, path: { workspaceId, backupId } }),
    onSuccess: invalidate,
  });

  const updateScheduleMut = useMutation({
    mutationFn: (body: UpdateWorkspaceBackupScheduleRequest) =>
      updateWorkspaceBackupSchedule({ client, path: { workspaceId }, body }),
    onSuccess: invalidate,
  });

  return { createMut, verifyMut, previewMut, deleteMut, updateScheduleMut };
}
