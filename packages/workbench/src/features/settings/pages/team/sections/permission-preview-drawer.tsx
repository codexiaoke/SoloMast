import type {
  MemberGroupItem,
  PreviewProjectPermissionsResponse,
  WorkspaceMemberItem,
} from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { useTeamMutations } from '../api/use-team';

interface PermissionPreviewDrawerProps {
  open: boolean;
  workspaceId: string;
  projectId: string;
  projectName: string;
  members: WorkspaceMemberItem[];
  groups: MemberGroupItem[];
  onClose: () => void;
}

const VIS_SIM_OPTIONS = [
  { id: '', label: '保持当前项目可见范围' },
  { id: 'private', label: '假设切换为：私有项目' },
  { id: 'members', label: '假设切换为：指定成员可见' },
  { id: 'team', label: '假设切换为：团队可见' },
];

/** Slide-over drawer for running non-impersonating before/after permission previews (PRD §8.3). */
export function PermissionPreviewDrawer({
  open,
  workspaceId,
  projectId,
  projectName,
  members,
  groups,
  onClose,
}: PermissionPreviewDrawerProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);

  const [targetUserId, setTargetUserId] = useState(members[0]?.userId ?? '');
  const [removeGroupId, setRemoveGroupId] = useState('');
  const [simVisibility, setSimVisibility] = useState('');
  const [result, setResult] = useState<PreviewProjectPermissionsResponse | null>(null);

  const memberOptions = members.map((m) => ({
    id: m.userId,
    label: `${m.displayName || m.username} (@${m.username})`,
  }));
  const groupOptions = [
    { id: '', label: '不模拟移出成员组' },
    ...groups.map((g) => ({ id: g.id, label: `假设移出「${g.name}」` })),
  ];
  const effectiveTarget = targetUserId || members[0]?.userId || '';

  const runPreview = () => {
    if (!effectiveTarget || !projectId) return;
    mut.previewPermissionsMut.mutate(
      {
        projectId,
        body: {
          targetUserId: effectiveTarget,
          hypotheticalVisibility: simVisibility || undefined,
          removeFromGroupIds: removeGroupId ? [removeGroupId] : undefined,
        },
      },
      {
        onSuccess: (data) => setResult(data),
        onError: (err) => showToast(err.message),
      },
    );
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={`保存前权限预览 · ${projectName}`}
      subtitle="对照查看目标成员变更前后的真实有效权限、来源和限制原因，不切换为成员身份"
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            关闭
          </Button>
          <Button
            disabled={!effectiveTarget || mut.previewPermissionsMut.isPending}
            onClick={runPreview}
          >
            {mut.previewPermissionsMut.isPending ? '计算中…' : '执行权限预览'}
          </Button>
        </>
      }
    >
      <div className="space-y-3">
        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">选择预览成员</span>
          <PopoverSelect
            ariaLabel="预览目标成员"
            fullWidth
            value={effectiveTarget}
            options={memberOptions.length > 0 ? memberOptions : [{ id: '', label: '暂无成员' }]}
            onChange={setTargetUserId}
          />
        </div>
        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">模拟变更（可选）</span>
          <div className="grid gap-2">
            <PopoverSelect
              ariaLabel="模拟移出成员组"
              fullWidth
              value={removeGroupId}
              options={groupOptions}
              onChange={setRemoveGroupId}
            />
            <PopoverSelect
              ariaLabel="模拟项目可见范围"
              fullWidth
              value={simVisibility}
              options={VIS_SIM_OPTIONS}
              onChange={setSimVisibility}
            />
          </div>
        </div>
      </div>

      {result ? (
        <div className="space-y-3 border-t border-[var(--sm-hairline)] pt-3">
          <div className="flex flex-wrap items-center gap-2 text-[12.5px]">
            <span className="font-semibold text-[var(--sm-text)]">
              {result.targetDisplayName || result.targetUsername}
            </span>
            <Badge tone={result.after.canView ? 'ok' : 'error'}>
              {result.after.canView ? '可见该项目' : '不可见该项目'}
            </Badge>
            {result.after.visibilitySource ? (
              <span className="text-[12px] text-[var(--sm-text-muted)]">
                来源：{result.after.visibilitySource}
              </span>
            ) : null}
          </div>

          {result.changes.length > 0 ? (
            <div className="space-y-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-bg-well)] p-3 text-[12px]">
              <div className="font-semibold text-[var(--sm-text)]">
                模拟变更影响（{result.changes.length} 项权限将变化）
              </div>
              {result.changes.map((ch) => (
                <div key={ch.permission} className="flex items-center justify-between gap-2">
                  <span>{ch.label}</span>
                  <Badge tone={ch.after ? 'ok' : 'error'}>
                    {ch.before ? '允许' : '拒绝'} → {ch.after ? '允许' : '拒绝'}
                  </Badge>
                </div>
              ))}
            </div>
          ) : null}

          <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
            {result.after.decisions.map((dec) => (
              <div
                key={dec.permission}
                className="flex items-start justify-between gap-2 py-2 text-[12px]"
              >
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="font-medium text-[var(--sm-text)]">{dec.label}</span>
                    {dec.sensitive ? <Badge tone="warn">敏感</Badge> : null}
                  </div>
                  <div className="mt-0.5 text-[11.5px] text-[var(--sm-text-muted)]">
                    {dec.deniedBy
                      ? `限制：${dec.deniedBy}`
                      : dec.sources.length > 0
                        ? dec.sources.map((s) => s.label).join(' + ')
                        : '未授权'}
                  </div>
                </div>
                <Badge tone={dec.allowed ? 'ok' : 'neutral'}>
                  {dec.allowed ? '允许' : '无权限'}
                </Badge>
              </div>
            ))}
          </div>
        </div>
      ) : null}
    </Drawer>
  );
}
