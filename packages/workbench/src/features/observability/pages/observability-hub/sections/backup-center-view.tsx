import type {
  WorkspaceBackupRestorePreviewResponse,
  WorkspaceBackupStatus,
} from '@solomast/api-client';
import { useState } from 'react';

import { useWorkspace } from '../../../../../core/workspace-context';
import { PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Badge, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState, SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import {
  formatBackupBytes,
  useWorkspaceBackupMutations,
  useWorkspaceBackupSchedule,
  useWorkspaceBackups,
} from '../../../api/use-backups';
import { useLogProjects } from '../../../api/use-logs';
import { CreateBackupModal } from '../dialogs/create-backup-modal';
import { RestorePreviewDrawer } from '../dialogs/restore-preview-drawer';
import { BackupSchedulePanel } from './backup-schedule-panel';

type BackupTab = 'snapshots' | 'schedule';

const STATUS_META: Record<WorkspaceBackupStatus, { label: string; tone: SemanticTone }> = {
  ready: { label: '就绪', tone: 'neutral' },
  verified: { label: '已校验', tone: 'ok' },
  corrupted: { label: '已损坏', tone: 'error' },
};

/** Workspace & project redacted backup archive, SHA-256 verification, and restore dry-run center (PRD §8.5). */
export function BackupCenterView() {
  const { workspace } = useWorkspace();
  const showToast = useToastStore((s) => s.show);
  const [tab, setTab] = useState<BackupTab>('snapshots');
  const [createOpen, setCreateOpen] = useState(false);
  const [preview, setPreview] = useState<WorkspaceBackupRestorePreviewResponse | null>(null);

  const backupsQ = useWorkspaceBackups(workspace.id);
  const scheduleQ = useWorkspaceBackupSchedule(workspace.id);
  const projectsQ = useLogProjects(workspace.id);
  const mut = useWorkspaceBackupMutations(workspace.id);

  const snapshots = backupsQ.data ?? [];
  const verifiedCount = snapshots.filter((s) => s.status === 'verified').length;
  const totalBytes = snapshots.reduce((sum, s) => sum + s.sizeBytes, 0);

  return (
    <PageShell
      title="备份恢复"
      actions={
        <div className="flex items-center gap-2">
          <Button onClick={() => setCreateOpen(true)}>
            <PlusIcon size={14} />
            新建脱敏快照
          </Button>
          <Button size="sm" variant="ghost" onClick={() => void backupsQ.refetch()}>
            刷新
          </Button>
        </div>
      }
    >
      <div className="flex flex-wrap items-center gap-2.5 border-b border-[var(--sm-hairline)] pb-3 text-[13px]">
        <span className="font-semibold text-[var(--sm-text)]">空间备份归档</span>
        <Badge tone={scheduleQ.data?.enabled ? 'ok' : 'neutral'}>
          {scheduleQ.data?.enabled
            ? `定时策略：每 ${scheduleQ.data.intervalHours} 小时`
            : '定时策略未开启'}
        </Badge>
        <span className="text-[12.5px] text-[var(--sm-text-muted)]">
          共 {snapshots.length} 份快照（已校验 {verifiedCount}）· 总占用{' '}
          {formatBackupBytes(totalBytes)}
        </span>
      </div>

      <SegmentedControl<BackupTab>
        ariaLabel="备份视图"
        value={tab}
        options={[
          { id: 'snapshots', label: '快照归档', count: snapshots.length },
          { id: 'schedule', label: '自动备份策略' },
        ]}
        onChange={setTab}
      />

      {tab === 'snapshots' ? (
        snapshots.length === 0 ? (
          <EmptyState
            title="尚未创建空间备份快照"
            description="支持将项目、任务、文档、想法与反馈打包为标准脱敏 .tar.gz 归档，并提供 SHA-256 校验与恢复前差异预演。"
            action={
              <Button variant="secondary" onClick={() => setCreateOpen(true)}>
                立即创建首个快照
              </Button>
            }
          />
        ) : (
          <div className="overflow-x-auto border-y border-[var(--sm-hairline)]">
            <table className="w-full min-w-[740px] border-collapse text-left text-[13px]">
              <thead>
                <tr className="border-b border-[var(--sm-hairline)] text-[11.5px] text-[var(--sm-text-muted)]">
                  <th className="py-2 pr-3 font-medium">快照备注 / 范围</th>
                  <th className="px-3 py-2 font-medium">状态</th>
                  <th className="px-3 py-2 font-medium">体积与校验摘要</th>
                  <th className="px-3 py-2 font-medium">创建时间</th>
                  <th className="py-2 pl-3 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--sm-hairline)]">
                {snapshots.map((snap) => {
                  const meta = STATUS_META[snap.status];
                  return (
                    <tr key={snap.id} className="hover:bg-[var(--sm-bg-hover)]">
                      <td className="py-2.5 pr-3">
                        <div className="font-medium text-[var(--sm-text)]">{snap.label}</div>
                        <div className="text-[11.5px] text-[var(--sm-text-muted)]">
                          {snap.scope === 'project' ? '单项目' : '全空间'} ·{' '}
                          {snap.includedSections.length} 个分片
                        </div>
                      </td>
                      <td className="px-3 py-2.5">
                        <Badge tone={meta.tone}>{meta.label}</Badge>
                      </td>
                      <td className="px-3 py-2.5 font-mono text-[12px] text-[var(--sm-text-muted)]">
                        {formatBackupBytes(snap.sizeBytes)} · {snap.sha256.slice(0, 12)}…
                      </td>
                      <td className="px-3 py-2.5 font-mono text-[12px] text-[var(--sm-text-muted)]">
                        {new Date(snap.createdAt).toLocaleString()}
                      </td>
                      <td className="py-2.5 pl-3 text-right">
                        <div className="inline-flex items-center gap-1">
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={mut.verifyMut.isPending}
                            onClick={() =>
                              mut.verifyMut.mutate(snap.id, {
                                onSuccess: (res) =>
                                  showToast(
                                    res.valid
                                      ? 'SHA-256 校验通过'
                                      : `归档损坏：${res.errorMessage ?? ''}`,
                                  ),
                                onError: (err) => showToast(err.message),
                              })
                            }
                          >
                            校验
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={mut.previewMut.isPending}
                            onClick={() =>
                              mut.previewMut.mutate(snap.id, {
                                onSuccess: setPreview,
                                onError: (err) => showToast(err.message),
                              })
                            }
                          >
                            恢复预演
                          </Button>
                          <a
                            href={snap.downloadUrl}
                            className="inline-flex h-7 items-center rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] px-2 text-[12px] font-medium text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]"
                          >
                            下载
                          </a>
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() =>
                              mut.deleteMut.mutate(snap.id, {
                                onSuccess: () => showToast('已删除备份快照'),
                                onError: (err) => showToast(err.message),
                              })
                            }
                          >
                            删除
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )
      ) : (
        <BackupSchedulePanel workspaceId={workspace.id} schedule={scheduleQ.data} />
      )}

      <CreateBackupModal
        open={createOpen}
        workspaceId={workspace.id}
        projects={projectsQ.data ?? []}
        onClose={() => setCreateOpen(false)}
      />
      <RestorePreviewDrawer preview={preview} onClose={() => setPreview(null)} />
    </PageShell>
  );
}
