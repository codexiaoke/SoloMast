import type { MemberGroupItem, WorkspaceMemberItem } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { cn } from '../../../../../shared/lib/cn';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface GroupEditorDrawerProps {
  open: boolean;
  workspaceId: string;
  group: MemberGroupItem | null;
  members: WorkspaceMemberItem[];
  onClose: () => void;
}

/** Slide-over drawer for creating/editing a member group and toggling its members in one place. */
export function GroupEditorDrawer({
  open,
  workspaceId,
  group,
  members,
  onClose,
}: GroupEditorDrawerProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);

  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [selectedUserIds, setSelectedUserIds] = useState<string[]>([]);

  useEffect(() => {
    if (!open) return;
    setName(group?.name ?? '');
    setDescription(group?.description ?? '');
    setSelectedUserIds(group?.memberUserIds ? [...group.memberUserIds] : []);
  }, [open, group]);

  const toggleMember = (uid: string) => {
    setSelectedUserIds((prev) =>
      prev.includes(uid) ? prev.filter((id) => id !== uid) : [...prev, uid],
    );
  };

  const busy =
    mut.createGroupMut.isPending ||
    mut.updateGroupMut.isPending ||
    mut.setGroupMembersMut.isPending;

  const handleSave = async () => {
    const trimmed = name.trim();
    if (!trimmed) return;
    try {
      let targetGroupId = group?.id ?? '';
      if (group) {
        await mut.updateGroupMut.mutateAsync({
          groupId: group.id,
          body: { name: trimmed, description: description.trim() || undefined },
        });
      } else {
        const created = await mut.createGroupMut.mutateAsync({
          name: trimmed,
          description: description.trim() || undefined,
        });
        targetGroupId = created.id;
      }
      if (targetGroupId) {
        await mut.setGroupMembersMut.mutateAsync({
          groupId: targetGroupId,
          userIds: selectedUserIds,
        });
      }
      showToast(group ? `已保存成员组「${trimmed}」` : `已创建成员组「${trimmed}」`);
      onClose();
    } catch (err) {
      showToast(err instanceof Error ? err.message : '保存成员组失败');
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={group ? `编辑成员组 · ${group.name}` : '新建成员组'}
      subtitle="成员组用于按职能或外包范围批量授权项目角色，同一组可在不同项目中绑定不同角色"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button disabled={!name.trim() || busy} onClick={() => void handleSave()}>
            {busy ? '保存中…' : '保存成员组'}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">成员组名称</span>
          <input
            className={TEAM_INPUT_CLS}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="例如：前端组 / 运维值班组 / 外包协作组"
          />
        </div>

        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">职责说明（可选）</span>
          <input
            className={TEAM_INPUT_CLS}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="描述该组的协作边界与用途"
          />
        </div>

        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">
              组内成员（已选 {selectedUserIds.length} / {members.length}）
            </span>
          </div>
          <div className="flex flex-wrap gap-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-3">
            {members.length === 0 ? (
              <span className="text-[12px] text-[var(--sm-text-muted)]">当前空间暂无可选成员</span>
            ) : (
              members.map((m) => {
                const selected = selectedUserIds.includes(m.userId);
                return (
                  <button
                    key={m.userId}
                    type="button"
                    aria-pressed={selected}
                    onClick={() => toggleMember(m.userId)}
                    className={cn(
                      'cursor-pointer rounded-full border px-2.5 py-1 text-[12px] transition-colors',
                      selected
                        ? 'border-[var(--sm-accent-border)] bg-[var(--sm-accent-fill)] font-medium text-[var(--sm-accent-text)]'
                        : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
                    )}
                  >
                    {selected ? '✓ ' : '+ '}
                    {m.displayName || m.username}
                    <span className="ml-1 opacity-70">@{m.username}</span>
                  </button>
                );
              })
            )}
          </div>
        </div>
      </div>
    </Drawer>
  );
}
