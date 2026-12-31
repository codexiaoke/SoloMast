import type { AdminUserItem, UserRole, Workspace } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface AdminUsersPanelProps {
  workspaceId: string;
  currentUserId: string;
  users: AdminUserItem[];
  workspaces: Workspace[];
}

const ACCOUNT_ROLE_OPTIONS: { id: UserRole; label: string }[] = [
  { id: 'member', label: '成员账户（长期）' },
  { id: 'temporary', label: '临时账户（限时）' },
  { id: 'super_admin', label: '超级管理员' },
];

/** Super-admin console for provisioning local member/temporary accounts, disabling, and password resets. */
export function AdminUsersPanel({
  workspaceId,
  currentUserId,
  users,
  workspaces,
}: AdminUsersPanelProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);

  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState<UserRole>('member');
  const [expiryDays, setExpiryDays] = useState('7');
  const [targetTeamId, setTargetTeamId] = useState('');
  const [resetUserId, setResetUserId] = useState<string | null>(null);
  const [resetPassword, setResetPassword] = useState('');

  const teamOptions = [
    { id: '', label: '暂不加入团队空间（仅建个人空间）' },
    ...workspaces
      .filter((w) => w.kind === 'team')
      .map((w) => ({ id: w.id, label: `同时加入团队：${w.name}` })),
  ];

  const handleCreateUser = () => {
    const trimmed = username.trim();
    if (!trimmed || password.length < 8) return;
    let expiresAt: string | undefined;
    if (role === 'temporary') {
      const days = Math.max(1, Number.parseInt(expiryDays, 10) || 7);
      expiresAt = new Date(Date.now() + days * 24 * 60 * 60 * 1000).toISOString();
    }
    mut.createAdminUserMut.mutate(
      {
        username: trimmed,
        displayName: displayName.trim() || undefined,
        password,
        role,
        expiresAt,
        workspaceId: targetTeamId || undefined,
        workspaceRole: targetTeamId ? 'member' : undefined,
      },
      {
        onSuccess: (u) => {
          setUsername('');
          setDisplayName('');
          setPassword('');
          showToast(`已创建本地账户 @${u.username}`);
        },
        onError: (err) => showToast(err.message),
      },
    );
  };

  return (
    <div className="space-y-4">
      <SurfaceCard className="space-y-3 p-4">
        <div>
          <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">创建本地成员账户</h3>
          <p className="text-[12px] text-[var(--sm-text-muted)]">
            自托管本地账户无需注册外部服务；系统会自动为其创建个人空间，并可一步加入指定团队空间。
          </p>
        </div>
        <div className="grid gap-2 md:grid-cols-3">
          <input
            className={TEAM_INPUT_CLS}
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            placeholder="用户名（3-64 位字母数字）"
          />
          <input
            className={TEAM_INPUT_CLS}
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
            placeholder="显示昵称（可选）"
          />
          <input
            className={TEAM_INPUT_CLS}
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="初始密码（至少 8 位）"
          />
        </div>
        <div className="grid gap-2 md:grid-cols-3">
          <PopoverSelect
            ariaLabel="账户类型"
            fullWidth
            value={role}
            options={ACCOUNT_ROLE_OPTIONS}
            onChange={setRole}
          />
          <PopoverSelect
            ariaLabel="自动加入团队空间"
            fullWidth
            value={targetTeamId}
            options={teamOptions}
            onChange={setTargetTeamId}
          />
          {role === 'temporary' ? (
            <input
              className={TEAM_INPUT_CLS}
              value={expiryDays}
              onChange={(e) => setExpiryDays(e.target.value)}
              placeholder="有效天数（默认 7 天）"
            />
          ) : (
            <div className="flex items-center justify-end">
              <Button
                size="sm"
                disabled={
                  !username.trim() || password.length < 8 || mut.createAdminUserMut.isPending
                }
                onClick={handleCreateUser}
              >
                创建账户
              </Button>
            </div>
          )}
        </div>
        {role === 'temporary' ? (
          <div className="flex justify-end">
            <Button
              size="sm"
              disabled={!username.trim() || password.length < 8 || mut.createAdminUserMut.isPending}
              onClick={handleCreateUser}
            >
              创建临时账户
            </Button>
          </div>
        ) : null}
      </SurfaceCard>

      <SurfaceCard className="p-4">
        <h3 className="mb-3 text-[13.5px] font-semibold text-[var(--sm-text)]">
          面板全部本地账户（{users.length}）
        </h3>
        <div className="divide-y divide-[var(--sm-hairline)] text-[12.5px]">
          {users.map((u) => {
            const isSelf = u.id === currentUserId;
            return (
              <div key={u.id} className="space-y-2 py-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="min-w-0 space-y-0.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium text-[var(--sm-text)]">
                        {u.displayName || u.username}
                      </span>
                      <span className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
                        @{u.username}
                      </span>
                      <Badge tone={u.role === 'super_admin' ? 'accent' : 'neutral'}>
                        {u.role === 'super_admin'
                          ? '超管'
                          : u.role === 'temporary'
                            ? '临时账户'
                            : '成员'}
                      </Badge>
                      <Badge tone={u.isActive ? 'ok' : 'error'}>
                        {u.isActive ? '正常' : '已停用'}
                      </Badge>
                      {u.totpEnabled ? <Badge tone="ok">2FA</Badge> : null}
                    </div>
                    <div className="text-[11.5px] text-[var(--sm-text-muted)]">
                      空间 {u.workspaceCount} 个 · 活跃会话 {u.activeSessionCount} 个
                      {u.expiresAt ? ` · 到期时间 ${new Date(u.expiresAt).toLocaleString()}` : null}
                    </div>
                  </div>

                  <div className="flex items-center gap-2">
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => {
                        setResetUserId(resetUserId === u.id ? null : u.id);
                        setResetPassword('');
                      }}
                    >
                      重置密码
                    </Button>
                    {!isSelf ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        className={u.isActive ? 'text-[var(--sm-danger)]' : 'text-[var(--sm-ok)]'}
                        onClick={() =>
                          mut.updateAdminUserMut.mutate(
                            { userId: u.id, body: { isActive: !u.isActive } },
                            {
                              onSuccess: () =>
                                showToast(
                                  u.isActive
                                    ? `已停用 @${u.username} 并强制下线全部会话`
                                    : `已重新启用 @${u.username}`,
                                ),
                              onError: (err) => showToast(err.message),
                            },
                          )
                        }
                      >
                        {u.isActive ? '停用并踢下线' : '启用'}
                      </Button>
                    ) : null}
                  </div>
                </div>

                {resetUserId === u.id ? (
                  <div className="flex items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-2">
                    <input
                      className={TEAM_INPUT_CLS}
                      type="password"
                      value={resetPassword}
                      onChange={(e) => setResetPassword(e.target.value)}
                      placeholder="输入新临时密码（至少 8 位）"
                    />
                    <Button
                      size="sm"
                      disabled={resetPassword.length < 8 || mut.resetAdminPasswordMut.isPending}
                      onClick={() =>
                        mut.resetAdminPasswordMut.mutate(
                          { userId: u.id, newPassword: resetPassword },
                          {
                            onSuccess: () => {
                              setResetUserId(null);
                              setResetPassword('');
                              showToast(`已重置 @${u.username} 密码并撤销历史会话`);
                            },
                            onError: (err) => showToast(err.message),
                          },
                        )
                      }
                    >
                      确认重置
                    </Button>
                  </div>
                ) : null}
              </div>
            );
          })}
        </div>
      </SurfaceCard>
    </div>
  );
}
