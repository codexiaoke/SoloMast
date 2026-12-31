import type { WorkspaceInvitationItem } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface InvitationsListProps {
  workspaceId: string;
  isTeamWorkspace: boolean;
  canManage: boolean;
  invitations: WorkspaceInvitationItem[];
  onCreateInvite: () => void;
  onUpgradeToTeam: () => void;
}

const STATUS_FILTER_OPTIONS = [
  { id: '', label: '全部状态' },
  { id: 'pending', label: '待接受' },
  { id: 'accepted', label: '已加入' },
  { id: 'revoked', label: '已撤销' },
  { id: 'expired', label: '已过期' },
];

const STATUS_BADGE: Record<string, { label: string; tone: 'ok' | 'warn' | 'neutral' }> = {
  pending: { label: '待接受', tone: 'warn' },
  accepted: { label: '已加入', tone: 'ok' },
  revoked: { label: '已撤销', tone: 'neutral' },
  expired: { label: '已过期', tone: 'neutral' },
};

/** Tabular invitation ledger with status filtering and instant revocation. */
export function InvitationsList({
  workspaceId,
  isTeamWorkspace,
  canManage,
  invitations,
  onCreateInvite,
  onUpgradeToTeam,
}: InvitationsListProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState('');

  if (!isTeamWorkspace) {
    return (
      <EmptyState
        title="当前处于个人空间"
        description="将个人空间升级为团队空间后，即可生成一次性邀请链接，让协作者自助注册或直接加入。"
        action={
          <Button variant="secondary" onClick={onUpgradeToTeam}>
            升级为团队空间
          </Button>
        }
      />
    );
  }

  const rows = invitations.filter((inv) => {
    if (statusFilter && inv.status !== statusFilter) return false;
    const q = search.trim().toLowerCase();
    if (!q) return true;
    return [inv.note, inv.targetUsername, inv.createdByName, inv.role, inv.status]
      .join(' ')
      .toLowerCase()
      .includes(q);
  });

  const cols =
    'grid gap-3 py-3 lg:grid-cols-[minmax(0,1.6fr)_minmax(0,0.9fr)_minmax(0,0.8fr)_minmax(0,1fr)_100px] items-center';

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <input
          aria-label="搜索邀请记录"
          name="team-invitation-search"
          autoComplete="off"
          type="search"
          className={`${TEAM_INPUT_CLS} max-w-64`}
          placeholder="搜索备注、目标用户名或邀请人"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <PopoverSelect
          ariaLabel="邀请状态筛选"
          value={statusFilter}
          options={STATUS_FILTER_OPTIONS}
          onChange={setStatusFilter}
        />
        <span className="ml-auto text-[12px] text-[var(--sm-text-muted)]">共 {rows.length} 条</span>
      </div>

      {rows.length === 0 ? (
        <EmptyState
          title={invitations.length ? '没有匹配的邀请记录' : '尚未生成邀请链接'}
          description={
            invitations.length
              ? '请调整搜索关键字或状态筛选。'
              : '生成一次性邀请链接发送给协作者，对方可自助创建本地账号并直接加入当前团队空间。'
          }
          action={
            canManage ? (
              <Button variant="secondary" onClick={onCreateInvite}>
                生成邀请链接
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          <div className={`${cols} hidden text-[12px] text-[var(--sm-text-muted)] lg:grid`}>
            <span>受邀角色与备注</span>
            <span>账户类型</span>
            <span>邀请人</span>
            <span>状态与有效期</span>
            <span className="text-right">操作</span>
          </div>

          {rows.map((inv) => {
            const st = STATUS_BADGE[inv.status] ?? { label: inv.status, tone: 'neutral' as const };
            return (
              <div key={inv.id} className={`${cols} text-[13px]`}>
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="font-semibold text-[var(--sm-text)]">
                      {inv.role === 'admin' ? '空间管理员' : '普通成员'}
                    </span>
                    {inv.targetUsername ? (
                      <span className="sm-mono text-[12px] text-[var(--sm-text-muted)]">
                        @{inv.targetUsername}
                      </span>
                    ) : null}
                  </div>
                  <div className="truncate text-[12px] text-[var(--sm-text-muted)]">
                    {inv.note || '无备注'}
                  </div>
                </div>

                <div>
                  <Badge tone={inv.accountRole === 'temporary' ? 'warn' : 'neutral'}>
                    {inv.accountRole === 'temporary' ? '限时临时账户' : '长期成员账户'}
                  </Badge>
                </div>

                <div className="text-[12.5px] text-[var(--sm-text-muted)]">
                  @{inv.createdByName || '管理员'}
                </div>

                <div className="space-y-0.5">
                  <Badge tone={st.tone}>{st.label}</Badge>
                  <div className="text-[11.5px] text-[var(--sm-text-muted)]">
                    到期 {new Date(inv.expiresAt).toLocaleString()}
                  </div>
                </div>

                <div className="flex justify-end">
                  {canManage && inv.status === 'pending' ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-[var(--sm-danger-text)]"
                      onClick={() =>
                        mut.revokeInvitationMut.mutate(inv.id, {
                          onSuccess: () => showToast('已撤销邀请链接'),
                          onError: (err) => showToast(err.message),
                        })
                      }
                    >
                      撤销
                    </Button>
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
