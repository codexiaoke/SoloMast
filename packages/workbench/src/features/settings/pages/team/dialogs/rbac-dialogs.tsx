import type {
  MemberGroupItem,
  PermissionCatalogItem,
  PermissionEffect,
  ProjectRole,
  ProjectSubjectType,
  RoleCatalogItem,
  WorkspaceMemberItem,
} from '@solomast/api-client';
import { useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

const SUBJECT_TYPE_OPTIONS: { id: ProjectSubjectType; label: string }[] = [
  { id: 'user', label: '个人成员' },
  { id: 'group', label: '成员组' },
];

const EFFECT_OPTIONS: { id: PermissionEffect; label: string }[] = [
  { id: 'allow', label: '显式允许（可用于敏感权限单独授权）' },
  { id: 'deny', label: '显式限制（优先级高于角色与成员组）' },
];

interface AddRoleAssignmentModalProps {
  open: boolean;
  workspaceId: string;
  projectId: string;
  members: WorkspaceMemberItem[];
  groups: MemberGroupItem[];
  roles: RoleCatalogItem[];
  onClose: () => void;
}

/** Modal dialog for assigning a built-in project role to a member or member group. */
export function AddRoleAssignmentModal({
  open,
  workspaceId,
  projectId,
  members,
  groups,
  roles,
  onClose,
}: AddRoleAssignmentModalProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const [subjectType, setSubjectType] = useState<ProjectSubjectType>('user');
  const [subjectId, setSubjectId] = useState('');
  const [role, setRole] = useState<ProjectRole>('developer');

  const subjectOptions =
    subjectType === 'user'
      ? members.map((m) => ({
          id: m.userId,
          label: `${m.displayName || m.username} (@${m.username})`,
        }))
      : groups.map((g) => ({ id: g.id, label: g.name }));
  const effectiveSubjectId =
    subjectOptions.find((o) => o.id === subjectId)?.id ?? subjectOptions[0]?.id ?? '';
  const roleOptions =
    roles.length > 0
      ? roles.map((r) => ({ id: r.role, label: r.label }))
      : [{ id: 'developer' as ProjectRole, label: '开发者' }];
  const activeRoleMeta = roles.find((r) => r.role === role);

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="分配项目角色"
      subtitle="按内置角色模板为成员或成员组授予项目协作权限（生产与密钥明文仍需单独授予）"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button
            disabled={!effectiveSubjectId || mut.createAssignmentMut.isPending}
            onClick={() =>
              mut.createAssignmentMut.mutate(
                {
                  projectId,
                  body: { subjectType, subjectId: effectiveSubjectId, role },
                },
                {
                  onSuccess: () => {
                    showToast('已添加项目角色授权');
                    onClose();
                  },
                  onError: (err) => showToast(err.message),
                },
              )
            }
          >
            确认分配
          </Button>
        </>
      }
    >
      <div className="space-y-3.5">
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">授权对象类型</span>
            <PopoverSelect
              ariaLabel="授权对象类型"
              fullWidth
              value={subjectType}
              options={SUBJECT_TYPE_OPTIONS}
              onChange={(v) => {
                setSubjectType(v);
                setSubjectId('');
              }}
            />
          </div>
          <div className="space-y-1">
            <span className="text-[12px] font-medium text-[var(--sm-text)]">选择对象</span>
            <PopoverSelect
              ariaLabel="选择授权对象"
              fullWidth
              value={effectiveSubjectId}
              options={
                subjectOptions.length > 0 ? subjectOptions : [{ id: '', label: '暂无可选项' }]
              }
              onChange={setSubjectId}
            />
          </div>
        </div>
        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">项目角色模板</span>
          <PopoverSelect
            ariaLabel="项目角色模板"
            fullWidth
            value={role}
            options={roleOptions}
            onChange={setRole}
          />
          {activeRoleMeta ? (
            <p className="pt-0.5 text-[11.5px] text-[var(--sm-text-muted)]">
              {activeRoleMeta.description}
            </p>
          ) : null}
        </div>
      </div>
    </Modal>
  );
}

interface AddOverrideModalProps {
  open: boolean;
  workspaceId: string;
  projectId: string;
  members: WorkspaceMemberItem[];
  permissions: PermissionCatalogItem[];
  onClose: () => void;
}

/** Modal dialog for granting sensitive permissions or applying explicit per-user denials. */
export function AddOverrideModal({
  open,
  workspaceId,
  projectId,
  members,
  permissions,
  onClose,
}: AddOverrideModalProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);
  const [userId, setUserId] = useState(members[0]?.userId ?? '');
  const [permission, setPermission] = useState('project.deploy.prod');
  const [effect, setEffect] = useState<PermissionEffect>('allow');
  const [reason, setReason] = useState('');

  const memberOptions = members.map((m) => ({
    id: m.userId,
    label: `${m.displayName || m.username} (@${m.username})`,
  }));
  const permOptions =
    permissions.length > 0
      ? permissions.map((p) => ({
          id: p.key,
          label: p.sensitive ? `${p.label}（敏感权限）` : p.label,
        }))
      : [{ id: 'project.deploy.prod', label: '生产发布与回滚（敏感权限）' }];
  const effectiveUserId = userId || members[0]?.userId || '';

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="添加个人权限规则"
      subtitle="为单个成员单独增授敏感操作权限，或显式限制某项操作（限制永远优先于角色和成员组）"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button
            disabled={!effectiveUserId || mut.upsertOverrideMut.isPending}
            onClick={() =>
              mut.upsertOverrideMut.mutate(
                {
                  projectId,
                  body: {
                    userId: effectiveUserId,
                    permission,
                    effect,
                    reason: reason.trim() || undefined,
                  },
                },
                {
                  onSuccess: () => {
                    setReason('');
                    showToast('已保存个人权限规则');
                    onClose();
                  },
                  onError: (err) => showToast(err.message),
                },
              )
            }
          >
            保存规则
          </Button>
        </>
      }
    >
      <div className="space-y-3.5">
        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">目标成员</span>
          <PopoverSelect
            ariaLabel="选择成员"
            fullWidth
            value={effectiveUserId}
            options={memberOptions.length > 0 ? memberOptions : [{ id: '', label: '暂无成员' }]}
            onChange={setUserId}
          />
        </div>
        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">权限项</span>
          <PopoverSelect
            ariaLabel="选择具体权限项"
            fullWidth
            value={permission}
            options={permOptions}
            onChange={setPermission}
          />
        </div>
        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">规则效果</span>
          <PopoverSelect
            ariaLabel="授权效果"
            fullWidth
            value={effect}
            options={EFFECT_OPTIONS}
            onChange={setEffect}
          />
        </div>
        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">原因说明（可选）</span>
          <input
            className={TEAM_INPUT_CLS}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder="例如：值班临时放行 / 外包只读期限制推送"
          />
        </div>
      </div>
    </Modal>
  );
}
