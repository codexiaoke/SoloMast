import type { AdminUserItem, UserRole, Workspace } from '@solomast/api-client';
import { useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

const ACCOUNT_ROLE_OPTIONS: { id: UserRole; label: string }[] = [
  { id: 'member', label: '成员账户（长期）' },
  { id: 'temporary', label: '临时账户（限时自动失效）' },
  { id: 'super_admin', label: '超级管理员' },
];

interface CreateAdminUserModalProps {
  open: boolean;
  workspaceId: string;
  workspaces: Workspace[];
  onClose: () => void;
}

/** Modal dialog for super administrators to provision local member or temporary accounts. */
export function CreateAdminUserModal({
  open,
  workspaceId,
  workspaces,
  onClose,
}: CreateAdminUserModalProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);

  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState<UserRole>('member');
  const [expiryDays, setExpiryDays] = useState('7');
  const [targetTeamId, setTargetTeamId] = useState('');

  const teamOptions = [
    { id: '', label: '暂不加入团队空间（仅建个人空间）' },
    ...workspaces
      .filter((w) => w.kind === 'team')
      .map((w) => ({ id: w.id, label: `同时加入团队：${w.name}` })),
  ];

  const handleSubmit = () => {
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
          onClose();
        },
        onError: (err) => showToast(err.message),
      },
    );
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="创建本地账户"
      subtitle="系统将自动为其创建个人空间，并支持一步加入指定团队空间"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button
            disabled={!username.trim() || password.length < 8 || mut.createAdminUserMut.isPending}
            onClick={handleSubmit}
          >
            {mut.createAdminUserMut.isPending ? '创建中…' : '创建账户'}
          </Button>
        </>
      }
    >
      <div className="space-y-3.5">
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">用户名</span>
            <input
              className={TEAM_INPUT_CLS}
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder="3-64 位字母、数字、._-"
            />
          </div>
          <div className="space-y-1">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">显示昵称（可选）</span>
            <input
              className={TEAM_INPUT_CLS}
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              placeholder="例如：张三"
            />
          </div>
        </div>

        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">初始登录密码</span>
          <input
            type="password"
            className={TEAM_INPUT_CLS}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="至少 8 位字符（首次登录后建议修改）"
          />
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">账户类型</span>
            <PopoverSelect
              ariaLabel="账户类型"
              fullWidth
              value={role}
              options={ACCOUNT_ROLE_OPTIONS}
              onChange={setRole}
            />
          </div>
          {role === 'temporary' ? (
            <div className="space-y-1">
              <span className="text-[12px] font-medium text-[var(--sm-text)]">有效天数</span>
              <input
                className={TEAM_INPUT_CLS}
                value={expiryDays}
                onChange={(e) => setExpiryDays(e.target.value)}
                placeholder="7"
              />
            </div>
          ) : null}
        </div>

        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">
            同步加入团队空间（可选）
          </span>
          <PopoverSelect
            ariaLabel="自动加入团队空间"
            fullWidth
            value={targetTeamId}
            options={teamOptions}
            onChange={setTargetTeamId}
          />
        </div>
      </div>
    </Modal>
  );
}

interface ResetPasswordModalProps {
  user: AdminUserItem | null;
  workspaceId: string;
  onClose: () => void;
}

/** Modal dialog for resetting a user's password and revoking all active sessions immediately. */
export function ResetPasswordModal({ user, workspaceId, onClose }: ResetPasswordModalProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const [newPassword, setNewPassword] = useState('');

  const handleReset = () => {
    if (!user || newPassword.length < 8) return;
    mut.resetAdminPasswordMut.mutate(
      { userId: user.id, newPassword },
      {
        onSuccess: () => {
          setNewPassword('');
          showToast(`已重置 @${user.username} 的密码并强制下线全部历史会话`);
          onClose();
        },
        onError: (err) => showToast(err.message),
      },
    );
  };

  return (
    <Modal
      open={user !== null}
      onClose={onClose}
      title={user ? `重置密码 · @${user.username}` : '重置密码'}
      subtitle="重置后该账户的所有历史登录会话将立即失效，并触发安全中心通知"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button
            disabled={newPassword.length < 8 || mut.resetAdminPasswordMut.isPending}
            onClick={handleReset}
          >
            {mut.resetAdminPasswordMut.isPending ? '重置中…' : '确认重置并踢下线'}
          </Button>
        </>
      }
    >
      <div className="space-y-1.5">
        <span className="text-[12px] font-medium text-[var(--sm-text)]">新临时密码</span>
        <input
          type="password"
          className={TEAM_INPUT_CLS}
          value={newPassword}
          onChange={(e) => setNewPassword(e.target.value)}
          placeholder="至少 8 位字符"
        />
      </div>
    </Modal>
  );
}
