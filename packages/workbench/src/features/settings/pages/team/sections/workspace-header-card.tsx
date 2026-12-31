import type { Workspace } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface WorkspaceHeaderCardProps {
  workspaceId: string;
  workspaceName: string;
  activeWs?: Workspace;
  isTeam: boolean;
  isOwner: boolean;
  canManage: boolean;
}

/** Summarizes the active workspace with rename, dissolve, and quick team-space creation controls. */
export function WorkspaceHeaderCard({
  workspaceId,
  workspaceName,
  activeWs,
  isTeam,
  isOwner,
  canManage,
}: WorkspaceHeaderCardProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const [newTeamName, setNewTeamName] = useState('');
  const [renameDraft, setRenameDraft] = useState('');
  const [renaming, setRenaming] = useState(false);

  return (
    <SurfaceCard className="grid gap-3 p-4 lg:grid-cols-[1.2fr_1fr]">
      <div className="space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-[14px] font-semibold text-[var(--sm-text)]">
            {activeWs?.name ?? workspaceName}
          </span>
          <Badge tone={isTeam ? 'accent' : 'neutral'}>{isTeam ? '团队空间' : '个人空间'}</Badge>
          <Badge tone="neutral">
            我的角色：
            {activeWs?.role === 'owner' ? '所有者' : activeWs?.role === 'admin' ? '管理员' : '成员'}
          </Badge>
        </div>
        {renaming ? (
          <div className="flex items-center gap-2">
            <input
              className={TEAM_INPUT_CLS}
              value={renameDraft}
              onChange={(e) => setRenameDraft(e.target.value)}
              placeholder="输入新的空间名称"
            />
            <Button
              size="sm"
              disabled={!renameDraft.trim() || mut.renameWorkspaceMut.isPending}
              onClick={() =>
                mut.renameWorkspaceMut.mutate(renameDraft.trim(), {
                  onSuccess: () => {
                    setRenaming(false);
                    showToast('空间名称已更新');
                  },
                  onError: (err) => showToast(err.message),
                })
              }
            >
              保存
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setRenaming(false)}>
              取消
            </Button>
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            {canManage ? (
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  setRenameDraft(activeWs?.name ?? workspaceName);
                  setRenaming(true);
                }}
              >
                重命名空间
              </Button>
            ) : null}
            {isTeam && isOwner ? (
              <Button
                size="sm"
                variant="ghost"
                className="text-[var(--sm-danger)]"
                onClick={() => {
                  if (!window.confirm(`确定解散团队空间「${activeWs?.name}」？此操作不可撤销。`)) {
                    return;
                  }
                  mut.deleteWorkspaceMut.mutate(undefined, {
                    onSuccess: () => showToast('团队空间已解散'),
                    onError: (err) => showToast(err.message),
                  });
                }}
              >
                解散团队空间
              </Button>
            ) : null}
          </div>
        )}
      </div>

      <div className="flex flex-col justify-center gap-2 border-t border-[var(--sm-hairline)] pt-3 lg:border-l lg:border-t-0 lg:pl-4 lg:pt-0">
        <span className="text-[12px] font-medium text-[var(--sm-text)]">新建团队工作空间</span>
        <div className="flex items-center gap-2">
          <input
            className={TEAM_INPUT_CLS}
            value={newTeamName}
            onChange={(e) => setNewTeamName(e.target.value)}
            placeholder="例如：核心研发团队 / 外包协作空间"
          />
          <Button
            size="sm"
            disabled={!newTeamName.trim() || mut.createTeamWorkspaceMut.isPending}
            onClick={() =>
              mut.createTeamWorkspaceMut.mutate(
                { name: newTeamName.trim() },
                {
                  onSuccess: (ws) => {
                    setNewTeamName('');
                    showToast(`已创建并切换到团队空间「${ws.name}」`);
                  },
                  onError: (err) => showToast(err.message),
                },
              )
            }
          >
            创建团队
          </Button>
        </div>
      </div>
    </SurfaceCard>
  );
}
