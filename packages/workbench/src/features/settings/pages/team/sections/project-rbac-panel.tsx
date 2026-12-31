import type {
  MemberGroupItem,
  Project,
  ProjectRole,
  ProjectSubjectType,
  WorkspaceMemberItem,
} from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { useProjectAccessQuery, useTeamMutations } from '../api/use-team';
import { OverridesCard } from './overrides-card';
import { PermissionPreviewCard } from './permission-preview-card';

interface ProjectRbacPanelProps {
  workspaceId: string;
  canManage: boolean;
  projects: Project[];
  members: WorkspaceMemberItem[];
  groups: MemberGroupItem[];
}

const VISIBILITY_OPTIONS: { id: 'private' | 'team' | 'members'; label: string }[] = [
  { id: 'private', label: '私有项目（仅创建者与直接授权成员，不继承成员组）' },
  { id: 'members', label: '指定成员可见（支持成员与成员组授权）' },
  { id: 'team', label: '团队可见（空间成员可看概况，详细操作另授）' },
];

const SUBJECT_TYPE_OPTIONS: { id: ProjectSubjectType; label: string }[] = [
  { id: 'user', label: '个人成员' },
  { id: 'group', label: '成员组' },
];

/** Configures per-project visibility, role templates, overrides, and live permission preview. */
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
  const activeProjectId = selectedProjectId || projects[0]?.id || '';
  const activeProject = projects.find((p) => p.id === activeProjectId);
  const accessQ = useProjectAccessQuery(workspaceId, activeProjectId, canManage);

  const [subjectType, setSubjectType] = useState<ProjectSubjectType>('user');
  const [subjectId, setSubjectId] = useState('');
  const [role, setRole] = useState<ProjectRole>('developer');

  if (!canManage) {
    return (
      <SurfaceCard className="p-6 text-center text-[12.5px] text-[var(--sm-text-muted)]">
        仅空间所有者与管理员可管理项目角色授权与权限预览。
      </SurfaceCard>
    );
  }

  if (projects.length === 0) {
    return (
      <SurfaceCard className="p-6 text-center text-[12.5px] text-[var(--sm-text-muted)]">
        当前工作空间暂无项目，请先在「项目列表」创建项目后再配置项目级权限。
      </SurfaceCard>
    );
  }

  const projectOptions = projects.map((p) => ({ id: p.id, label: p.name }));
  const subjectOptions =
    subjectType === 'user'
      ? members.map((m) => ({ id: m.userId, label: m.displayName || m.username }))
      : groups.map((g) => ({ id: g.id, label: g.name }));
  const effectiveSubjectId =
    subjectOptions.find((o) => o.id === subjectId)?.id ?? subjectOptions[0]?.id ?? '';
  const roleOptions = (accessQ.data?.roles ?? []).map((r) => ({ id: r.role, label: r.label }));

  return (
    <div className="space-y-4">
      <SurfaceCard className="grid gap-3 p-4 md:grid-cols-2">
        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">选择目标项目</span>
          <PopoverSelect
            ariaLabel="选择目标项目"
            fullWidth
            value={activeProjectId}
            options={projectOptions}
            onChange={setSelectedProjectId}
          />
        </div>
        <div className="space-y-1">
          <span className="text-[12px] font-medium text-[var(--sm-text)]">项目可见范围</span>
          <PopoverSelect
            ariaLabel="项目可见范围"
            fullWidth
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
        </div>
      </SurfaceCard>

      <div className="grid gap-4 lg:grid-cols-2">
        <SurfaceCard className="space-y-3 p-4">
          <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
            项目角色分配（{accessQ.data?.assignments.length ?? 0}）
          </h3>
          <div className="grid gap-2 sm:grid-cols-3">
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
            <PopoverSelect
              ariaLabel="选择授权对象"
              fullWidth
              value={effectiveSubjectId}
              options={
                subjectOptions.length > 0 ? subjectOptions : [{ id: '', label: '暂无可选项' }]
              }
              onChange={setSubjectId}
            />
            <PopoverSelect
              ariaLabel="项目角色模板"
              fullWidth
              value={role}
              options={
                roleOptions.length > 0 ? roleOptions : [{ id: 'developer', label: '开发者' }]
              }
              onChange={setRole}
            />
          </div>
          <div className="flex justify-end">
            <Button
              size="sm"
              disabled={!effectiveSubjectId || mut.createAssignmentMut.isPending}
              onClick={() =>
                mut.createAssignmentMut.mutate(
                  {
                    projectId: activeProjectId,
                    body: { subjectType, subjectId: effectiveSubjectId, role },
                  },
                  {
                    onSuccess: () => showToast('已添加项目角色授权'),
                    onError: (err) => showToast(err.message),
                  },
                )
              }
            >
              添加角色授权
            </Button>
          </div>
          <div className="divide-y divide-[var(--sm-hairline)] text-[12px]">
            {(accessQ.data?.assignments ?? []).map((a) => (
              <div key={a.id} className="flex items-center justify-between gap-2 py-2">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone={a.subjectType === 'group' ? 'accent' : 'neutral'}>
                    {a.subjectType === 'group' ? '成员组' : '成员'}
                  </Badge>
                  <span className="font-medium text-[var(--sm-text)]">{a.subjectLabel}</span>
                  <Badge tone="ok">{a.role}</Badge>
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  className="text-[var(--sm-danger)]"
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
        </SurfaceCard>

        <OverridesCard
          workspaceId={workspaceId}
          projectId={activeProjectId}
          members={members}
          permissions={accessQ.data?.permissions ?? []}
          overrides={accessQ.data?.overrides ?? []}
        />
      </div>

      <PermissionPreviewCard
        workspaceId={workspaceId}
        projectId={activeProjectId}
        members={members}
        groups={groups}
      />
    </div>
  );
}
