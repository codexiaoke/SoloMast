import { PlusIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { CreateAdminUserModal, ResetPasswordModal } from './dialogs/admin-user-dialogs';
import { GroupEditorDrawer } from './dialogs/group-editor-drawer';
import { MemberInviteDrawer } from './dialogs/member-invite-drawer';
import { WorkspaceDialogs } from './dialogs/workspace-dialogs';
import { AdminUsersList } from './sections/admin-users-list';
import { GroupsList } from './sections/groups-list';
import { InvitationsList } from './sections/invitations-list';
import { MembersList } from './sections/members-list';
import { ProjectRbacPanel } from './sections/project-rbac-panel';
import { WorkspaceStatusStrip } from './sections/workspace-status-strip';
import { type TeamView, useTeamPage } from './use-team-page';

/** Team workspaces, collaborator directory, member groups, project RBAC, and local accounts. */
export function TeamManagementPage() {
  const s = useTeamPage();

  const primaryAction = () => {
    if (s.view === 'groups' && s.canManage) {
      return (
        <Button onClick={() => s.setGroupDrawer({ open: true, group: null })}>
          <PlusIcon size={14} />
          新建成员组
        </Button>
      );
    }
    if (s.view === 'accounts' && s.isSuperAdmin) {
      return (
        <Button onClick={() => s.setCreateUserOpen(true)}>
          <PlusIcon size={14} />
          创建本地账户
        </Button>
      );
    }
    if ((s.view === 'members' || s.view === 'invitations') && s.isTeam && s.canManage) {
      return (
        <Button onClick={() => s.setInviteDrawerOpen(true)}>
          <PlusIcon size={14} />
          添加或邀请成员
        </Button>
      );
    }
    if (!s.isTeam && s.isOwner) {
      return <Button onClick={() => s.setWsModal('convert')}>升级为团队空间</Button>;
    }
    return null;
  };

  return (
    <PageShell
      title="团队与成员"
      actions={
        <>
          <Button variant="secondary" onClick={() => s.setWsModal('create')}>
            <PlusIcon size={14} />
            新建团队
          </Button>
          {primaryAction()}
        </>
      }
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <SegmentedControl<TeamView>
          ariaLabel="团队管理视图"
          value={s.view}
          options={s.viewOptions}
          onChange={s.setView}
        />
        <Button size="sm" variant="ghost" onClick={s.refetchAll}>
          刷新
        </Button>
      </div>

      <WorkspaceStatusStrip
        workspaceId={s.workspace.id}
        workspaceName={s.workspace.name}
        activeWs={s.activeWs}
        isTeam={s.isTeam}
        isOwner={s.isOwner}
        canManage={s.canManage}
        onRename={() => s.setWsModal('rename')}
        onConvert={() => s.setWsModal('convert')}
      />

      {s.view === 'members' ? (
        <MembersList
          workspaceId={s.workspace.id}
          isTeamWorkspace={s.isTeam}
          canManage={s.canManage}
          isOwner={s.isOwner}
          currentUserId={s.user?.id ?? ''}
          members={s.members}
          groups={s.groups}
          onInvite={() => s.setInviteDrawerOpen(true)}
          onUpgradeToTeam={() => s.setWsModal('convert')}
        />
      ) : null}

      {s.view === 'invitations' && s.canManage ? (
        <InvitationsList
          workspaceId={s.workspace.id}
          isTeamWorkspace={s.isTeam}
          canManage={s.canManage}
          invitations={s.invitations}
          onCreateInvite={() => s.setInviteDrawerOpen(true)}
          onUpgradeToTeam={() => s.setWsModal('convert')}
        />
      ) : null}

      {s.view === 'groups' ? (
        <GroupsList
          workspaceId={s.workspace.id}
          canManage={s.canManage}
          groups={s.groups}
          members={s.members}
          onCreateGroup={() => s.setGroupDrawer({ open: true, group: null })}
          onEditGroup={(grp) => s.setGroupDrawer({ open: true, group: grp })}
        />
      ) : null}

      {s.view === 'rbac' ? (
        <ProjectRbacPanel
          workspaceId={s.workspace.id}
          canManage={s.canManage}
          projects={s.projects}
          members={s.members}
          groups={s.groups}
        />
      ) : null}

      {s.view === 'accounts' && s.isSuperAdmin ? (
        <AdminUsersList
          workspaceId={s.workspace.id}
          currentUserId={s.user?.id ?? ''}
          users={s.adminUsers}
          onCreateUser={() => s.setCreateUserOpen(true)}
          onResetPassword={s.setResetTarget}
        />
      ) : null}

      <WorkspaceDialogs
        mode={s.wsModal}
        workspaceId={s.workspace.id}
        currentName={s.activeWs?.name ?? s.workspace.name}
        onClose={() => s.setWsModal(null)}
      />
      <MemberInviteDrawer
        open={s.inviteDrawerOpen}
        workspaceId={s.workspace.id}
        onClose={() => s.setInviteDrawerOpen(false)}
      />
      <GroupEditorDrawer
        open={s.groupDrawer.open}
        workspaceId={s.workspace.id}
        group={s.groupDrawer.group}
        members={s.members}
        onClose={() => s.setGroupDrawer({ open: false, group: null })}
      />
      <CreateAdminUserModal
        open={s.createUserOpen}
        workspaceId={s.workspace.id}
        workspaces={s.workspaces}
        onClose={() => s.setCreateUserOpen(false)}
      />
      <ResetPasswordModal
        user={s.resetTarget}
        workspaceId={s.workspace.id}
        onClose={() => s.setResetTarget(null)}
      />
    </PageShell>
  );
}
