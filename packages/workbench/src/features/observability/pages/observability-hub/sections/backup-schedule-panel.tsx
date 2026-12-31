import type { WorkspaceBackupSchedule } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import {
  ALL_BACKUP_SECTIONS,
  BACKUP_SECTION_LABELS,
  BKP_INPUT_CLS,
  useWorkspaceBackupMutations,
} from '../../../api/use-backups';

/** Recurring workspace backup policy form with interval, retention count, and section pills. */
export function BackupSchedulePanel({
  workspaceId,
  schedule,
}: {
  workspaceId: string;
  schedule: WorkspaceBackupSchedule | undefined;
}) {
  const showToast = useToastStore((s) => s.show);
  const mut = useWorkspaceBackupMutations(workspaceId);
  const [enabled, setEnabled] = useState(false);
  const [intervalHours, setIntervalHours] = useState('24');
  const [retentionCount, setRetentionCount] = useState('14');
  const [sections, setSections] = useState<string[]>([
    'projects',
    'work_items',
    'documents',
    'ideas',
    'feedback',
  ]);

  useEffect(() => {
    if (!schedule) return;
    setEnabled(schedule.enabled);
    setIntervalHours(String(schedule.intervalHours));
    setRetentionCount(String(schedule.retentionCount));
    setSections(schedule.includedSections);
  }, [schedule]);

  return (
    <div className="max-w-xl space-y-4 border-t border-[var(--sm-hairline)] pt-4">
      <button
        type="button"
        aria-pressed={enabled}
        onClick={() => setEnabled((v) => !v)}
        className={cn(
          'flex w-full cursor-pointer items-center justify-between rounded-[var(--sm-radius-md)] border px-3 py-2 text-left text-[13px]',
          enabled
            ? 'border-[var(--sm-accent-border)] bg-[var(--sm-accent-fill)] text-[var(--sm-accent-text)]'
            : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)]',
        )}
      >
        <span>启用周期性自动脱敏备份</span>
        <span className="font-semibold">{enabled ? '已启用' : '未启用'}</span>
      </button>

      <div className="grid gap-3 sm:grid-cols-2">
        <div className="flex flex-col gap-1.5">
          <label
            htmlFor="bkp-sched-interval"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            执行周期（小时）
          </label>
          <input
            id="bkp-sched-interval"
            className={BKP_INPUT_CLS}
            value={intervalHours}
            onChange={(e) => setIntervalHours(e.target.value)}
          />
        </div>
        <div className="flex flex-col gap-1.5">
          <label
            htmlFor="bkp-sched-retention"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            保留份数
          </label>
          <input
            id="bkp-sched-retention"
            className={BKP_INPUT_CLS}
            value={retentionCount}
            onChange={(e) => setRetentionCount(e.target.value)}
          />
        </div>
      </div>

      <div className="flex flex-col gap-1.5">
        <span className="block text-[12px] font-medium text-[var(--sm-text)]">
          自动包含数据分片
        </span>
        <div className="flex flex-wrap gap-1.5">
          {ALL_BACKUP_SECTIONS.map((sec) => {
            const active = sections.includes(sec);
            return (
              <button
                key={sec}
                type="button"
                aria-pressed={active}
                onClick={() =>
                  setSections((prev) =>
                    prev.includes(sec) ? prev.filter((s) => s !== sec) : [...prev, sec],
                  )
                }
                className={cn(
                  'cursor-pointer rounded-[var(--sm-radius-md)] border px-2.5 py-1 text-[12px]',
                  active
                    ? 'border-[var(--sm-accent-border)] bg-[var(--sm-accent-fill)] font-medium text-[var(--sm-accent-text)]'
                    : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)]',
                )}
              >
                {BACKUP_SECTION_LABELS[sec]}
              </button>
            );
          })}
        </div>
      </div>

      <Button
        disabled={mut.updateScheduleMut.isPending}
        onClick={() =>
          mut.updateScheduleMut.mutate(
            {
              enabled,
              intervalHours: Math.min(720, Math.max(1, Number.parseInt(intervalHours, 10) || 24)),
              retentionCount: Math.min(365, Math.max(1, Number.parseInt(retentionCount, 10) || 14)),
              includedSections: sections,
            },
            {
              onSuccess: () => showToast('自动备份策略已保存'),
              onError: (err) => showToast(err.message),
            },
          )
        }
      >
        保存定时策略
      </Button>
    </div>
  );
}
