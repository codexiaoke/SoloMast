import {
  type AddWorkspaceMemberRequest,
  addWorkspaceMember,
  type CreateProjectRoleAssignmentRequest,
  type CreateUserRequest,
  type CreateWorkspaceInvitationRequest,
  type CreateWorkspaceRequest,
  convertWorkspaceToTeam,
  createAdminUser,
  createMemberGroup,
  createProjectRoleAssignment,
  createWorkspace,
  createWorkspaceInvitation,
  deleteMemberGroup,
  deleteProjectPermissionOverride,
  deleteProjectRoleAssignment,
  deleteWorkspace,
  getProjectAccess,
  listAdminUsers,
  listMemberGroups,
  listProjects,
  listWorkspaceInvitations,
  listWorkspaceMembers,
  type PreviewProjectPermissionsRequest,
  previewProjectPermissions,
  removeWorkspaceMember,
  resetAdminUserPassword,
  revokeWorkspaceInvitation,
  setMemberGroupMembers,
  transferWorkspaceOwnership,
  type UpdateProjectRequest,
  type UpdateUserRequest,
  type UpsertMemberGroupRequest,
  type UpsertProjectPermissionOverrideRequest,
  updateAdminUser,
  updateMemberGroup,
  updateProject,
  updateWorkspace,
  updateWorkspaceMemberRole,
  upsertProjectPermissionOverride,
  type WorkspaceRole,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';

export const TEAM_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-border-hover)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export function extractTeamError(err: unknown, fallback: string): string {
  if (err && typeof err === 'object') {
    const rec = err as { error?: { message?: string }; message?: string };
    if (rec.error?.message) return rec.error.message;
    if (rec.message) return rec.message;
  }
  return fallback;
}

export function useWorkspaceMembersQuery(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'team', 'members'],
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listWorkspaceMembers({ client, path: { workspaceId }, signal });
      return res.items;
    },
  });
}

export function useWorkspaceInvitationsQuery(workspaceId: string, enabled: boolean) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'team', 'invitations'],
    enabled: Boolean(workspaceId) && enabled,
    queryFn: async ({ signal }) => {
      const res = await listWorkspaceInvitations({ client, path: { workspaceId }, signal });
      return res.items;
    },
  });
}

export function useMemberGroupsQuery(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'team', 'groups'],
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listMemberGroups({ client, path: { workspaceId }, signal });
      return res.items;
    },
  });
}

export function useWorkspaceProjectsForRbac(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'team', 'projects'],
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listProjects({
        client,
        path: { workspaceId },
        query: { limit: 100 },
        signal,
      });
      return res.items;
    },
  });
}

export function useProjectAccessQuery(workspaceId: string, projectId: string, enabled: boolean) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'team', 'project-access', projectId],
    enabled: Boolean(workspaceId && projectId) && enabled,
    queryFn: ({ signal }) => getProjectAccess({ client, path: { workspaceId, projectId }, signal }),
  });
}

export function useAdminUsersQuery(workspaceId: string, enabled: boolean) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId || 'panel', 'team', 'admin-users'],
    enabled,
    queryFn: async ({ signal }) => {
      const res = await listAdminUsers({ client, signal });
      return res.items;
    },
  });
}

