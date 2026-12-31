import type { MemberGroupItem, WorkspaceMemberItem } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface GroupsListProps {
  workspaceId: string;
  canManage: boolean;
  groups: MemberGroupItem[];
  members: WorkspaceMemberItem[];
  onCreateGroup: () => void;
  onEditGroup: (group: MemberGroupItem) => void;
}

/** Tabular collaborator groups list matching Website Management's clean horizontal rows. */
export function GroupsList({
  workspaceId,
  canManage,
  groups,
  members,
  onCreateGroup,
  onEditGroup,
}: GroupsListProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const [search, setSearch] = useState('');

  const memberNameMap = new Map(members.map((m) => [m.userId, m.displayName || m.username]));
  const rows = groups.filter((g) => {
    const q = search.trim().toLowerCase();
    if (!q) return true;
    return [g.name, g.description].join(' ').toLowerCase().includes(q);
  });

  const cols =
    'grid gap-3 py-3 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1.6fr)_130px_160px] items-center';

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <input
          aria-label="搜索成员组"
          name="team-group-search"
          autoComplete="off"
          type="search"
          className={`${TEAM_INPUT_CLS} max-w-64`}
          placeholder="搜索成员组名称或说明"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <span className="ml-auto text-[12px] text-[var(--sm-text-muted)]">共 {rows.length} 组</span>
      </div>

      {rows.length === 0 ? (
        <EmptyState
          title={groups.length ? '没有匹配的成员组' : '尚未创建成员组'}
          description={
            groups.length
              ? '请调整搜索关键字。'
              : '创建前端组、运维组或外包协作组后，可在「项目权限」中按组批量绑定项目角色。'
          }
          action={
            canManage ? (
              <Button variant="secondary" onClick={onCreateGroup}>
                新建成员组
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          <div className={`${cols} hidden text-[12px] text-[var(--sm-text-muted)] lg:grid`}>
            <span>成员组 / 说明</span>
            <span>组内成员</span>
            <span>关联项目</span>
            <span className="text-right">操作</span>
          </div>

          {rows.map((grp) => (
            <div key={grp.id} className={`${cols} text-[13px]`}>
              <div className="min-w-0">
                <button
                  type="button"
                  disabled={!canManage}
                  onClick={() => canManage && onEditGroup(grp)}
                  className="text-left font-semibold text-[var(--sm-text)] hover:underline disabled:no-underline"
                >
                  {grp.name}
                </button>
                <div className="truncate text-[12px] text-[var(--sm-text-muted)]">
                  {grp.description || '未填写职责说明'}
                </div>
              </div>

              <div className="flex flex-wrap items-center gap-1">
                {grp.memberUserIds.length === 0 ? (
                  <span className="text-[12px] text-[var(--sm-text-muted)]">暂无成员</span>
                ) : (
                  grp.memberUserIds.map((uid) => (
                    <Badge key={uid} tone="neutral">
                      {memberNameMap.get(uid) ?? uid}
                    </Badge>
                  ))
                )}
              </div>

              <div>
                <Badge tone={grp.assignedProjectCount > 0 ? 'accent' : 'neutral'}>
                  {grp.assignedProjectCount} 个项目
                </Badge>
              </div>

              <div className="flex items-center justify-end gap-1.5">
                {canManage ? (
                  <>
                    <Button size="sm" variant="ghost" onClick={() => onEditGroup(grp)}>
                      管理成员
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-[var(--sm-danger-text)]"
                      onClick={() =>
                        mut.deleteGroupMut.mutate(grp.id, {
                          onSuccess: () => showToast(`已删除成员组「${grp.name}」`),
                          onError: (err) => showToast(err.message),
                        })
                      }
                    >
                      删除
                    </Button>
                  </>
                ) : (
                  <span className="text-[12px] text-[var(--sm-text-muted)]">—</span>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
