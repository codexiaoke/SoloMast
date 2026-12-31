import type { Workspace } from '@solomast/api-client';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { useTeamMutations } from '../api/use-team';

interface WorkspaceStatusStripProps {
  workspaceId: string;
  workspaceName: string;
  activeWs?: Workspace;
  isTeam: boolean;
  isOwner: boolean;
  canManage: boolean;
  onRename: () => void;
  onConvert: () => void;
}

/** Compact hairline status bar displaying current workspace context and governance actions. */
export function WorkspaceStatusStrip({
  workspaceId,
  workspaceName,
  activeWs,
  isTeam,
  isOwner,
  canManage,
  onRename,
  onConvert,
}: WorkspaceStatusStripProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const roleLabel =
    activeWs?.role === 'owner' ? '所有者' : activeWs?.role === 'admin' ? '管理员' : '成员';

  return (
    <div className="flex flex-wrap items-center gap-2.5 border-b border-[var(--sm-hairline)] pb-3 text-[13px]">
      <span className="font-semibold text-[var(--sm-text)]">{activeWs?.name ?? workspaceName}</span>
      <Badge tone={isTeam ? 'accent' : 'neutral'}>{isTeam ? '团队空间' : '个人空间'}</Badge>
      <span className="text-[12.5px] text-[var(--sm-text-muted)]">
        我的角色：{roleLabel}
        {!isTeam ? ' · 升级为团队空间将保留现有项目并自动补建空白个人空间' : ''}
      </span>
      <div className="ml-auto flex flex-wrap items-center gap-1.5">
        {canManage ? (
          <Button size="sm" variant="ghost" onClick={onRename}>
            重命名
          </Button>
        ) : null}
        {!isTeam && isOwner ? (
          <Button size="sm" variant="secondary" onClick={onConvert}>
            升级为团队空间
          </Button>
        ) : null}
        {isTeam && isOwner ? (
          <Button
            size="sm"
            variant="ghost"
            className="text-[var(--sm-danger-text)]"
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
            解散团队
          </Button>
        ) : null}
      </div>
    </div>
  );
}