export function useTeamMutations(workspaceId: string) {
  const client = useApiClient();
  const qc = useQueryClient();
  const { refreshSession, switchWorkspace } = useWorkspace();

  const invalidateTeam = () => {
    void qc.invalidateQueries({ queryKey: [workspaceId, 'team'] });
  };

  const createTeamWorkspaceMut = useMutation({
    mutationFn: (body: CreateWorkspaceRequest) => createWorkspace({ client, body }),
    onSuccess: async (ws) => {
      await refreshSession();
      switchWorkspace(ws.id);
    },
  });

  const renameWorkspaceMut = useMutation({
    mutationFn: (name: string) =>
      updateWorkspace({ client, path: { workspaceId }, body: { name } }),
    onSuccess: async () => {
      await refreshSession();
    },
  });

  const convertToTeamMut = useMutation({
    mutationFn: (name?: string) =>
      convertWorkspaceToTeam({
        client,
        path: { workspaceId },
        body: name ? { name } : {},
      }),
    onSuccess: async () => {
      await refreshSession();
      invalidateTeam();
    },
  });

  const deleteWorkspaceMut = useMutation({
    mutationFn: () => deleteWorkspace({ client, path: { workspaceId } }),
    onSuccess: async () => {
      await refreshSession();
    },
  });

  const transferOwnershipMut = useMutation({
    mutationFn: (targetUserId: string) =>
      transferWorkspaceOwnership({ client, path: { workspaceId }, body: { targetUserId } }),
    onSuccess: async () => {
      await refreshSession();
      invalidateTeam();
    },
  });

  const addMemberMut = useMutation({
    mutationFn: (body: AddWorkspaceMemberRequest) =>
      addWorkspaceMember({ client, path: { workspaceId }, body }),
    onSuccess: invalidateTeam,
  });

  const updateMemberRoleMut = useMutation({
    mutationFn: ({ userId, role }: { userId: string; role: WorkspaceRole }) =>
      updateWorkspaceMemberRole({ client, path: { workspaceId, userId }, body: { role } }),
    onSuccess: invalidateTeam,
  });

  const removeMemberMut = useMutation({
    mutationFn: (userId: string) =>
      removeWorkspaceMember({ client, path: { workspaceId, userId } }),
    onSuccess: invalidateTeam,
  });

  const createInvitationMut = useMutation({
    mutationFn: (body: CreateWorkspaceInvitationRequest) =>
      createWorkspaceInvitation({ client, path: { workspaceId }, body }),
    onSuccess: invalidateTeam,
  });

  const revokeInvitationMut = useMutation({
    mutationFn: (invitationId: string) =>
      revokeWorkspaceInvitation({ client, path: { workspaceId, invitationId } }),
    onSuccess: invalidateTeam,
  });

  const createGroupMut = useMutation({
    mutationFn: (body: UpsertMemberGroupRequest) =>
      createMemberGroup({ client, path: { workspaceId }, body }),
    onSuccess: invalidateTeam,
  });

  const updateGroupMut = useMutation({
    mutationFn: ({ groupId, body }: { groupId: string; body: UpsertMemberGroupRequest }) =>
      updateMemberGroup({ client, path: { workspaceId, groupId }, body }),
    onSuccess: invalidateTeam,
  });

  const deleteGroupMut = useMutation({
    mutationFn: (groupId: string) => deleteMemberGroup({ client, path: { workspaceId, groupId } }),
    onSuccess: invalidateTeam,
  });

  const setGroupMembersMut = useMutation({
    mutationFn: ({ groupId, userIds }: { groupId: string; userIds: string[] }) =>
      setMemberGroupMembers({ client, path: { workspaceId, groupId }, body: { userIds } }),
    onSuccess: invalidateTeam,
  });

  const updateProjectVisibilityMut = useMutation({
    mutationFn: ({
      projectId,
      visibility,
    }: {
      projectId: string;
      visibility: UpdateProjectRequest['visibility'];
    }) => updateProject({ client, path: { workspaceId, projectId }, body: { visibility } }),
    onSuccess: invalidateTeam,
  });

  const createAssignmentMut = useMutation({
    mutationFn: ({
      projectId,
      body,
    }: {
      projectId: string;
      body: CreateProjectRoleAssignmentRequest;
    }) => createProjectRoleAssignment({ client, path: { workspaceId, projectId }, body }),
    onSuccess: invalidateTeam,
  });

  const deleteAssignmentMut = useMutation({
    mutationFn: ({ projectId, assignmentId }: { projectId: string; assignmentId: string }) =>
      deleteProjectRoleAssignment({ client, path: { workspaceId, projectId, assignmentId } }),
    onSuccess: invalidateTeam,
  });

  const upsertOverrideMut = useMutation({
    mutationFn: ({
      projectId,
      body,
    }: {
      projectId: string;
      body: UpsertProjectPermissionOverrideRequest;
    }) => upsertProjectPermissionOverride({ client, path: { workspaceId, projectId }, body }),
    onSuccess: invalidateTeam,
  });

  const deleteOverrideMut = useMutation({
    mutationFn: ({ projectId, overrideId }: { projectId: string; overrideId: string }) =>
      deleteProjectPermissionOverride({ client, path: { workspaceId, projectId, overrideId } }),
    onSuccess: invalidateTeam,
  });

  const previewPermissionsMut = useMutation({
    mutationFn: ({
      projectId,
      body,
    }: {
      projectId: string;
      body: PreviewProjectPermissionsRequest;
    }) => previewProjectPermissions({ client, path: { workspaceId, projectId }, body }),
  });

  const createAdminUserMut = useMutation({
    mutationFn: (body: CreateUserRequest) => createAdminUser({ client, body }),
    onSuccess: invalidateTeam,
  });

  const updateAdminUserMut = useMutation({
    mutationFn: ({ userId, body }: { userId: string; body: UpdateUserRequest }) =>
      updateAdminUser({ client, path: { userId }, body }),
    onSuccess: invalidateTeam,
  });

  const resetAdminPasswordMut = useMutation({
    mutationFn: ({ userId, newPassword }: { userId: string; newPassword: string }) =>
      resetAdminUserPassword({ client, path: { userId }, body: { newPassword } }),
    onSuccess: invalidateTeam,
  });

  return {
    createTeamWorkspaceMut,
    renameWorkspaceMut,
    convertToTeamMut,
    deleteWorkspaceMut,
    transferOwnershipMut,
    addMemberMut,
    updateMemberRoleMut,
    removeMemberMut,
    createInvitationMut,
    revokeInvitationMut,
    createGroupMut,
    updateGroupMut,
    deleteGroupMut,
    setGroupMembersMut,
    updateProjectVisibilityMut,
    createAssignmentMut,
    deleteAssignmentMut,
    upsertOverrideMut,
    deleteOverrideMut,
    previewPermissionsMut,
    createAdminUserMut,
    updateAdminUserMut,
    resetAdminPasswordMut,
  };
}
