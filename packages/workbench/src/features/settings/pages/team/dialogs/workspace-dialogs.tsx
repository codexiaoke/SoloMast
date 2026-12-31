import { useEffect, useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

export type WorkspaceModalMode = 'create' | 'rename' | 'convert' | null;

interface WorkspaceDialogsProps {
  mode: WorkspaceModalMode;
  workspaceId: string;
  currentName: string;
  onClose: () => void;
}

/** Modal dialogs for creating a team space, renaming, or upgrading a personal space to team mode. */
export function WorkspaceDialogs({
  mode,
  workspaceId,
  currentName,
  onClose,
}: WorkspaceDialogsProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const [name, setName] = useState('');

  useEffect(() => {
    if (mode === 'rename' || mode === 'convert') setName(currentName);
    if (mode === 'create') setName('');
  }, [mode, currentName]);

  const busy =
    mut.createTeamWorkspaceMut.isPending ||
    mut.renameWorkspaceMut.isPending ||
    mut.convertToTeamMut.isPending;

  const submit = () => {
    const trimmed = name.trim();
    if (mode === 'create') {
      if (!trimmed) return;
      mut.createTeamWorkspaceMut.mutate(
        { name: trimmed },
        {
          onSuccess: (ws) => {
            showToast(`已创建并切换到团队空间「${ws.name}」`);
            onClose();
          },
          onError: (err) => showToast(err.message),
        },
      );
      return;
    }
    if (mode === 'rename') {
      if (!trimmed) return;
      mut.renameWorkspaceMut.mutate(trimmed, {
        onSuccess: () => {
          showToast('空间名称已更新');
          onClose();
        },
        onError: (err) => showToast(err.message),
      });
      return;
    }
    if (mode === 'convert') {
      mut.convertToTeamMut.mutate(trimmed || undefined, {
        onSuccess: () => {
          showToast('已升级为团队空间，并为您补建了新的个人空间');
          onClose();
        },
        onError: (err) => showToast(err.message),
      });
    }
  };

  const titles: Record<
    Exclude<WorkspaceModalMode, null>,
    { title: string; subtitle: string; cta: string }
  > = {
    create: {
      title: '新建团队工作空间',
      subtitle: '团队空间独立管理成员、项目、想法池与权限，不影响现有个人空间。',
      cta: '创建并切换',
    },
    rename: {
      title: '重命名工作空间',
      subtitle: '更新当前空间的显示名称，不会影响 URL 标识或仓库路径。',
      cta: '保存名称',
    },
    convert: {
      title: '升级为团队工作空间',
      subtitle: '将当前个人空间原地转为团队协作空间，保留全部现有项目与仓库。',
      cta: '确认升级',
    },
  };

  const meta = mode ? titles[mode] : null;

  return (
    <Modal
      open={mode !== null}
      onClose={onClose}
      title={meta?.title ?? ''}
      subtitle={meta?.subtitle}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button disabled={busy || (mode !== 'convert' && !name.trim())} onClick={submit}>
            {busy ? '处理中…' : meta?.cta}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="space-y-1.5">
          <label className="block text-[12px] font-medium text-[var(--sm-text)]" htmlFor="ws-name">
            {mode === 'convert' ? '升级后的团队名称（留空沿用当前名称）' : '工作空间名称'}
          </label>
          <input
            id="ws-name"
            className={TEAM_INPUT_CLS}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="例如：核心研发团队 / 外包协作空间"
          />
        </div>
        {mode === 'convert' ? (
          <div className="space-y-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-3 text-[12px] text-[var(--sm-text-muted)]">
            <div className="font-medium text-[var(--sm-text)]">升级保障说明</div>
            <p>• 当前所有项目、Git 仓库、配置与监控数据原地保留，零迁移成本。</p>
            <p>• 现有私有项目默认保持「私有」，新成员加入团队后不会自动看到。</p>
            <p>• 系统将同步为您补建一个新的空白「我的个人空间」，随时可在左侧切回。</p>
          </div>
        ) : null}
      </div>
    </Modal>
  );
}
