import type { MemberGroupItem, Project, WorkspaceMemberItem } from '@solomast/api-client';
import { useState } from 'react';

import { PlusIcon, ShieldIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { useProjectAccessQuery, useTeamMutations } from '../api/use-team';
import { AddOverrideModal, AddRoleAssignmentModal } from '../dialogs/rbac-dialogs';
import { PermissionPreviewDrawer } from './permission-preview-drawer';

interface ProjectRbacPanelProps {
  workspaceId: string;
  canManage: boolean;
  projects: Project[];
  members: WorkspaceMemberItem[];
  groups: MemberGroupItem[];
}

const VISIBILITY_OPTIONS: { id: 'private' | 'team' | 'members'; label: string }[] = [
  { id: 'private', label: '私有项目（不继承成员组）' },
  { id: 'members', label: '指定成员可见（支持成员组）' },
  { id: 'team', label: '团队可见（空间成员看概况）' },
];

/** Clean tabular project RBAC panel with modal editors and slide-over permission preview drawer. */
export function ProjectRbacPanel({
  workspaceId,
  canManage,
  projects,
  members,
  groups,
}: ProjectRbacPanelProps) {
  const showToast = useToastStore((s) => s.show);
  const mut = useTeamMutations(workspaceId);

  const [selectedProjectId, setSelectedProjectId] = useState(projects[0]?.id ?? '');
  const [roleModalOpen, setRoleModalOpen] = useState(false);
  const [overrideModalOpen, setOverrideModalOpen] = useState(false);
  const [previewOpen, setPreviewOpen] = useState(false);

  const activeProjectId = selectedProjectId || projects[0]?.id || '';
  const activeProject = projects.find((p) => p.id === activeProjectId);
  const accessQ = useProjectAccessQuery(workspaceId, activeProjectId, canManage);

  if (!canManage) {
    return (
      <EmptyState
        title="需要空间管理权限"
        description="仅空间所有者与管理员可管理项目可见范围、角色授权与保存前权限预览。"
      />
    );
  }

  if (projects.length === 0) {
    return (
      <EmptyState
        title="当前工作空间暂无项目"
        description="请先在左侧「项目列表」创建一个项目，再回到此处配置项目角色与细粒度权限。"
      />
    );
  }

  const assignments = accessQ.data?.assignments ?? [];
  const overrides = accessQ.data?.overrides ?? [];
  const roleLabelMap = new Map((accessQ.data?.roles ?? []).map((r) => [r.role, r.label]));

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-2 border-b border-[var(--sm-hairline)] pb-3">
        <PopoverSelect
          ariaLabel="选择目标项目"
          prefixLabel="项目"
          value={activeProjectId}
          options={projects.map((p) => ({ id: p.id, label: p.name }))}
          onChange={setSelectedProjectId}
        />
        <PopoverSelect
          ariaLabel="项目可见范围"
          prefixLabel="可见范围"
          value={activeProject?.visibility ?? 'private'}
          options={VISIBILITY_OPTIONS}
          onChange={(nextVis) =>
            mut.updateProjectVisibilityMut.mutate(
              { projectId: activeProjectId, visibility: nextVis },
              {
                onSuccess: () => showToast('项目可见范围已更新'),
                onError: (err) => showToast(err.message),
              },
            )
          }
        />
        <div className="ml-auto flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onClick={() => setPreviewOpen(true)}>
            <ShieldIcon size={13} />
            保存前权限预览
          </Button>
          <Button size="sm" onClick={() => setRoleModalOpen(true)}>
            <PlusIcon size={13} />
            分配项目角色
          </Button>
        </div>
      </div>

      <section className="space-y-2">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
              项目角色分配（{assignments.length}）
            </h3>
            <p className="text-[12px] text-[var(--sm-text-muted)]">
              按角色模板授予常规协作权限；若项目设为「私有」，成员组授权将自动忽略。
            </p>
          </div>
          <Button size="sm" variant="ghost" onClick={() => setRoleModalOpen(true)}>
            + 添加角色
          </Button>
        </div>

        {assignments.length === 0 ? (
          <EmptyState
            title="尚未分配项目角色"
            description="项目创建者与空间管理员默认拥有常规管理权限；可在此为成员或成员组分配角色。"
            action={
              <Button variant="secondary" onClick={() => setRoleModalOpen(true)}>
                分配项目角色
              </Button>
            }
          />
        ) : (
          <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
            {assignments.map((a) => (
              <div
                key={a.id}
                className="flex flex-wrap items-center justify-between gap-3 py-2.5 text-[13px]"
              >
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone={a.subjectType === 'group' ? 'accent' : 'neutral'}>
                    {a.subjectType === 'group' ? '成员组' : '成员'}
                  </Badge>
                  <span className="font-semibold text-[var(--sm-text)]">{a.subjectLabel}</span>
                  <Badge tone="ok">{roleLabelMap.get(a.role) ?? a.role}</Badge>
                  {a.expiresAt ? (
                    <span className="text-[11.5px] text-[var(--sm-text-muted)]">
                      有效期至 {new Date(a.expiresAt).toLocaleDateString()}
                    </span>
                  ) : null}
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  className="text-[var(--sm-danger-text)]"
                  onClick={() =>
                    mut.deleteAssignmentMut.mutate(
                      { projectId: activeProjectId, assignmentId: a.id },
                      {
                        onSuccess: () => showToast('已撤销项目角色授权'),
                        onError: (err) => showToast(err.message),
                      },
                    )
                  }
                >
                  撤销
                </Button>
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="space-y-2">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
              个人权限加减与敏感授权（{overrides.length}）
            </h3>
            <p className="text-[12px] text-[var(--sm-text-muted)]">
              生产发布、密钥明文须在此单独显式授予；显式限制规则优先于所有角色和成员组。
            </p>
          </div>
          <Button size="sm" variant="secondary" onClick={() => setOverrideModalOpen(true)}>
            <PlusIcon size={13} />
            添加个人规则
          </Button>
        </div>

        {overrides.length === 0 ? (
          <div className="border-y border-[var(--sm-hairline)] py-6 text-center text-[12.5px] text-[var(--sm-text-muted)]">
            暂无个人权限加减或敏感操作特例规则。
          </div>
        ) : (
          <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
            {overrides.map((o) => (
              <div
                key={o.id}
                className="flex flex-wrap items-center justify-between gap-3 py-2.5 text-[13px]"
              >
                <div className="min-w-0 space-y-0.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold text-[var(--sm-text)]">
                      {o.displayName || o.username}
                    </span>
                    <Badge tone={o.effect === 'deny' ? 'error' : 'ok'}>
                      {o.effect === 'deny' ? '显式限制' : '显式允许'}
                    </Badge>
                    <span className="sm-mono text-[12px] text-[var(--sm-text-muted)]">
                      {o.permission}
                    </span>
                  </div>
                  {o.reason ? (
                    <div className="text-[12px] text-[var(--sm-text-muted)]">{o.reason}</div>
                  ) : null}
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  className="text-[var(--sm-danger-text)]"
                  onClick={() =>
                    mut.deleteOverrideMut.mutate(
                      { projectId: activeProjectId, overrideId: o.id },
                      {
                        onSuccess: () => showToast('已删除个人权限规则'),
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
        )}
      </section>

      <AddRoleAssignmentModal
        open={roleModalOpen}
        workspaceId={workspaceId}
        projectId={activeProjectId}
        members={members}
        groups={groups}
        roles={accessQ.data?.roles ?? []}
        onClose={() => setRoleModalOpen(false)}
      />
      <AddOverrideModal
        open={overrideModalOpen}
        workspaceId={workspaceId}
        projectId={activeProjectId}
        members={members}
        permissions={accessQ.data?.permissions ?? []}
        onClose={() => setOverrideModalOpen(false)}
      />
      <PermissionPreviewDrawer
        open={previewOpen}
        workspaceId={workspaceId}
        projectId={activeProjectId}
        projectName={activeProject?.name ?? ''}
        members={members}
        groups={groups}
        onClose={() => setPreviewOpen(false)}
      />
    </div>
  );
}
