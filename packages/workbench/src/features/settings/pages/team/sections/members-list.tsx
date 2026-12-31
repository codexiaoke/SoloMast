import type { MemberGroupItem, WorkspaceMemberItem, WorkspaceRole } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface MembersListProps {
  workspaceId: string;
  isTeamWorkspace: boolean;
  canManage: boolean;
  isOwner: boolean;
  currentUserId: string;
  members: WorkspaceMemberItem[];
  groups: MemberGroupItem[];
  onInvite: () => void;
  onUpgradeToTeam: () => void;
}

const ROLE_FILTER_OPTIONS = [
  { id: '', label: '全部角色' },
  { id: 'owner', label: '所有者' },
  { id: 'admin', label: '空间管理员' },
  { id: 'member', label: '普通成员' },
];

const EDITABLE_ROLE_OPTIONS: { id: WorkspaceRole; label: string }[] = [
  { id: 'member', label: '普通成员' },
  { id: 'admin', label: '空间管理员' },
];

/** High-density tabular member inventory matching the Website Management list aesthetic. */
export function MembersList({
  workspaceId,
  isTeamWorkspace,
  canManage,
  isOwner,
  currentUserId,
  members,
  groups,
  onInvite,
  onUpgradeToTeam,
}: MembersListProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const [search, setSearch] = useState('');
  const [roleFilter, setRoleFilter] = useState('');

  const groupNameMap = new Map(groups.map((g) => [g.id, g.name]));
  const rows = members.filter((m) => {
    if (roleFilter && m.workspaceRole !== roleFilter) return false;
    const q = search.trim().toLowerCase();
    if (!q) return true;
    return [m.username, m.displayName, m.accountRole, m.workspaceRole]
      .join(' ')
      .toLowerCase()
      .includes(q);
  });

  const cols =
    'grid gap-3 py-3 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,0.9fr)_minmax(0,1.1fr)_140px_170px] items-center';

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <input
          aria-label="搜索成员"
          name="team-member-search"
          autoComplete="off"
          type="search"
          className={`${TEAM_INPUT_CLS} max-w-64`}
          placeholder="搜索用户名或昵称"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <PopoverSelect
          ariaLabel="空间角色筛选"
          value={roleFilter}
          options={ROLE_FILTER_OPTIONS}
          onChange={setRoleFilter}
        />
        <span className="ml-auto text-[12px] text-[var(--sm-text-muted)]">共 {rows.length} 人</span>
      </div>

      {rows.length === 0 ? (
        <EmptyState
          title="没有匹配的成员"
          description="请调整搜索关键字或筛选条件。"
          action={
            isTeamWorkspace && canManage ? (
              <Button variant="secondary" onClick={onInvite}>
                邀请新成员
              </Button>
            ) : !isTeamWorkspace && isOwner ? (
              <Button variant="secondary" onClick={onUpgradeToTeam}>
                升级为团队空间
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          <div className={`${cols} hidden text-[12px] text-[var(--sm-text-muted)] lg:grid`}>
            <span>成员 / 账号</span>
            <span>账户类型与状态</span>
            <span>所属成员组</span>
            <span>空间角色</span>
            <span className="text-right">操作</span>
          </div>

          {rows.map((m) => {
            const isSelf = m.userId === currentUserId;
            const roleLabel =
              m.workspaceRole === 'owner'
                ? '所有者'
                : m.workspaceRole === 'admin'
                  ? '空间管理员'
                  : '普通成员';
            return (
              <div key={m.userId} className={`${cols} text-[13px]`}>
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="font-semibold text-[var(--sm-text)]">
                      {m.displayName || m.username}
                    </span>
                    {isSelf ? <Badge tone="ok">我</Badge> : null}
                  </div>
                  <div className="sm-mono text-[12px] text-[var(--sm-text-muted)]">
                    @{m.username} · 加入于 {new Date(m.joinedAt).toLocaleDateString()}
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-1.5">
                  <Badge tone={m.accountRole === 'temporary' ? 'warn' : 'neutral'}>
                    {m.accountRole === 'super_admin'
                      ? '超级管理员'
                      : m.accountRole === 'temporary'
                        ? '临时账户'
                        : '长期成员'}
                  </Badge>
                  {!m.isActive ? <Badge tone="error">已停用</Badge> : null}
                  {m.expiresAt ? (
                    <span className="text-[11.5px] text-[var(--sm-text-muted)]">
                      至 {new Date(m.expiresAt).toLocaleDateString()}
                    </span>
                  ) : null}
                </div>

                <div className="flex flex-wrap gap-1">
                  {m.groupIds.length === 0 ? (
                    <span className="text-[12px] text-[var(--sm-text-muted)]">—</span>
                  ) : (
                    m.groupIds.map((gid) => (
                      <Badge key={gid} tone="accent">
                        {groupNameMap.get(gid) ?? gid}
                      </Badge>
                    ))
                  )}
                </div>

                <div>
                  {isTeamWorkspace && canManage && m.workspaceRole !== 'owner' ? (
                    <PopoverSelect
                      ariaLabel={`修改 ${m.username} 空间角色`}
                      fullWidth
                      value={m.workspaceRole === 'admin' ? 'admin' : 'member'}
                      options={EDITABLE_ROLE_OPTIONS}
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
                  ) : (
                    <Badge tone={m.workspaceRole === 'owner' ? 'accent' : 'neutral'}>
                      {roleLabel}
                    </Badge>
                  )}
                </div>

                <div className="flex items-center justify-end gap-1.5">
                  {isTeamWorkspace && canManage && m.workspaceRole !== 'owner' ? (
                    <>
                      {isOwner && m.isActive && m.accountRole !== 'temporary' ? (
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() =>
                            mut.transferOwnershipMut.mutate(m.userId, {
                              onSuccess: () => showToast(`已将空间所有权转让给 ${m.username}`),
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
                        className="text-[var(--sm-danger-text)]"
                        onClick={() =>
                          mut.removeMemberMut.mutate(m.userId, {
                            onSuccess: (h) =>
                              showToast(
                                `已移出 ${m.username}（回收 ${h.removedGroups} 个组、${h.removedRoleAssignments} 项角色、${h.removedOverrides} 项覆盖）`,
                              ),
                            onError: (err) => showToast(err.message),
                          })
                        }
                      >
                        移出
                      </Button>
                    </>
                  ) : (
                    <span className="text-[12px] text-[var(--sm-text-muted)]">—</span>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
