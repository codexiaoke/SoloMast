import type {
  MemberGroupItem,
  PreviewProjectPermissionsResponse,
  WorkspaceMemberItem,
} from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { useTeamMutations } from '../api/use-team';

interface PermissionPreviewCardProps {
  workspaceId: string;
  projectId: string;
  members: WorkspaceMemberItem[];
  groups: MemberGroupItem[];
}

const VIS_SIM_OPTIONS = [
  { id: '', label: '保持当前项目可见范围' },
  { id: 'private', label: '假设切换为：私有项目' },
  { id: 'members', label: '假设切换为：指定成员可见' },
  { id: 'team', label: '假设切换为：团队可见' },
];

/** Evaluates effective project permissions and simulates before/after changes safely (PRD §8.3). */
export function PermissionPreviewCard({
  workspaceId,
  projectId,
  members,
  groups,
}: PermissionPreviewCardProps) {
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
    <SurfaceCard className="space-y-3 p-4">
      <div>
        <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
          保存前权限预览（不切换身份）
        </h3>
        <p className="text-[12px] text-[var(--sm-text-muted)]">
          选择成员并可选模拟变更，对照查看其实际可见性、每项权限的生效来源与拒绝原因。
        </p>
      </div>

      <div className="grid gap-2 md:grid-cols-3">
        <PopoverSelect
          ariaLabel="预览目标成员"
          fullWidth
          value={effectiveTarget}
          options={memberOptions.length > 0 ? memberOptions : [{ id: '', label: '暂无成员' }]}
          onChange={setTargetUserId}
        />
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

      <div className="flex justify-end">
        <Button
          size="sm"
          disabled={!effectiveTarget || mut.previewPermissionsMut.isPending}
          onClick={runPreview}
        >
          {mut.previewPermissionsMut.isPending ? '计算中…' : '执行权限预览'}
        </Button>
      </div>

      {result ? (
        <div className="space-y-3 border-t border-[var(--sm-hairline)] pt-3">
          <div className="flex flex-wrap items-center gap-2 text-[12px]">
            <span className="font-medium text-[var(--sm-text)]">
              {result.targetDisplayName || result.targetUsername}
            </span>
            <Badge tone={result.after.canView ? 'ok' : 'error'}>
              {result.after.canView ? '可见该项目' : '不可见该项目'}
            </Badge>
            {result.after.visibilitySource ? (
              <span className="text-[var(--sm-text-muted)]">
                来源：{result.after.visibilitySource}
              </span>
            ) : null}
          </div>

          {result.changes.length > 0 ? (
            <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-warn)]/40 bg-[var(--sm-bg-well)] p-2.5 text-[12px]">
              <div className="mb-1 font-medium text-[var(--sm-text)]">
                变更影响（{result.changes.length} 项权限将变化）
              </div>
              <div className="space-y-1">
                {result.changes.map((ch) => (
                  <div key={ch.permission} className="flex items-center justify-between gap-2">
                    <span>{ch.label}</span>
                    <Badge tone={ch.after ? 'ok' : 'error'}>
                      {ch.before ? '允许' : '拒绝'} → {ch.after ? '允许' : '拒绝'}（{ch.summary}）
                    </Badge>
                  </div>
                ))}
              </div>
            </div>
          ) : null}

          <div className="grid gap-1.5 sm:grid-cols-2">
            {result.after.decisions.map((dec) => (
              <div
                key={dec.permission}
                className="flex items-start justify-between gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] px-2.5 py-2 text-[12px]"
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    <span className="font-medium text-[var(--sm-text)]">{dec.label}</span>
                    {dec.sensitive ? <Badge tone="warn">敏感</Badge> : null}
                  </div>
                  <div className="mt-0.5 text-[11px] text-[var(--sm-text-muted)]">
                    {dec.deniedBy
                      ? `限制：${dec.deniedBy}`
                      : dec.sources.length > 0
                        ? dec.sources.map((s) => s.label).join(' + ')
                        : '未授权'}
                    {dec.expiresAt
                      ? ` · 到期 ${new Date(dec.expiresAt).toLocaleDateString()}`
                      : null}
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
    </SurfaceCard>
  );
}
