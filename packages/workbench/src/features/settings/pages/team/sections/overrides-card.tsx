import type {
  PermissionCatalogItem,
  PermissionEffect,
  ProjectPermissionOverrideItem,
  WorkspaceMemberItem,
} from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { TEAM_INPUT_CLS, useTeamMutations } from '../api/use-team';

interface OverridesCardProps {
  workspaceId: string;
  projectId: string;
  members: WorkspaceMemberItem[];
  permissions: PermissionCatalogItem[];
  overrides: ProjectPermissionOverrideItem[];
}

const EFFECT_OPTIONS: { id: PermissionEffect; label: string }[] = [
  { id: 'allow', label: '显式允许（含敏感权限）' },
  { id: 'deny', label: '显式限制（优先于角色/组）' },
];

/** Manages per-user explicit allow/deny project permission overrides (PRD §8.3). */
export function OverridesCard({
  workspaceId,
  projectId,
  members,
  permissions,
  overrides,
}: OverridesCardProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);

  const [overrideUserId, setOverrideUserId] = useState(members[0]?.userId ?? '');
  const [overridePerm, setOverridePerm] = useState('project.deploy.prod');
  const [overrideEffect, setOverrideEffect] = useState<PermissionEffect>('allow');
  const [overrideReason, setOverrideReason] = useState('');

  const permOptions = permissions.map((p) => ({
    id: p.key,
    label: p.sensitive ? `${p.label}（敏感）` : p.label,
  }));
  const memberOptions = members.map((m) => ({
    id: m.userId,
    label: m.displayName || m.username,
  }));
  const effectiveUser = overrideUserId || members[0]?.userId || '';

  return (
    <SurfaceCard className="space-y-3 p-4">
      <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
        个人权限加减与敏感授权（{overrides.length}）
      </h3>
      <div className="grid gap-2 sm:grid-cols-2">
        <PopoverSelect
          ariaLabel="选择成员"
          fullWidth
          value={effectiveUser}
          options={memberOptions.length > 0 ? memberOptions : [{ id: '', label: '暂无成员' }]}
          onChange={setOverrideUserId}
        />
        <PopoverSelect
          ariaLabel="授权效果"
          fullWidth
          value={overrideEffect}
          options={EFFECT_OPTIONS}
          onChange={setOverrideEffect}
        />
      </div>
      <PopoverSelect
        ariaLabel="选择具体权限项"
        fullWidth
        value={overridePerm}
        options={
          permOptions.length > 0
            ? permOptions
            : [{ id: 'project.deploy.prod', label: '生产发布与回滚（敏感）' }]
        }
        onChange={setOverridePerm}
      />
      <div className="grid gap-2 sm:grid-cols-[1fr_auto]">
        <input
          className={TEAM_INPUT_CLS}
          value={overrideReason}
          onChange={(e) => setOverrideReason(e.target.value)}
          placeholder="原因说明（如：外包只读限制 / 值班临时授权）"
        />
        <Button
          size="sm"
          disabled={!effectiveUser || mut.upsertOverrideMut.isPending}
          onClick={() =>
            mut.upsertOverrideMut.mutate(
              {
                projectId,
                body: {
                  userId: effectiveUser,
                  permission: overridePerm,
                  effect: overrideEffect,
                  reason: overrideReason.trim() || undefined,
                },
              },
              {
                onSuccess: () => {
                  setOverrideReason('');
                  showToast('已保存个人权限规则');
                },
                onError: (err) => showToast(err.message),
              },
            )
          }
        >
          保存规则
        </Button>
      </div>
      <div className="divide-y divide-[var(--sm-hairline)] text-[12px]">
        {overrides.map((o) => (
          <div key={o.id} className="flex items-center justify-between gap-2 py-2">
            <div className="min-w-0 space-y-0.5">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="font-medium text-[var(--sm-text)]">
                  {o.displayName || o.username}
                </span>
                <Badge tone={o.effect === 'deny' ? 'error' : 'ok'}>
                  {o.effect === 'deny' ? '限制' : '允许'}
                </Badge>
                <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
                  {o.permission}
                </span>
              </div>
              {o.reason ? (
                <div className="text-[11px] text-[var(--sm-text-muted)]">{o.reason}</div>
              ) : null}
            </div>
            <Button
              size="sm"
              variant="ghost"
              className="text-[var(--sm-danger)]"
              onClick={() =>
                mut.deleteOverrideMut.mutate(
                  { projectId, overrideId: o.id },
                  {
                    onSuccess: () => showToast('已删除权限覆盖规则'),
                    onError: (err) => showToast(err.message),
                  },
                )
              }
            >
              删除
            </Button>
          </div>
        ))}
      </div>
    </SurfaceCard>
  );
}
