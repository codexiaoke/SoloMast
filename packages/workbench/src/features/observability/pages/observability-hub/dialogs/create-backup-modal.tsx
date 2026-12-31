import type { Project, WorkspaceBackupScope } from '@solomast/api-client';
import { useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import {
  ALL_BACKUP_SECTIONS,
  BACKUP_SECTION_LABELS,
  BKP_INPUT_CLS,
  useWorkspaceBackupMutations,
} from '../../../api/use-backups';

/** Modal to trigger a redacted workspace or single-project .tar.gz snapshot archive. */
export function CreateBackupModal({
  open,
  workspaceId,
  projects,
  onClose,
}: {
  open: boolean;
  workspaceId: string;
  projects: Project[];
  onClose: () => void;
}) {
  const showToast = useToastStore((s) => s.show);
  const mut = useWorkspaceBackupMutations(workspaceId);
  const [scope, setScope] = useState<WorkspaceBackupScope>('workspace');
  const [projectId, setProjectId] = useState(projects[0]?.id ?? '');
  const [label, setLabel] = useState('');
  const [sections, setSections] = useState<string[]>([
    'projects',
    'work_items',
    'documents',
    'ideas',
    'feedback',
  ]);

  const effectiveProjectId = projectId || projects[0]?.id || '';
  const toggleSection = (sec: string) =>
    setSections((prev) => (prev.includes(sec) ? prev.filter((s) => s !== sec) : [...prev, sec]));

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="创建脱敏备份快照"
      subtitle="打包为标准 .tar.gz 归档并计算 SHA-256 摘要，绝不导出明文密钥或密码哈希"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button
            disabled={
              sections.length === 0 ||
              (scope === 'project' && !effectiveProjectId) ||
              mut.createMut.isPending
            }
            onClick={() =>
              mut.createMut.mutate(
                {
                  scope,
                  projectId: scope === 'project' ? effectiveProjectId : undefined,
                  label: label.trim() || undefined,
                  includedSections: sections,
                },
                {
                  onSuccess: (snap) => {
                    setLabel('');
                    showToast(`已生成备份快照（SHA-256 ${snap.sha256.slice(0, 12)}…）`);
                    onClose();
                  },
                  onError: (err) => showToast(err.message),
                },
              )
            }
          >
            {mut.createMut.isPending ? '正在打包校验…' : '立即创建快照'}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="flex flex-col gap-1.5">
          <span className="block text-[12px] font-medium text-[var(--sm-text)]">备份范围</span>
          <div>
            <SegmentedControl<WorkspaceBackupScope>
              ariaLabel="备份范围"
              value={scope}
              options={[
                { id: 'workspace', label: '整个工作空间' },
                { id: 'project', label: '指定单个项目' },
              ]}
              onChange={setScope}
            />
          </div>
        </div>

        {scope === 'project' ? (
          <div className="flex flex-col gap-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">选择项目</span>
            <PopoverSelect
              ariaLabel="备份项目"
              fullWidth
              value={effectiveProjectId}
              options={
                projects.length > 0
                  ? projects.map((p) => ({ id: p.id, label: p.name }))
                  : [{ id: '', label: '请先创建项目' }]
              }
              onChange={setProjectId}
            />
          </div>
        ) : null}

        <div className="flex flex-col gap-1.5">
          <label
            htmlFor="bkp-label-input"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            快照备注（可选）
          </label>
          <input
            id="bkp-label-input"
            className={BKP_INPUT_CLS}
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder="例如：v1.3 上线前保底备份"
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <span className="block text-[12px] font-medium text-[var(--sm-text)]">包含数据分片</span>
          <div className="flex flex-wrap gap-1.5">
            {ALL_BACKUP_SECTIONS.map((sec) => {
              const active = sections.includes(sec);
              return (
                <button
                  key={sec}
                  type="button"
                  aria-pressed={active}
                  onClick={() => toggleSection(sec)}
                  className={cn(
                    'cursor-pointer rounded-[var(--sm-radius-md)] border px-2.5 py-1 text-[12px] transition-colors',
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
      </div>
    </Modal>
  );
}
