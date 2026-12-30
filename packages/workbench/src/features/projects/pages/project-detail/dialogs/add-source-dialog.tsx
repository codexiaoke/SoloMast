import { useEffect, useState } from 'react';
import { z } from 'zod';

import type {
  LocalProjectSource,
  LocalSourceKind,
  LocalSourceSyncState,
} from '../../../../../core/project-space-types';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';

const KIND_OPTIONS: readonly { id: LocalSourceKind; label: string }[] = [
  { id: 'git_repo', label: 'Git 仓库' },
  { id: 'local_dir', label: '本机代码目录' },
  { id: 'service', label: '运行中服务' },
];

const SYNC_OPTIONS: readonly { id: LocalSourceSyncState; label: string }[] = [
  { id: 'clean', label: '已同步 (clean)' },
  { id: 'dirty', label: '有未提交改动 (dirty)' },
  { id: 'ahead', label: '领先远端待推送 (ahead)' },
  { id: 'behind', label: '落后远端需拉取 (behind)' },
  { id: 'unknown', label: '状态未知 (unknown)' },
];

const addSourceSchema = z.object({
  label: z.string().trim().min(1, '请填写来源名称').max(80),
  locator: z.string().trim().min(1, '请填写仓库地址、本地路径或服务入口').max(512),
});

const INPUT_CLASS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]';

export interface AddSourceDialogProps {
  open: boolean;
  onClose: () => void;
  onSubmit: (input: Omit<LocalProjectSource, 'id' | 'updatedAt'>) => void;
}

/** Modal dialog for attaching an additional Git repo, local device directory, or live service to a project. */
export function AddSourceDialog({ open, onClose, onSubmit }: AddSourceDialogProps) {
  const [kind, setKind] = useState<LocalSourceKind>('git_repo');
  const [label, setLabel] = useState('');
  const [locator, setLocator] = useState('');
  const [branch, setBranch] = useState('main');
  const [deviceLabel, setDeviceLabel] = useState('');
  const [syncState, setSyncState] = useState<LocalSourceSyncState>('unknown');
  const [syncNote, setSyncNote] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setKind('git_repo');
    setLabel('');
    setLocator('');
    setBranch('main');
    setDeviceLabel('');
    setSyncState('unknown');
    setSyncNote('');
    setError('');
  }, [open]);

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = addSourceSchema.safeParse({ label, locator });
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? '请检查必填项');
      return;
    }
    onSubmit({
      kind,
      label: parsed.data.label,
      locator: parsed.data.locator,
      branch: branch.trim(),
      deviceLabel: deviceLabel.trim(),
      syncState,
      syncNote: syncNote.trim(),
    });
    onClose();
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="关联代码或设备来源"
      subtitle="同一产品可绑定多个仓库与多台电脑的本地副本，便于跨设备交接。"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            取消
          </Button>
          <Button variant="primary" type="submit" form="add-project-source-form">
            添加来源
          </Button>
        </>
      }
    >
      <form id="add-project-source-form" noValidate onSubmit={handleSubmit} className="space-y-3.5">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">来源类型</span>
            <PopoverSelect
              ariaLabel="选择来源类型"
              fullWidth
              value={kind}
              options={KIND_OPTIONS}
              onChange={(next) => setKind(next as LocalSourceKind)}
            />
          </div>
          <div className="space-y-1.5">
            <label
              htmlFor="src-label"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              来源别名
            </label>
            <input
              id="src-label"
              type="text"
              value={label}
              onChange={(e) => {
                setLabel(e.target.value);
                if (error) setError('');
              }}
              placeholder={kind === 'local_dir' ? '例如：MacBook 本地副本' : '例如：Web 前端仓库'}
              className={INPUT_CLASS}
            />
          </div>
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="src-locator"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            {kind === 'git_repo'
              ? 'Git 地址'
              : kind === 'local_dir'
                ? '本地目录路径'
                : '服务地址 / 容器名'}
          </label>
          <input
            id="src-locator"
            type="text"
            value={locator}
            onChange={(e) => {
              setLocator(e.target.value);
              if (error) setError('');
            }}
            placeholder={
              kind === 'git_repo'
                ? 'https://github.com/owner/repo'
                : kind === 'local_dir'
                  ? '/Users/xiaoke/code/project/solemast'
                  : 'https://app.example.com'
            }
            className={`sm-mono ${INPUT_CLASS}`}
          />
          {error ? <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{error}</p> : null}
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <label
              htmlFor="src-branch"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              当前分支（可选）
            </label>
            <input
              id="src-branch"
              type="text"
              value={branch}
              onChange={(e) => setBranch(e.target.value)}
              placeholder="main"
              className={`sm-mono ${INPUT_CLASS}`}
            />
          </div>
          <div className="space-y-1.5">
            <label
              htmlFor="src-device"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              所在设备（可选）
            </label>
            <input
              id="src-device"
              type="text"
              value={deviceLabel}
              onChange={(e) => setDeviceLabel(e.target.value)}
              placeholder="例如：MacBook Pro / 办公室台式机"
              className={INPUT_CLASS}
            />
          </div>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">同步状态</span>
            <PopoverSelect
              ariaLabel="选择同步状态"
              fullWidth
              value={syncState}
              options={SYNC_OPTIONS}
              onChange={(next) => setSyncState(next as LocalSourceSyncState)}
            />
          </div>
          <div className="space-y-1.5">
            <label
              htmlFor="src-note"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              同步交接提示（可选）
            </label>
            <input
              id="src-note"
              type="text"
              value={syncNote}
              onChange={(e) => setSyncNote(e.target.value)}
              placeholder="例如：修复了导出 bug，尚未 push"
              className={INPUT_CLASS}
            />
          </div>
        </div>
      </form>
    </Modal>
  );
}
