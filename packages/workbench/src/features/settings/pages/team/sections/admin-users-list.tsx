import type { AdminUserItem } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface AdminUsersListProps {
  workspaceId: string;
  currentUserId: string;
  users: AdminUserItem[];
  onCreateUser: () => void;
  onResetPassword: (user: AdminUserItem) => void;
}

const ROLE_FILTER_OPTIONS = [
  { id: '', label: '全部类型' },
  { id: 'super_admin', label: '超级管理员' },
  { id: 'member', label: '长期成员' },
  { id: 'temporary', label: '临时账户' },
];

const STATE_FILTER_OPTIONS = [
  { id: '', label: '全部状态' },
  { id: 'active', label: '正常启用' },
  { id: 'disabled', label: '已停用' },
];

/** Super-admin tabular local account directory with live session & security status. */
export function AdminUsersList({
  workspaceId,
  currentUserId,
  users,
  onCreateUser,
  onResetPassword,
}: AdminUsersListProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const [search, setSearch] = useState('');
  const [roleFilter, setRoleFilter] = useState('');
  const [stateFilter, setStateFilter] = useState('');

  const rows = users.filter((u) => {
    if (roleFilter && u.role !== roleFilter) return false;
    if (stateFilter === 'active' && !u.isActive) return false;
    if (stateFilter === 'disabled' && u.isActive) return false;
    const q = search.trim().toLowerCase();
    if (!q) return true;
    return [u.username, u.displayName, u.role].join(' ').toLowerCase().includes(q);
  });

  const cols =
    'grid gap-3 py-3 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)_minmax(0,0.9fr)_100px_190px] items-center';

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <input
          aria-label="搜索本地账户"
          name="admin-user-search"
          autoComplete="off"
          type="search"
          className={`${TEAM_INPUT_CLS} max-w-64`}
          placeholder="搜索用户名或昵称"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <PopoverSelect
          ariaLabel="账户类型筛选"
          value={roleFilter}
          options={ROLE_FILTER_OPTIONS}
          onChange={setRoleFilter}
        />
        <PopoverSelect
          ariaLabel="账户状态筛选"
          value={stateFilter}
          options={STATE_FILTER_OPTIONS}
          onChange={setStateFilter}
        />
        <span className="ml-auto text-[12px] text-[var(--sm-text-muted)]">
          共 {rows.length} 个账户
        </span>
      </div>

      {rows.length === 0 ? (
        <EmptyState
          title="没有匹配的本地账户"
          description="请调整筛选条件或新建一个成员/临时账户。"
          action={
            <Button variant="secondary" onClick={onCreateUser}>
              创建本地账户
            </Button>
          }
        />
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          <div className={`${cols} hidden text-[12px] text-[var(--sm-text-muted)] lg:grid`}>
            <span>账户 / 用户名</span>
            <span>角色与有效期</span>
            <span>安全与活跃度</span>
            <span>状态</span>
            <span className="text-right">操作</span>
          </div>

          {rows.map((u) => {
            const isSelf = u.id === currentUserId;
            return (
              <div key={u.id} className={`${cols} text-[13px]`}>
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="font-semibold text-[var(--sm-text)]">
                      {u.displayName || u.username}
                    </span>
                    {isSelf ? <Badge tone="ok">当前登录</Badge> : null}
                  </div>
                  <div className="sm-mono text-[12px] text-[var(--sm-text-muted)]">
                    @{u.username} · {u.workspaceCount} 个空间
                  </div>
                </div>

                <div className="space-y-0.5">
                  <Badge
                    tone={
                      u.role === 'super_admin'
                        ? 'accent'
                        : u.role === 'temporary'
                          ? 'warn'
                          : 'neutral'
                    }
                  >
                    {u.role === 'super_admin'
                      ? '超级管理员'
                      : u.role === 'temporary'
                        ? '临时账户'
                        : '长期成员'}
                  </Badge>
                  {u.expiresAt ? (
                    <div className="text-[11.5px] text-[var(--sm-text-muted)]">
                      到期 {new Date(u.expiresAt).toLocaleDateString()}
                    </div>
                  ) : null}
                </div>

                <div className="flex flex-wrap items-center gap-1.5 text-[12px] text-[var(--sm-text-muted)]">
                  <Badge tone={u.totpEnabled ? 'ok' : 'neutral'}>
                    {u.totpEnabled ? '2FA 已开启' : '未开 2FA'}
                  </Badge>
                  <span>{u.activeSessionCount} 会话</span>
                </div>

                <div>
                  <Badge tone={u.isActive ? 'ok' : 'error'}>{u.isActive ? '正常' : '已停用'}</Badge>
                </div>

                <div className="flex items-center justify-end gap-1.5">
                  <Button size="sm" variant="ghost" onClick={() => onResetPassword(u)}>
                    重置密码
                  </Button>
                  {!isSelf ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      className={
                        u.isActive
                          ? 'text-[var(--sm-danger-text)]'
                          : 'text-[var(--sm-tint-emerald-fg)]'
                      }
                      onClick={() =>
                        mut.updateAdminUserMut.mutate(
                          { userId: u.id, body: { isActive: !u.isActive } },
                          {
                            onSuccess: () =>
                              showToast(
                                u.isActive
                                  ? `已停用 @${u.username} 并立即撤销全部会话`
                                  : `已重新启用 @${u.username}`,
                              ),
                            onError: (err) => showToast(err.message),
                          },
                        )
                      }
                    >
                      {u.isActive ? '停用' : '启用'}
                    </Button>
                  ) : null}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
