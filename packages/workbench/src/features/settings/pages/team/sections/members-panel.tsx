import type {
  WorkspaceInvitationItem,
  WorkspaceMemberItem,
  WorkspaceRole,
} from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';
import { InvitationsCard } from './invitations-card';

interface MembersPanelProps {
  workspaceId: string;
  isTeamWorkspace: boolean;
  canManage: boolean;
  isOwner: boolean;
  currentUserId: string;
  members: WorkspaceMemberItem[];
  invitations: WorkspaceInvitationItem[];
}

const ROLE_OPTIONS: { id: WorkspaceRole; label: string }[] = [
  { id: 'member', label: '普通成员' },
  { id: 'admin', label: '空间管理员' },
];

/** Manages team workspace members, roles, direct additions, and invitation links. */
export function MembersPanel({
  workspaceId,
  isTeamWorkspace,
  canManage,
  isOwner,
  currentUserId,
  members,
  invitations,
}: MembersPanelProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const [addUsername, setAddUsername] = useState('');
  const [addRole, setAddRole] = useState<WorkspaceRole>('member');

  const handleAddMember = () => {
    const username = addUsername.trim();
    if (!username) return;
    mut.addMemberMut.mutate(
      { username, role: addRole },
      {
        onSuccess: (m) => {
          setAddUsername('');
          showToast(`已添加 ${m.displayName || m.username} 加入空间`);
        },
        onError: (err) => showToast(err.message),
      },
    );
  };

  return (
    <div className="space-y-4">
      {!isTeamWorkspace ? (
        <SurfaceCard className="p-4 text-[12.5px] text-[var(--sm-text-muted)]">
          当前处于<strong className="mx-1 text-[var(--sm-text)]">个人空间</strong>
          ，仅限本人使用。如需邀请协作者或配置成员组，可点击上方「
          <strong className="text-[var(--sm-text)]">升级为团队空间</strong>
          」（原地保留已有项目与仓库），或在右侧新建独立团队空间。
        </SurfaceCard>
      ) : null}

      <SurfaceCard className="p-4">
        <div className="mb-3">
          <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
            空间成员（{members.length}）
          </h3>
          <p className="text-[12px] text-[var(--sm-text-muted)]">
            空间角色决定是否可管理成员、成员组与项目授权；具体项目操作按项目角色与可见范围执行。
          </p>
        </div>

        <div className="divide-y divide-[var(--sm-hairline)]">
          {members.map((m) => {
            const isSelf = m.userId === currentUserId;
            const roleLabel =
              m.workspaceRole === 'owner'
                ? '所有者'
                : m.workspaceRole === 'admin'
                  ? '管理员'
                  : '成员';
            return (
              <div
                key={m.userId}
                className="flex flex-wrap items-center justify-between gap-3 py-2.5 text-[12.5px]"
              >
                <div className="min-w-0 space-y-0.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium text-[var(--sm-text)]">
                      {m.displayName || m.username}
                    </span>
                    <span className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
                      @{m.username}
                    </span>
                    <Badge tone={m.workspaceRole === 'owner' ? 'accent' : 'neutral'}>
                      {roleLabel}
                    </Badge>
                    {m.accountRole === 'temporary' ? <Badge tone="warn">临时账户</Badge> : null}
                    {!m.isActive ? <Badge tone="error">已停用</Badge> : null}
                    {isSelf ? <Badge tone="ok">当前账号</Badge> : null}
                  </div>
                  <div className="text-[11.5px] text-[var(--sm-text-muted)]">
                    加入时间 {new Date(m.joinedAt).toLocaleDateString()}
                    {m.expiresAt
                      ? ` · 账号到期 ${new Date(m.expiresAt).toLocaleDateString()}`
                      : null}
                  </div>
                </div>

                {isTeamWorkspace && canManage && m.workspaceRole !== 'owner' ? (
                  <div className="flex items-center gap-2">
                    <div className="w-32">
                      <PopoverSelect
                        ariaLabel={`修改 ${m.username} 空间角色`}
                        fullWidth
                        value={m.workspaceRole === 'admin' ? 'admin' : 'member'}
                        options={ROLE_OPTIONS}
                        onChange={(nextRole) =>
                          mut.updateMemberRoleMut.mutate(
                            { userId: m.userId, role: nextRole },
                            {
                              onSuccess: () => showToast(`已更新 ${m.username} 的空间角色`),
                              onError: (err) => showToast(err.message),
                            },
                          )
                        }
                      />
                    </div>
                    {isOwner && m.isActive && m.accountRole !== 'temporary' ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() =>
                          mut.transferOwnershipMut.mutate(m.userId, {
                            onSuccess: () => showToast(`已将所有权转让给 ${m.username}`),
                            onError: (err) => showToast(err.message),
                          })
                        }
                      >
                        转让所有权
                      </Button>
                    ) : null}
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-[var(--sm-danger)]"
                      onClick={() =>
                        mut.removeMemberMut.mutate(m.userId, {
                          onSuccess: (h) =>
                            showToast(
                              `已移出 ${m.username}（收回 ${h.removedGroups} 个组、${h.removedRoleAssignments} 项角色与 ${h.removedOverrides} 项覆盖）`,
                            ),
                          onError: (err) => showToast(err.message),
                        })
                      }
                    >
                      移出
                    </Button>
                  </div>
                ) : null}
              </div>
            );
          })}
        </div>
      </SurfaceCard>

      {isTeamWorkspace && canManage ? (
        <div className="grid gap-4 lg:grid-cols-2">
          <SurfaceCard className="space-y-3 p-4">
            <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">直接添加已有成员</h3>
            <p className="text-[12px] text-[var(--sm-text-muted)]">
              输入面板已有本地账号的用户名，立即拉入当前团队空间。
            </p>
            <div className="grid gap-2 sm:grid-cols-[1fr_140px]">
              <input
                className={TEAM_INPUT_CLS}
                value={addUsername}
                onChange={(e) => setAddUsername(e.target.value)}
                placeholder="输入用户名，例如 alice"
              />
              <PopoverSelect
                ariaLabel="新成员空间角色"
                fullWidth
                value={addRole}
                options={ROLE_OPTIONS}
                onChange={setAddRole}
              />
            </div>
            <div className="flex justify-end">
              <Button
                size="sm"
                disabled={!addUsername.trim() || mut.addMemberMut.isPending}
                onClick={handleAddMember}
              >
                添加到空间
              </Button>
            </div>
          </SurfaceCard>

          <InvitationsCard workspaceId={workspaceId} invitations={invitations} />
        </div>
      ) : null}
    </div>
  );
}
