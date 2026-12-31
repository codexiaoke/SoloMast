import { useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { cn } from '../../../../shared/lib/cn';
import {
  useAdminUsersQuery,
  useMemberGroupsQuery,
  useWorkspaceInvitationsQuery,
  useWorkspaceMembersQuery,
  useWorkspaceProjectsForRbac,
} from './api/use-team';
import { AdminUsersPanel } from './sections/admin-users-panel';
import { GroupsPanel } from './sections/groups-panel';
import { MembersPanel } from './sections/members-panel';
import { ProjectRbacPanel } from './sections/project-rbac-panel';
import { WorkspaceHeaderCard } from './sections/workspace-header-card';

type TeamSubTab = 'members' | 'groups' | 'rbac' | 'accounts';

/** Team workspaces, collaborator management, member groups, project RBAC, and local accounts (PRD §8.3). */
export function TeamManagementPage() {
  const { workspace, workspaces, user } = useWorkspace();

  const activeWs = workspaces.find((w) => w.id === workspace.id);
  const isTeam = activeWs?.kind === 'team';
  const isOwner = activeWs?.role === 'owner';
  const canManage = activeWs?.role === 'owner' || activeWs?.role === 'admin';
  const isSuperAdmin = user?.role === 'super_admin';

  const [tab, setTab] = useState<TeamSubTab>('members');

  const membersQ = useWorkspaceMembersQuery(workspace.id);
  const invitationsQ = useWorkspaceInvitationsQuery(workspace.id, Boolean(isTeam && canManage));
  const groupsQ = useMemberGroupsQuery(workspace.id);
  const projectsQ = useWorkspaceProjectsForRbac(workspace.id);
  const adminUsersQ = useAdminUsersQuery(workspace.id, Boolean(isSuperAdmin));

  const tabs: { id: TeamSubTab; label: string }[] = [
    { id: 'members', label: '成员与邀请' },
    { id: 'groups', label: '成员组' },
    { id: 'rbac', label: '项目权限与预览' },
    ...(isSuperAdmin ? [{ id: 'accounts' as const, label: '面板账户（超管）' }] : []),
  ];

  return (
    <div className="mx-auto max-w-6xl space-y-4 p-4 sm:p-6">
      <div>
        <h1 className="text-[18px] font-semibold tracking-tight text-[var(--sm-text)]">
          团队空间与多用户管理
        </h1>
        <p className="mt-0.5 text-[12.5px] text-[var(--sm-text-muted)]">
          管理个人与团队工作空间、邀请协作者、维护成员组并配置项目级细粒度权限与预览。
        </p>
      </div>

      <WorkspaceHeaderCard
        workspaceId={workspace.id}
        workspaceName={workspace.name}
        activeWs={activeWs}
        isTeam={isTeam}
        isOwner={isOwner}
        canManage={canManage}
      />

      <div className="flex flex-wrap gap-1 border-b border-[var(--sm-hairline)] pb-2">
        {tabs.map((item) => (
          <button
            key={item.id}
            type="button"
            onClick={() => setTab(item.id)}
            className={cn(
              'cursor-pointer rounded-[var(--sm-radius-md)] px-3 py-1.5 text-[12.5px] font-medium transition-colors',
              tab === item.id
                ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)]'
                : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
            )}
          >
            {item.label}
          </button>
        ))}
      </div>

      {tab === 'members' ? (
        <MembersPanel
          workspaceId={workspace.id}
          isTeamWorkspace={isTeam}
          canManage={canManage}
          isOwner={isOwner}
          currentUserId={user?.id ?? ''}
          members={membersQ.data ?? []}
          invitations={invitationsQ.data ?? []}
        />
      ) : null}

      {tab === 'groups' ? (
        <GroupsPanel
          workspaceId={workspace.id}
          canManage={canManage}
          groups={groupsQ.data ?? []}
          members={membersQ.data ?? []}
        />
      ) : null}

      {tab === 'rbac' ? (
        <ProjectRbacPanel
          workspaceId={workspace.id}
          canManage={canManage}
          projects={projectsQ.data ?? []}
          members={membersQ.data ?? []}
          groups={groupsQ.data ?? []}
        />
      ) : null}

      {tab === 'accounts' && isSuperAdmin ? (
        <AdminUsersPanel
          workspaceId={workspace.id}
          currentUserId={user?.id ?? ''}
          users={adminUsersQ.data ?? []}
          workspaces={workspaces}
        />
      ) : null}
    </div>
  );
}
