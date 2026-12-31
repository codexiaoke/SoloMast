import type { MemberGroupItem, WorkspaceMemberItem } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface GroupsPanelProps {
  workspaceId: string;
  canManage: boolean;
  groups: MemberGroupItem[];
  members: WorkspaceMemberItem[];
}

/** Manages reusable workspace collaborator groups (e.g., Frontend, Ops, Contractors). */
export function GroupsPanel({ workspaceId, canManage, groups, members }: GroupsPanelProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);

  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [editingGroupId, setEditingGroupId] = useState<string | null>(null);
  const [draftUserIds, setDraftUserIds] = useState<string[]>([]);

  const handleCreate = () => {
    const trimmed = name.trim();
    if (!trimmed) return;
    mut.createGroupMut.mutate(
      { name: trimmed, description: description.trim() || undefined },
      {
        onSuccess: (grp) => {
          setName('');
          setDescription('');
          showToast(`已创建成员组「${grp.name}」`);
        },
        onError: (err) => showToast(err.message),
      },
    );
  };

  const beginEditMembers = (grp: MemberGroupItem) => {
    setEditingGroupId(grp.id);
    setDraftUserIds([...grp.memberUserIds]);
  };

  const toggleUser = (userId: string) => {
    setDraftUserIds((prev) =>
      prev.includes(userId) ? prev.filter((id) => id !== userId) : [...prev, userId],
    );
  };

  const saveMembers = (groupId: string) => {
    mut.setGroupMembersMut.mutate(
      { groupId, userIds: draftUserIds },
      {
        onSuccess: () => {
          setEditingGroupId(null);
          showToast('成员组成员已更新');
        },
        onError: (err) => showToast(err.message),
      },
    );
  };

  const memberName = (uid: string) => {
    const hit = members.find((m) => m.userId === uid);
    return hit ? hit.displayName || hit.username : uid;
  };

  return (
    <div className="space-y-4">
      {canManage ? (
        <SurfaceCard className="space-y-3 p-4">
          <div>
            <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">新建成员组</h3>
            <p className="text-[12px] text-[var(--sm-text-muted)]">
              成员组决定授权给谁，角色决定允许做什么。同一成员组可在不同项目中绑定不同项目角色。
            </p>
          </div>
          <div className="grid gap-2 sm:grid-cols-[200px_1fr_auto]">
            <input
              className={TEAM_INPUT_CLS}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="组名，如 前端组 / 外包组"
            />
            <input
              className={TEAM_INPUT_CLS}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="职责说明（可选）"
            />
            <Button
              size="sm"
              disabled={!name.trim() || mut.createGroupMut.isPending}
              onClick={handleCreate}
            >
              创建成员组
            </Button>
          </div>
        </SurfaceCard>
      ) : null}

      {groups.length === 0 ? (
        <SurfaceCard className="p-6 text-center text-[12.5px] text-[var(--sm-text-muted)]">
          暂无成员组。创建后可在「项目权限与预览」中按组批量分配项目角色。
        </SurfaceCard>
      ) : (
        <div className="grid gap-3 md:grid-cols-2">
          {groups.map((grp) => {
            const editing = editingGroupId === grp.id;
            return (
              <SurfaceCard key={grp.id} className="flex flex-col justify-between space-y-3 p-4">
                <div className="space-y-2">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <div className="flex items-center gap-2">
                        <span className="text-[13.5px] font-semibold text-[var(--sm-text)]">
                          {grp.name}
                        </span>
                        <Badge tone="neutral">{grp.memberUserIds.length} 人</Badge>
                        {grp.assignedProjectCount > 0 ? (
                          <Badge tone="accent">已关联 {grp.assignedProjectCount} 个项目</Badge>
                        ) : null}
                      </div>
                      {grp.description ? (
                        <p className="mt-0.5 text-[12px] text-[var(--sm-text-muted)]">
                          {grp.description}
                        </p>
                      ) : null}
                    </div>
                    {canManage ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        className="text-[var(--sm-danger)]"
                        onClick={() =>
                          mut.deleteGroupMut.mutate(grp.id, {
                            onSuccess: () => showToast(`已删除成员组「${grp.name}」`),
                            onError: (err) => showToast(err.message),
                          })
                        }
                      >
                        删除
                      </Button>
                    ) : null}
                  </div>

                  {editing ? (
                    <div className="space-y-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-2.5">
                      <div className="text-[11.5px] text-[var(--sm-text-muted)]">
                        点击切换该成员组的包含成员：
                      </div>
                      <div className="flex flex-wrap gap-1.5">
                        {members.map((m) => {
                          const selected = draftUserIds.includes(m.userId);
                          return (
                            <button
                              key={m.userId}
                              type="button"
                              aria-pressed={selected}
                              onClick={() => toggleUser(m.userId)}
                              className={cn(
                                'cursor-pointer rounded-full border px-2.5 py-1 text-[11.5px] transition-colors',
                                selected
                                  ? 'border-[var(--sm-accent)] bg-[var(--sm-accent)]/15 font-medium text-[var(--sm-text)]'
                                  : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-surface)] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
                              )}
                            >
                              {selected ? '✓ ' : '+ '}
                              {m.displayName || m.username}
                            </button>
                          );
                        })}
                      </div>
                      <div className="flex justify-end gap-2 pt-1">
                        <Button size="sm" variant="ghost" onClick={() => setEditingGroupId(null)}>
                          取消
                        </Button>
                        <Button
                          size="sm"
                          disabled={mut.setGroupMembersMut.isPending}
                          onClick={() => saveMembers(grp.id)}
                        >
                          保存成员
                        </Button>
                      </div>
                    </div>
                  ) : (
                    <div className="flex flex-wrap gap-1.5">
                      {grp.memberUserIds.length === 0 ? (
                        <span className="text-[12px] text-[var(--sm-text-muted)]">
                          暂无组内成员
                        </span>
                      ) : (
                        grp.memberUserIds.map((uid) => (
                          <Badge key={uid} tone="neutral">
                            {memberName(uid)}
                          </Badge>
                        ))
                      )}
                    </div>
                  )}
                </div>

                {canManage && !editing ? (
                  <div className="flex justify-end border-t border-[var(--sm-hairline)] pt-2">
                    <Button size="sm" variant="secondary" onClick={() => beginEditMembers(grp)}>
                      管理组内成员
                    </Button>
                  </div>
                ) : null}
              </SurfaceCard>
            );
          })}
        </div>
      )}
    </div>
  );
}
