import type { WorkspaceRole } from '@solomast/api-client';
import { useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface MemberInviteDrawerProps {
  open: boolean;
  workspaceId: string;
  initialMode?: 'invite' | 'direct';
  onClose: () => void;
}

const ROLE_OPTIONS: { id: WorkspaceRole; label: string }[] = [
  { id: 'member', label: '普通成员' },
  { id: 'admin', label: '空间管理员' },
];

const ACCOUNT_ROLE_OPTIONS: { id: 'member' | 'temporary'; label: string }[] = [
  { id: 'member', label: '长期成员账户' },
  { id: 'temporary', label: '限时临时账户（自动过期）' },
];

/** Slide-over drawer for inviting collaborators via one-time link or adding existing local accounts. */
export function MemberInviteDrawer({
  open,
  workspaceId,
  initialMode = 'invite',
  onClose,
}: MemberInviteDrawerProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);

  const [mode, setMode] = useState<'invite' | 'direct'>(initialMode);
  const [username, setUsername] = useState('');
  const [directRole, setDirectRole] = useState<WorkspaceRole>('member');

  const [inviteRole, setInviteRole] = useState<WorkspaceRole>('member');
  const [acctRole, setAcctRole] = useState<'member' | 'temporary'>('member');
  const [hours, setHours] = useState('72');
  const [targetUsername, setTargetUsername] = useState('');
  const [note, setNote] = useState('');
  const [latestLink, setLatestLink] = useState('');

  const handleDirectAdd = () => {
    if (!username.trim()) return;
    mut.addMemberMut.mutate(
      { username: username.trim(), role: directRole },
      {
        onSuccess: (m) => {
          setUsername('');
          showToast(`已添加 ${m.displayName || m.username} 加入空间`);
          onClose();
        },
        onError: (err) => showToast(err.message),
      },
    );
  };

  const handleGenerateInvite = () => {
    mut.createInvitationMut.mutate(
      {
        role: inviteRole,
        accountRole: acctRole,
        targetUsername: targetUsername.trim() || undefined,
        note: note.trim() || undefined,
        expiresInHours: Number.parseInt(hours, 10) || 72,
      },
      {
        onSuccess: (res) => {
          const origin = typeof window !== 'undefined' ? window.location.origin : '';
          setLatestLink(`${origin}${res.invitePath}`);
          setNote('');
          setTargetUsername('');
          showToast('已生成一次性邀请链接');
        },
        onError: (err) => showToast(err.message),
      },
    );
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title="添加或邀请团队成员"
      subtitle="通过一次性邀请链接自助加入，或直接拉入本面板已有本地账户"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            关闭
          </Button>
          {mode === 'invite' ? (
            <Button disabled={mut.createInvitationMut.isPending} onClick={handleGenerateInvite}>
              {mut.createInvitationMut.isPending ? '生成中…' : '生成邀请链接'}
            </Button>
          ) : (
            <Button
              disabled={!username.trim() || mut.addMemberMut.isPending}
              onClick={handleDirectAdd}
            >
              {mut.addMemberMut.isPending ? '添加中…' : '立即添加到空间'}
            </Button>
          )}
        </>
      }
    >
      <SegmentedControl<'invite' | 'direct'>
        ariaLabel="成员添加方式"
        value={mode}
        options={[
          { id: 'invite', label: '一次性邀请链接' },
          { id: 'direct', label: '直接添加已有账户' },
        ]}
        onChange={setMode}
      />

      {mode === 'invite' ? (
        <div className="space-y-3.5">
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <span className="text-[12px] font-medium text-[var(--sm-text)]">
                加入后的空间角色
              </span>
              <PopoverSelect
                ariaLabel="邀请空间角色"
                fullWidth
                value={inviteRole}
                options={ROLE_OPTIONS}
                onChange={setInviteRole}
              />
            </div>
            <div className="space-y-1">
              <span className="text-[12px] font-medium text-[var(--sm-text)]">链接有效小时数</span>
              <input
                className={TEAM_INPUT_CLS}
                value={hours}
                onChange={(e) => setHours(e.target.value)}
                placeholder="72"
              />
            </div>
          </div>

          <div className="space-y-1">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">
              新注册账户类型（已有账号接受时沿用原类型）
            </span>
            <PopoverSelect
              ariaLabel="邀请账号类型"
              fullWidth
              value={acctRole}
              options={ACCOUNT_ROLE_OPTIONS}
              onChange={setAcctRole}
            />
          </div>

          <div className="space-y-1">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">
              建议用户名（可选）
            </span>
            <input
              className={TEAM_INPUT_CLS}
              value={targetUsername}
              onChange={(e) => setTargetUsername(e.target.value)}
              placeholder="例如 alice"
            />
          </div>

          <div className="space-y-1">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">邀请备注（可选）</span>
            <input
              className={TEAM_INPUT_CLS}
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder="例如：前端重构期协作邀请"
            />
          </div>

          {latestLink ? (
            <div className="space-y-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-accent-border)] bg-[var(--sm-bg-well)] p-3">
              <div className="text-[12px] font-medium text-[var(--sm-text)]">
                一次性邀请链接（仅展示一次，请立即发送给协作者）
              </div>
              <div className="flex items-center gap-2">
                <code className="sm-mono min-w-0 flex-1 truncate rounded bg-[var(--sm-bg-elevated)] px-2 py-1.5 text-[11.5px] text-[var(--sm-text)]">
                  {latestLink}
                </code>
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => {
                    void navigator.clipboard?.writeText(latestLink);
                    showToast('邀请链接已复制到剪贴板');
                  }}
                >
                  复制
                </Button>
              </div>
            </div>
          ) : null}
        </div>
      ) : (
        <div className="space-y-3.5">
          <p className="text-[12px] text-[var(--sm-text-muted)]">
            直接把本面板已经存在的活跃本地账户拉入当前团队空间，对方切换空间即可访问。
          </p>
          <div className="space-y-1">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">本地账户用户名</span>
            <input
              className={TEAM_INPUT_CLS}
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder="输入用户名，例如 alice"
            />
          </div>
          <div className="space-y-1">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">空间角色</span>
            <PopoverSelect
              ariaLabel="成员空间角色"
              fullWidth
              value={directRole}
              options={ROLE_OPTIONS}
              onChange={setDirectRole}
            />
          </div>
        </div>
      )}
    </Drawer>
  );
}
