import type { AdminUserItem, MemberGroupItem } from '@solomast/api-client';
import { useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import {
  useAdminUsersQuery,
  useMemberGroupsQuery,
  useWorkspaceInvitationsQuery,
  useWorkspaceMembersQuery,
  useWorkspaceProjectsForRbac,
} from './api/use-team';
import type { WorkspaceModalMode } from './dialogs/workspace-dialogs';

export type TeamView = 'members' | 'invitations' | 'groups' | 'rbac' | 'accounts';

/** Encapsulates queries, active sub-view state, and modal/drawer state for TeamManagementPage. */
export function useTeamPage() {
  const { workspace, workspaces, user } = useWorkspace();

  const activeWs = workspaces.find((w) => w.id === workspace.id);
  const isTeam = activeWs?.kind === 'team';
  const isOwner = activeWs?.role === 'owner';
  const canManage = activeWs?.role === 'owner' || activeWs?.role === 'admin';
  const isSuperAdmin = user?.role === 'super_admin';

  const [view, setView] = useState<TeamView>('members');
  const [wsModal, setWsModal] = useState<WorkspaceModalMode>(null);
  const [inviteDrawerOpen, setInviteDrawerOpen] = useState(false);
  const [groupDrawer, setGroupDrawer] = useState<{ open: boolean; group: MemberGroupItem | null }>({
    open: false,
    group: null,
  });
  const [createUserOpen, setCreateUserOpen] = useState(false);
  const [resetTarget, setResetTarget] = useState<AdminUserItem | null>(null);

  const membersQ = useWorkspaceMembersQuery(workspace.id);
  const invitationsQ = useWorkspaceInvitationsQuery(workspace.id, Boolean(isTeam && canManage));
  const groupsQ = useMemberGroupsQuery(workspace.id);
  const projectsQ = useWorkspaceProjectsForRbac(workspace.id);
  const adminUsersQ = useAdminUsersQuery(workspace.id, Boolean(isSuperAdmin));

  const members = membersQ.data ?? [];
  const invitations = invitationsQ.data ?? [];
  const groups = groupsQ.data ?? [];
  const projects = projectsQ.data ?? [];
  const adminUsers = adminUsersQ.data ?? [];

  const viewOptions = [
    { id: 'members' as const, label: '空间成员', count: members.length },
    ...(canManage
      ? [{ id: 'invitations' as const, label: '邀请链接', count: invitations.length }]
      : []),
    { id: 'groups' as const, label: '成员组', count: groups.length },
    { id: 'rbac' as const, label: '项目权限', count: projects.length },
    ...(isSuperAdmin
      ? [{ id: 'accounts' as const, label: '面板账户', count: adminUsers.length }]
      : []),
  ];

  const refetchAll = () => {
    void membersQ.refetch();
    void groupsQ.refetch();
    void projectsQ.refetch();
    if (isTeam && canManage) void invitationsQ.refetch();
    if (isSuperAdmin) void adminUsersQ.refetch();
  };

  return {
    workspace,
    workspaces,
    user,
    activeWs,
    isTeam,
    isOwner,
    canManage,
    isSuperAdmin,
    view,
    setView,
    viewOptions,
    wsModal,
    setWsModal,
    inviteDrawerOpen,
    setInviteDrawerOpen,
    groupDrawer,
    setGroupDrawer,
    createUserOpen,
    setCreateUserOpen,
    resetTarget,
    setResetTarget,
    members,
    invitations,
    groups,
    projects,
    adminUsers,
    refetchAll,
  };
}
