import type { WorkspaceInvitationItem, WorkspaceRole } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface InvitationsCardProps {
  workspaceId: string;
  invitations: WorkspaceInvitationItem[];
}

const ROLE_OPTIONS: { id: WorkspaceRole; label: string }[] = [
  { id: 'member', label: '普通成员' },
  { id: 'admin', label: '空间管理员' },
];

const ACCOUNT_ROLE_OPTIONS: { id: 'member' | 'temporary'; label: string }[] = [
  { id: 'member', label: '长期成员账户' },
  { id: 'temporary', label: '限时临时账户' },
];

const INVITE_STATUS_LABEL: Record<string, { label: string; tone: 'ok' | 'warn' | 'neutral' }> = {
  pending: { label: '待接受', tone: 'warn' },
  accepted: { label: '已加入', tone: 'ok' },
  revoked: { label: '已撤销', tone: 'neutral' },
  expired: { label: '已过期', tone: 'neutral' },
};

/** Generates single-use workspace invitation links and manages pending invitation records. */
export function InvitationsCard({ workspaceId, invitations }: InvitationsCardProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);

  const [inviteRole, setInviteRole] = useState<WorkspaceRole>('member');
  const [inviteAcctRole, setInviteAcctRole] = useState<'member' | 'temporary'>('member');
  const [inviteNote, setInviteNote] = useState('');
  const [inviteHours, setInviteHours] = useState('72');
  const [latestLink, setLatestLink] = useState('');

  const handleCreateInvite = () => {
    const hours = Number.parseInt(inviteHours, 10) || 72;
    mut.createInvitationMut.mutate(
      {
        role: inviteRole,
        accountRole: inviteAcctRole,
        note: inviteNote.trim() || undefined,
        expiresInHours: hours,
      },
      {
        onSuccess: (res) => {
          const origin = typeof window !== 'undefined' ? window.location.origin : '';
          setLatestLink(`${origin}${res.invitePath}`);
          setInviteNote('');
          showToast('已生成一次性邀请链接');
        },
        onError: (err) => showToast(err.message),
      },
    );
  };

  return (
    <div className="space-y-4">
      <SurfaceCard className="space-y-3 p-4">
        <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">生成一次性邀请链接</h3>
        <div className="grid gap-2 sm:grid-cols-3">
          <PopoverSelect
            ariaLabel="邀请空间角色"
            fullWidth
            value={inviteRole}
            options={ROLE_OPTIONS}
            onChange={setInviteRole}
          />
          <PopoverSelect
            ariaLabel="邀请账号类型"
            fullWidth
            value={inviteAcctRole}
            options={ACCOUNT_ROLE_OPTIONS}
            onChange={setInviteAcctRole}
          />
          <input
            className={TEAM_INPUT_CLS}
            value={inviteHours}
            onChange={(e) => setInviteHours(e.target.value)}
            placeholder="有效小时 (72)"
          />
        </div>
        <input
          className={TEAM_INPUT_CLS}
          value={inviteNote}
          onChange={(e) => setInviteNote(e.target.value)}
          placeholder="邀请备注（可选，例如：前端重构协作）"
        />
        <div className="flex items-center justify-between gap-2">
          <span className="text-[11.5px] text-[var(--sm-text-muted)]">
            受邀人可直接注册本地账号或用现有账号接受邀请。
          </span>
          <Button
            size="sm"
            disabled={mut.createInvitationMut.isPending}
            onClick={handleCreateInvite}
          >
            生成邀请链接
          </Button>
        </div>
        {latestLink ? (
          <div className="flex items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-accent)]/40 bg-[var(--sm-bg-well)] p-2">
            <code className="sm-mono min-w-0 flex-1 truncate text-[11.5px] text-[var(--sm-text)]">
              {latestLink}
            </code>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                void navigator.clipboard?.writeText(latestLink);
                showToast('邀请链接已复制');
              }}
            >
              复制
            </Button>
          </div>
        ) : null}
      </SurfaceCard>

      {invitations.length > 0 ? (
        <SurfaceCard className="p-4">
          <h3 className="mb-2 text-[13px] font-semibold text-[var(--sm-text)]">邀请记录</h3>
          <div className="divide-y divide-[var(--sm-hairline)] text-[12px]">
            {invitations.map((inv) => {
              const st = INVITE_STATUS_LABEL[inv.status] ?? {
                label: inv.status,
                tone: 'neutral' as const,
              };
              return (
                <div
                  key={inv.id}
                  className="flex flex-wrap items-center justify-between gap-2 py-2"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone={st.tone}>{st.label}</Badge>
                    <span className="text-[var(--sm-text)]">
                      {inv.role === 'admin' ? '空间管理员' : '普通成员'} ·{' '}
                      {inv.accountRole === 'temporary' ? '临时账户' : '长期成员'}
                    </span>
                    {inv.note ? (
                      <span className="text-[var(--sm-text-muted)]">· {inv.note}</span>
                    ) : null}
                    <span className="text-[11px] text-[var(--sm-text-muted)]">
                      到期 {new Date(inv.expiresAt).toLocaleString()}
                    </span>
                  </div>
                  {inv.status === 'pending' ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-[var(--sm-danger)]"
                      onClick={() =>
                        mut.revokeInvitationMut.mutate(inv.id, {
                          onSuccess: () => showToast('已撤销邀请链接'),
                          onError: (err) => showToast(err.message),
                        })
                      }
                    >
                      撤销
                    </Button>
                  ) : null}
                </div>
              );
            })}
          </div>
        </SurfaceCard>
      ) : null}
    </div>
  );
}
