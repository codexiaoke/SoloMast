package access

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

const (
	maxGroupNameLen        = 64
	maxGroupDescLen        = 300
	maxOverrideReasonLen   = 300
	maxGroupMembersPerSync = 200
)

var permissionCatalog = []PermissionMeta{
	{Key: PermProjectRead, Label: "查看项目与概况", Category: "项目资料", Description: "查看项目概况、任务与基础状态"},
	{Key: PermProjectDocsEdit, Label: "编辑项目资料", Category: "项目资料", Description: "编辑需求文档、项目记忆与说明"},
	{Key: PermProjectTasksEdit, Label: "编辑任务与测试记录", Category: "协作交付", Description: "创建、分配并更新工作项与测试状态"},
	{Key: PermProjectGitWrite, Label: "代码仓库读写", Category: "代码与评审", Description: "推送分支、在线提交代码与管理标签"},
	{Key: PermProjectPRReview, Label: "参与 PR 评审与合并", Category: "代码与评审", Description: "评审并合并获授权的拉取请求"},
	{Key: PermProjectEnvDev, Label: "使用开发/测试环境", Category: "环境与部署", Description: "查看并操作开发与测试环境资源"},
	{Key: PermProjectDeployDev, Label: "开发环境构建与部署", Category: "环境与部署", Description: "触发开发/测试环境构建与部署"},
	{Key: PermProjectFeedbackHandle, Label: "处理用户反馈", Category: "运营与反馈", Description: "分诊、回复并转化用户反馈"},
	{Key: PermProjectErrorsHandle, Label: "处理应用异常", Category: "运营与反馈", Description: "查看脱敏异常现场并解决或转任务"},
	{Key: PermProjectAdmin, Label: "管理项目配置", Category: "项目管理", Description: "修改项目阶段、设置与协作成员"},
	{Key: PermProjectEnvProd, Label: "操作生产环境", Category: "敏感权限（须单独授予）", Sensitive: true, Description: "访问生产环境运行态或执行变更"},
	{Key: PermProjectDeployProd, Label: "生产发布与回滚", Category: "敏感权限（须单独授予）", Sensitive: true, Description: "执行正式上线发布或生产回滚"},
	{Key: PermProjectSecretsReadPlain, Label: "查看密钥明文", Category: "敏感权限（须单独授予）", Sensitive: true, Description: "解密查看项目相关凭证明文"},
}

var roleCatalog = []RoleMeta{
	{
		Role:        ProjectRoleLead,
		Label:       "项目负责人",
		Description: "管理项目资料、任务、仓库与开发环境；生产发布与密钥明文仍须单独授予",
		Permissions: []ProjectPermission{
			PermProjectRead, PermProjectDocsEdit, PermProjectTasksEdit,
			PermProjectGitWrite, PermProjectPRReview, PermProjectEnvDev,
			PermProjectDeployDev, PermProjectFeedbackHandle, PermProjectErrorsHandle, PermProjectAdmin,
		},
	},
	{
		Role:        ProjectRoleDeveloper,
		Label:       "开发者",
		Description: "编辑资料与任务、读写代码、参与评审、部署开发环境并处理异常反馈",
		Permissions: []ProjectPermission{
			PermProjectRead, PermProjectDocsEdit, PermProjectTasksEdit,
			PermProjectGitWrite, PermProjectPRReview, PermProjectEnvDev,
			PermProjectDeployDev, PermProjectFeedbackHandle, PermProjectErrorsHandle,
		},
	},
	{
		Role:        ProjectRoleOperator,
		Label:       "运维人员",
		Description: "管理开发/测试环境与构建部署，生产变更需另行授予敏感权限",
		Permissions: []ProjectPermission{
			PermProjectRead, PermProjectEnvDev, PermProjectDeployDev,
		},
	},
	{
		Role:        ProjectRoleTester,
		Label:       "测试人员",
		Description: "查看资料、维护测试任务、使用测试环境并跟进反馈与异常",
		Permissions: []ProjectPermission{
			PermProjectRead, PermProjectTasksEdit, PermProjectEnvDev,
			PermProjectFeedbackHandle, PermProjectErrorsHandle,
		},
	},
	{
		Role:        ProjectRoleGuest,
		Label:       "访客（只读）",
		Description: "仅可查看指定项目概况与任务进度，无写入和代码权限",
		Permissions: []ProjectPermission{PermProjectRead},
	},
}

// RBACCatalog returns copies of the built-in project roles and permission definitions.
func RBACCatalog() ([]RoleMeta, []PermissionMeta) {
	roles := make([]RoleMeta, len(roleCatalog))
	for i, r := range roleCatalog {
		cp := r
		cp.Permissions = append([]ProjectPermission(nil), r.Permissions...)
		roles[i] = cp
	}
	perms := append([]PermissionMeta(nil), permissionCatalog...)
	return roles, perms
}

// EvalProjectPermissionsInput holds all pure inputs needed to resolve effective permissions.
type EvalProjectPermissionsInput struct {
	UserID            id.UserID
	WorkspaceRole     WorkspaceRole
	ProjectVisibility string
	ProjectCreatorID  id.UserID
	UserGroupIDs      []string
	GroupNames        map[string]string
	Assignments       []ProjectRoleAssignment
	Overrides         []ProjectPermissionOverride
	Now               time.Time
}

// EvaluateProjectPermissions resolves effective project visibility and every permission decision
// strictly following PRD §8.3:
// - Private projects never inherit member-group assignments.
// - Sensitive permissions (prod env/deploy, secret plaintext) are never implicitly granted by roles.
// - Explicit per-user deny overrides always win over role, group, or workspace admin grants.
func EvaluateProjectPermissions(in EvalProjectPermissionsInput) ProjectPermissionEvaluation {
	groupSet := make(map[string]struct{}, len(in.UserGroupIDs))
	for _, gid := range in.UserGroupIDs {
		groupSet[gid] = struct{}{}
	}
	rolePermMap := make(map[ProjectRole]map[ProjectPermission]struct{}, len(roleCatalog))
	roleLabelMap := make(map[ProjectRole]string, len(roleCatalog))
	for _, r := range roleCatalog {
		m := make(map[ProjectPermission]struct{}, len(r.Permissions))
		for _, p := range r.Permissions {
			m[p] = struct{}{}
		}
		rolePermMap[r.Role] = m
		roleLabelMap[r.Role] = r.Label
	}

	sourcesByPerm := make(map[ProjectPermission][]PermissionSource, len(permissionCatalog))
	addSource := func(p ProjectPermission, src PermissionSource) {
		sourcesByPerm[p] = append(sourcesByPerm[p], src)
	}

	isPrivate := in.ProjectVisibility == "private"
	isWorkspaceAdmin := in.WorkspaceRole == WorkspaceRoleOwner || in.WorkspaceRole == WorkspaceRoleAdmin
	isCreator := !in.ProjectCreatorID.IsZero() && in.ProjectCreatorID == in.UserID

	visibilitySource := ""
	if isCreator {
		visibilitySource = "项目创建者"
		for _, p := range permissionCatalog {
			if !p.Sensitive {
				addSource(p.Key, PermissionSource{Kind: "creator", Label: "项目创建者", Effect: "allow"})
			}
		}
	}
	if isWorkspaceAdmin {
		if visibilitySource == "" {
			visibilitySource = "工作空间管理员"
		}
		label := "空间所有者"
		if in.WorkspaceRole == WorkspaceRoleAdmin {
			label = "空间管理员"
		}
		for _, p := range permissionCatalog {
			if !p.Sensitive {
				addSource(p.Key, PermissionSource{Kind: "workspace_role", Label: label, Effect: "allow"})
			}
		}
	}
	if in.ProjectVisibility == "team" && visibilitySource == "" {
		visibilitySource = "团队空间可见"
		addSource(PermProjectRead, PermissionSource{Kind: "visibility", Label: "团队可见策略", Effect: "allow"})
	}

	for _, a := range in.Assignments {
		if a.ExpiresAt != nil && !a.ExpiresAt.After(in.Now) {
			continue
		}
		perms := rolePermMap[a.Role]
		rLabel := roleLabelMap[a.Role]
		if a.SubjectType == SubjectTypeUser && a.SubjectID == in.UserID.String() {
			if visibilitySource == "" {
				visibilitySource = "直接分配角色：" + rLabel
			}
			for p := range perms {
				addSource(p, PermissionSource{
					Kind:      "direct_role",
					Label:     "直接角色 · " + rLabel,
					Effect:    "allow",
					ExpiresAt: a.ExpiresAt,
				})
			}
			continue
		}
		if a.SubjectType == SubjectTypeGroup {
			if isPrivate {
				// PRD §8.3: Private projects do not inherit member group assignments.
				continue
			}
			if _, ok := groupSet[a.SubjectID]; !ok {
				continue
			}
			gName := in.GroupNames[a.SubjectID]
			if gName == "" {
				gName = a.SubjectLabel
			}
			if gName == "" {
				gName = a.SubjectID
			}
			if visibilitySource == "" {
				visibilitySource = fmt.Sprintf("成员组 %s · %s", gName, rLabel)
			}
			for p := range perms {
				addSource(p, PermissionSource{
					Kind:      "group_role",
					Label:     fmt.Sprintf("成员组「%s」· %s", gName, rLabel),
					Effect:    "allow",
					ExpiresAt: a.ExpiresAt,
				})
			}
		}
	}

	for _, o := range in.Overrides {
		if o.UserID != in.UserID {
			continue
		}
		if o.ExpiresAt != nil && !o.ExpiresAt.After(in.Now) {
			continue
		}
		if o.Effect == PermissionEffectAllow {
			if visibilitySource == "" && o.Permission == PermProjectRead {
				visibilitySource = "个人单独授权"
			}
			addSource(o.Permission, PermissionSource{
				Kind:      "override_allow",
				Label:     "个人单独授权",
				Effect:    "allow",
				Reason:    o.Reason,
				ExpiresAt: o.ExpiresAt,
			})
		} else {
			addSource(o.Permission, PermissionSource{
				Kind:      "override_deny",
				Label:     "个人显式限制",
				Effect:    "deny",
				Reason:    o.Reason,
				ExpiresAt: o.ExpiresAt,
			})
		}
	}

	decisions := make([]ProjectPermissionDecision, 0, len(permissionCatalog))
	canView := false
	for _, meta := range permissionCatalog {
		srcs := sourcesByPerm[meta.Key]
		allowed := false
		deniedBy := ""
		var earliestAllowExp *time.Time
		hasPermanentAllow := false

		for _, src := range srcs {
			switch src.Effect {
			case "deny":
				reason := src.Reason
				if reason == "" {
					reason = src.Label
				}
				deniedBy = reason
			case "allow":
				allowed = true
				if src.ExpiresAt == nil {
					hasPermanentAllow = true
				} else if earliestAllowExp == nil || src.ExpiresAt.After(*earliestAllowExp) {
					t := *src.ExpiresAt
					earliestAllowExp = &t
				}
			}
		}
		if deniedBy != "" {
			allowed = false
		}
		var effectiveExp *time.Time
		if allowed && !hasPermanentAllow {
			effectiveExp = earliestAllowExp
		}
		if meta.Key == PermProjectRead && allowed {
			canView = true
		}
		decisions = append(decisions, ProjectPermissionDecision{
			Permission: meta.Key,
			Label:      meta.Label,
			Category:   meta.Category,
			Sensitive:  meta.Sensitive,
			Allowed:    allowed,
			DeniedBy:   deniedBy,
			ExpiresAt:  effectiveExp,
			Sources:    srcs,
		})
	}

	if !canView {
		visibilitySource = ""
	}
	return ProjectPermissionEvaluation{
		CanView:          canView,
		VisibilitySource: visibilitySource,
		Decisions:        decisions,
	}
}

// DiffProjectPermissions lists every permission whose effective allow/deny status changes.
func DiffProjectPermissions(before, after ProjectPermissionEvaluation) []PermissionPreviewChange {
	afterMap := make(map[ProjectPermission]ProjectPermissionDecision, len(after.Decisions))
	for _, d := range after.Decisions {
		afterMap[d.Permission] = d
	}
	changes := make([]PermissionPreviewChange, 0)
	for _, b := range before.Decisions {
		a := afterMap[b.Permission]
		if b.Allowed == a.Allowed {
			continue
		}
		summary := "权限收回"
		if a.Allowed {
			summary = "新增授权"
		} else if a.DeniedBy != "" {
			summary = "被限制：" + a.DeniedBy
		}
		changes = append(changes, PermissionPreviewChange{
			Permission: b.Permission,
			Label:      b.Label,
			Before:     b.Allowed,
			After:      a.Allowed,
			Summary:    summary,
		})
	}
	return changes
}

// CanViewProject reports whether actorID is permitted to view a project with the given visibility and creator.
func (s *Service) CanViewProject(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID, visibility string, createdBy id.UserID) (bool, error) {
	eval, err := s.evaluateUserProject(ctx, actorID, workspaceID, projectID, visibility, createdBy)
	if err != nil {
		return false, err
	}
	return eval.CanView, nil
}

// CanPerformProjectAction reports whether actorID holds a specific permission on a project.
func (s *Service) CanPerformProjectAction(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID, visibility string, createdBy id.UserID, perm ProjectPermission) (bool, error) {
	eval, err := s.evaluateUserProject(ctx, actorID, workspaceID, projectID, visibility, createdBy)
	if err != nil {
		return false, err
	}
	for _, d := range eval.Decisions {
		if d.Permission == perm {
			return d.Allowed, nil
		}
	}
	return false, nil
}

func (s *Service) evaluateUserProject(ctx context.Context, userID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID, visibility string, createdBy id.UserID) (ProjectPermissionEvaluation, error) {
	member, err := s.store.GetWorkspaceMember(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ProjectPermissionEvaluation{}, nil
		}
		return ProjectPermissionEvaluation{}, fmt.Errorf("load workspace membership: %w", err)
	}
	groupIDs, err := s.store.ListUserGroupIDs(ctx, workspaceID, userID)
	if err != nil {
		return ProjectPermissionEvaluation{}, fmt.Errorf("load user groups: %w", err)
	}
	assignments, err := s.store.ListProjectRoleAssignments(ctx, workspaceID, projectID)
	if err != nil {
		return ProjectPermissionEvaluation{}, fmt.Errorf("load project assignments: %w", err)
	}
	overrides, err := s.store.ListProjectPermissionOverrides(ctx, workspaceID, projectID)
	if err != nil {
		return ProjectPermissionEvaluation{}, fmt.Errorf("load project overrides: %w", err)
	}
	return EvaluateProjectPermissions(EvalProjectPermissionsInput{
		UserID:            userID,
		WorkspaceRole:     member.Role,
		ProjectVisibility: visibility,
		ProjectCreatorID:  createdBy,
		UserGroupIDs:      groupIDs,
		Assignments:       assignments,
		Overrides:         overrides,
		Now:               s.clock.Now().UTC(),
	}), nil
}

// ListMemberGroups returns all member groups in a workspace with member user IDs and assigned project counts.
func (s *Service) ListMemberGroups(ctx context.Context, actor Actor, workspaceID id.WorkspaceID) ([]MemberGroup, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if _, err := s.CheckWorkspaceAccess(ctx, actor.UserID, workspaceID); err != nil {
		return nil, err
	}
	groups, err := s.store.ListMemberGroups(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list member groups: %w", err)
	}
	memberMap, err := s.store.ListWorkspaceGroupMemberships(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list group members: %w", err)
	}
	for i := range groups {
		groups[i].MemberUserIDs = memberMap[groups[i].ID]
		if groups[i].MemberUserIDs == nil {
			groups[i].MemberUserIDs = []id.UserID{}
		}
	}
	return groups, nil
}

// CreateMemberGroup creates a named collaborator group in a workspace.
func (s *Service) CreateMemberGroup(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, name, description string, meta RequestMeta) (MemberGroup, error) {
	if workspaceID.IsZero() {
		return MemberGroup{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID); err != nil {
		return MemberGroup{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxGroupNameLen {
		return MemberGroup{}, apperr.InvalidArgument("INVALID_GROUP_NAME", "Group name must be 1-64 characters.")
	}
	description = strings.TrimSpace(description)
	if len(description) > maxGroupDescLen {
		return MemberGroup{}, apperr.InvalidArgument("INVALID_GROUP_DESCRIPTION", "Group description must be at most 300 characters.")
	}

	var created MemberGroup
	err := s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created, txErr = tx.CreateMemberGroup(ctx, MemberGroup{
			ID:          id.NewMemberGroup(),
			WorkspaceID: workspaceID,
			Name:        name,
			Description: description,
			CreatedBy:   actor.UserID,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("GROUP_NAME_TAKEN", "A member group with this name already exists.")
			}
			return fmt.Errorf("create member group: %w", txErr)
		}
		created.MemberUserIDs = []id.UserID{}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.group.created",
			TargetType:  "member_group",
			TargetID:    created.ID,
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details:     map[string]any{"name": created.Name},
		})
	})
	if err != nil {
		return MemberGroup{}, err
	}
	return created, nil
}

// UpdateMemberGroup updates a member group's name and description.
func (s *Service) UpdateMemberGroup(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, groupID, name, description string, meta RequestMeta) (MemberGroup, error) {
	if workspaceID.IsZero() || !id.ValidMemberGroup(groupID) {
		return MemberGroup{}, apperr.InvalidArgument("INVALID_ID", "Valid workspace ID and group ID are required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID); err != nil {
		return MemberGroup{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxGroupNameLen {
		return MemberGroup{}, apperr.InvalidArgument("INVALID_GROUP_NAME", "Group name must be 1-64 characters.")
	}
	description = strings.TrimSpace(description)
	if len(description) > maxGroupDescLen {
		return MemberGroup{}, apperr.InvalidArgument("INVALID_GROUP_DESCRIPTION", "Group description must be at most 300 characters.")
	}

	var updated MemberGroup
	err := s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		updated, txErr = tx.UpdateMemberGroup(ctx, MemberGroup{
			ID:          groupID,
			WorkspaceID: workspaceID,
			Name:        name,
			Description: description,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("GROUP_NOT_FOUND", "Member group not found.")
			}
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("GROUP_NAME_TAKEN", "A member group with this name already exists.")
			}
			return fmt.Errorf("update member group: %w", txErr)
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.group.updated",
			TargetType:  "member_group",
			TargetID:    groupID,
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details:     map[string]any{"name": name},
		})
	})
	if err != nil {
		return MemberGroup{}, err
	}
	memberMap, err := s.store.ListWorkspaceGroupMemberships(ctx, workspaceID)
	if err == nil {
		updated.MemberUserIDs = memberMap[groupID]
	}
	if updated.MemberUserIDs == nil {
		updated.MemberUserIDs = []id.UserID{}
	}
	return updated, nil
}

// DeleteMemberGroup deletes a member group and revokes all project role assignments bound to it.
func (s *Service) DeleteMemberGroup(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, groupID string, meta RequestMeta) error {
	if workspaceID.IsZero() || !id.ValidMemberGroup(groupID) {
		return apperr.InvalidArgument("INVALID_ID", "Valid workspace ID and group ID are required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID); err != nil {
		return err
	}
	return s.store.InTx(ctx, func(tx Tx) error {
		if txErr := tx.DeleteProjectAssignmentsForGroup(ctx, workspaceID, groupID); txErr != nil {
			return fmt.Errorf("delete group project assignments: %w", txErr)
		}
		ok, txErr := tx.DeleteMemberGroup(ctx, workspaceID, groupID)
		if txErr != nil {
			return fmt.Errorf("delete member group: %w", txErr)
		}
		if !ok {
			return apperr.NotFound("GROUP_NOT_FOUND", "Member group not found.")
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.group.deleted",
			TargetType:  "member_group",
			TargetID:    groupID,
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
		})
	})
}

// SetMemberGroupMembers atomically replaces the member list of a group after validating
// that every target user belongs to the workspace.
func (s *Service) SetMemberGroupMembers(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, groupID string, userIDs []id.UserID, meta RequestMeta) (MemberGroup, error) {
	if workspaceID.IsZero() || !id.ValidMemberGroup(groupID) {
		return MemberGroup{}, apperr.InvalidArgument("INVALID_ID", "Valid workspace ID and group ID are required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID); err != nil {
		return MemberGroup{}, err
	}
	if len(userIDs) > maxGroupMembersPerSync {
		return MemberGroup{}, apperr.InvalidArgument("TOO_MANY_MEMBERS", "At most 200 members can be assigned to a group.")
	}

	dedup := make([]id.UserID, 0, len(userIDs))
	seen := make(map[id.UserID]struct{}, len(userIDs))
	for _, uid := range userIDs {
		if uid.IsZero() {
			continue
		}
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		dedup = append(dedup, uid)
	}

	var grp MemberGroup
	err := s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		grp, txErr = tx.GetMemberGroup(ctx, workspaceID, groupID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("GROUP_NOT_FOUND", "Member group not found.")
			}
			return fmt.Errorf("load member group: %w", txErr)
		}
		for _, uid := range dedup {
			if _, mErr := tx.GetWorkspaceMember(ctx, workspaceID, uid); mErr != nil {
				if errors.Is(mErr, ErrNotFound) {
					return apperr.InvalidArgument("USER_NOT_IN_WORKSPACE", "All group members must belong to this workspace.")
				}
				return fmt.Errorf("verify workspace member: %w", mErr)
			}
		}
		if txErr = tx.ClearMemberGroupMembers(ctx, workspaceID, groupID); txErr != nil {
			return fmt.Errorf("clear member group members: %w", txErr)
		}
		for _, uid := range dedup {
			if txErr = tx.InsertMemberGroupMember(ctx, workspaceID, groupID, uid, actor.UserID); txErr != nil {
				return fmt.Errorf("insert member group member: %w", txErr)
			}
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.group.members_updated",
			TargetType:  "member_group",
			TargetID:    groupID,
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details:     map[string]any{"memberCount": len(dedup)},
		})
	})
	if err != nil {
		return MemberGroup{}, err
	}
	grp.MemberUserIDs = dedup
	return grp, nil
}

// GetProjectAccess returns all role assignments, overrides, and RBAC catalog metadata for a project.
func (s *Service) GetProjectAccess(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, projectID id.ProjectID, visibility string) (ProjectAccessSummary, error) {
	if workspaceID.IsZero() || projectID.IsZero() {
		return ProjectAccessSummary{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and project ID are required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID); err != nil {
		return ProjectAccessSummary{}, err
	}
	assignments, err := s.store.ListProjectRoleAssignments(ctx, workspaceID, projectID)
	if err != nil {
		return ProjectAccessSummary{}, fmt.Errorf("list project role assignments: %w", err)
	}
	overrides, err := s.store.ListProjectPermissionOverrides(ctx, workspaceID, projectID)
	if err != nil {
		return ProjectAccessSummary{}, fmt.Errorf("list project permission overrides: %w", err)
	}
	roles, perms := RBACCatalog()
	return ProjectAccessSummary{
		ProjectID:   projectID,
		Visibility:  visibility,
		Assignments: assignments,
		Overrides:   overrides,
		Roles:       roles,
		Permissions: perms,
	}, nil
}

// CreateProjectRoleAssignment binds a workspace member or member group to a built-in project role.
func (s *Service) CreateProjectRoleAssignment(ctx context.Context, actor Actor, in ProjectRoleAssignment, meta RequestMeta) (ProjectRoleAssignment, error) {
	if in.WorkspaceID.IsZero() || in.ProjectID.IsZero() {
		return ProjectRoleAssignment{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and project ID are required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, in.WorkspaceID); err != nil {
		return ProjectRoleAssignment{}, err
	}
	if in.SubjectType != SubjectTypeUser && in.SubjectType != SubjectTypeGroup {
		return ProjectRoleAssignment{}, apperr.InvalidArgument("INVALID_SUBJECT_TYPE", "Subject type must be user or group.")
	}
	if !isValidProjectRole(in.Role) {
		return ProjectRoleAssignment{}, apperr.InvalidArgument("INVALID_PROJECT_ROLE", "Unsupported project role.")
	}
	now := s.clock.Now().UTC()
	if in.ExpiresAt != nil && !in.ExpiresAt.After(now) {
		return ProjectRoleAssignment{}, apperr.InvalidArgument("INVALID_EXPIRY", "Temporary assignment expiry must be in the future.")
	}

	var created ProjectRoleAssignment
	err := s.store.InTx(ctx, func(tx Tx) error {
		if in.SubjectType == SubjectTypeUser {
			if _, txErr := tx.GetWorkspaceMember(ctx, in.WorkspaceID, id.UserID(in.SubjectID)); txErr != nil {
				if errors.Is(txErr, ErrNotFound) {
					return apperr.InvalidArgument("USER_NOT_IN_WORKSPACE", "User must belong to this workspace.")
				}
				return fmt.Errorf("check subject member: %w", txErr)
			}
		} else {
			if _, txErr := tx.GetMemberGroup(ctx, in.WorkspaceID, in.SubjectID); txErr != nil {
				if errors.Is(txErr, ErrNotFound) {
					return apperr.NotFound("GROUP_NOT_FOUND", "Member group not found.")
				}
				return fmt.Errorf("check subject group: %w", txErr)
			}
		}

		var txErr error
		created, txErr = tx.CreateProjectRoleAssignment(ctx, ProjectRoleAssignment{
			ID:          id.NewProjectRoleAssignment(),
			WorkspaceID: in.WorkspaceID,
			ProjectID:   in.ProjectID,
			SubjectType: in.SubjectType,
			SubjectID:   in.SubjectID,
			Role:        in.Role,
			ExpiresAt:   in.ExpiresAt,
			GrantedBy:   actor.UserID,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("ASSIGNMENT_EXISTS", "This subject already holds this role on the project.")
			}
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("PROJECT_NOT_FOUND", "Project not found in this workspace.")
			}
			return fmt.Errorf("create project role assignment: %w", txErr)
		}

		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: in.WorkspaceID,
			ActorID:     actor.UserID,
			Action:      "project.rbac.assignment_created",
			TargetType:  "project",
			TargetID:    in.ProjectID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details: map[string]any{
				"assignmentId": created.ID,
				"subjectType":  string(created.SubjectType),
				"subjectId":    created.SubjectID,
				"role":         string(created.Role),
			},
		})
	})
	if err != nil {
		return ProjectRoleAssignment{}, err
	}
	return created, nil
}

// DeleteProjectRoleAssignment revokes a role assignment on a project.
func (s *Service) DeleteProjectRoleAssignment(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, projectID id.ProjectID, assignmentID string, meta RequestMeta) error {
	if workspaceID.IsZero() || projectID.IsZero() || !id.ValidProjectRoleAssignment(assignmentID) {
		return apperr.InvalidArgument("INVALID_ID", "Valid workspace, project, and assignment IDs are required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID); err != nil {
		return err
	}
	return s.store.InTx(ctx, func(tx Tx) error {
		ok, txErr := tx.DeleteProjectRoleAssignment(ctx, workspaceID, projectID, assignmentID)
		if txErr != nil {
			return fmt.Errorf("delete project role assignment: %w", txErr)
		}
		if !ok {
			return apperr.NotFound("ASSIGNMENT_NOT_FOUND", "Project role assignment not found.")
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actor.UserID,
			Action:      "project.rbac.assignment_deleted",
			TargetType:  "project",
			TargetID:    projectID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details:     map[string]any{"assignmentId": assignmentID},
		})
	})
}

// UpsertProjectPermissionOverride grants or explicitly restricts a single permission for a user on a project.
func (s *Service) UpsertProjectPermissionOverride(ctx context.Context, actor Actor, in ProjectPermissionOverride, meta RequestMeta) (ProjectPermissionOverride, error) {
	if in.WorkspaceID.IsZero() || in.ProjectID.IsZero() || in.UserID.IsZero() {
		return ProjectPermissionOverride{}, apperr.InvalidArgument("INVALID_ID", "Workspace, project, and user IDs are required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, in.WorkspaceID); err != nil {
		return ProjectPermissionOverride{}, err
	}
	if !isValidProjectPermission(in.Permission) {
		return ProjectPermissionOverride{}, apperr.InvalidArgument("INVALID_PERMISSION", "Unsupported project permission.")
	}
	if in.Effect != PermissionEffectAllow && in.Effect != PermissionEffectDeny {
		return ProjectPermissionOverride{}, apperr.InvalidArgument("INVALID_EFFECT", "Override effect must be allow or deny.")
	}
	reason := strings.TrimSpace(in.Reason)
	if len(reason) > maxOverrideReasonLen {
		return ProjectPermissionOverride{}, apperr.InvalidArgument("INVALID_REASON", "Override reason must be at most 300 characters.")
	}
	now := s.clock.Now().UTC()
	if in.ExpiresAt != nil && !in.ExpiresAt.After(now) {
		return ProjectPermissionOverride{}, apperr.InvalidArgument("INVALID_EXPIRY", "Override expiration must be in the future.")
	}

	var saved ProjectPermissionOverride
	err := s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.GetWorkspaceMember(ctx, in.WorkspaceID, in.UserID); txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.InvalidArgument("USER_NOT_IN_WORKSPACE", "User must belong to this workspace.")
			}
			return fmt.Errorf("check override target member: %w", txErr)
		}
		var txErr error
		saved, txErr = tx.UpsertProjectPermissionOverride(ctx, ProjectPermissionOverride{
			ID:          id.NewProjectPermissionOverride(),
			WorkspaceID: in.WorkspaceID,
			ProjectID:   in.ProjectID,
			UserID:      in.UserID,
			Permission:  in.Permission,
			Effect:      in.Effect,
			Reason:      reason,
			ExpiresAt:   in.ExpiresAt,
			GrantedBy:   actor.UserID,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("PROJECT_NOT_FOUND", "Project not found in this workspace.")
			}
			return fmt.Errorf("upsert project permission override: %w", txErr)
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: in.WorkspaceID,
			ActorID:     actor.UserID,
			Action:      "project.rbac.override_saved",
			TargetType:  "project",
			TargetID:    in.ProjectID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details: map[string]any{
				"userId":     in.UserID.String(),
				"permission": string(in.Permission),
				"effect":     string(in.Effect),
			},
		})
	})
	if err != nil {
		return ProjectPermissionOverride{}, err
	}
	return saved, nil
}

// DeleteProjectPermissionOverride removes a per-user permission override.
func (s *Service) DeleteProjectPermissionOverride(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, projectID id.ProjectID, overrideID string, meta RequestMeta) error {
	if workspaceID.IsZero() || projectID.IsZero() || !id.ValidProjectPermissionOverride(overrideID) {
		return apperr.InvalidArgument("INVALID_ID", "Valid workspace, project, and override IDs are required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID); err != nil {
		return err
	}
	return s.store.InTx(ctx, func(tx Tx) error {
		ok, txErr := tx.DeleteProjectPermissionOverride(ctx, workspaceID, projectID, overrideID)
		if txErr != nil {
			return fmt.Errorf("delete project permission override: %w", txErr)
		}
		if !ok {
			return apperr.NotFound("OVERRIDE_NOT_FOUND", "Permission override not found.")
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actor.UserID,
			Action:      "project.rbac.override_deleted",
			TargetType:  "project",
			TargetID:    projectID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details:     map[string]any{"overrideId": overrideID},
		})
	})
}

// PreviewProjectPermissions evaluates before-and-after effective permissions for a member
// without modifying persisted state or assuming their identity (PRD §8.3).
func (s *Service) PreviewProjectPermissions(ctx context.Context, actor Actor, in PermissionPreviewInput) (PermissionPreviewResult, error) {
	if in.WorkspaceID.IsZero() || in.ProjectID.IsZero() || in.TargetUserID.IsZero() {
		return PermissionPreviewResult{}, apperr.InvalidArgument("INVALID_ID", "Workspace, project, and target user IDs are required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, in.WorkspaceID); err != nil {
		return PermissionPreviewResult{}, err
	}

	targetMember, err := s.store.GetWorkspaceMember(ctx, in.WorkspaceID, in.TargetUserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return PermissionPreviewResult{}, apperr.NotFound("MEMBER_NOT_FOUND", "Target user is not a member of this workspace.")
		}
		return PermissionPreviewResult{}, fmt.Errorf("load target workspace member: %w", err)
	}
	targetUser, err := s.store.GetUserByID(ctx, in.TargetUserID)
	if err != nil {
		return PermissionPreviewResult{}, fmt.Errorf("load target user: %w", err)
	}
	groups, err := s.store.ListMemberGroups(ctx, in.WorkspaceID)
	if err != nil {
		return PermissionPreviewResult{}, fmt.Errorf("list member groups: %w", err)
	}
	groupNames := make(map[string]string, len(groups))
	for _, g := range groups {
		groupNames[g.ID] = g.Name
	}

	currentGroupIDs, err := s.store.ListUserGroupIDs(ctx, in.WorkspaceID, in.TargetUserID)
	if err != nil {
		return PermissionPreviewResult{}, fmt.Errorf("load target user groups: %w", err)
	}
	currentAssignments, err := s.store.ListProjectRoleAssignments(ctx, in.WorkspaceID, in.ProjectID)
	if err != nil {
		return PermissionPreviewResult{}, fmt.Errorf("load project assignments: %w", err)
	}
	currentOverrides, err := s.store.ListProjectPermissionOverrides(ctx, in.WorkspaceID, in.ProjectID)
	if err != nil {
		return PermissionPreviewResult{}, fmt.Errorf("load project overrides: %w", err)
	}

	now := s.clock.Now().UTC()
	before := EvaluateProjectPermissions(EvalProjectPermissionsInput{
		UserID:            in.TargetUserID,
		WorkspaceRole:     targetMember.Role,
		ProjectVisibility: in.ProjectVisibility,
		ProjectCreatorID:  in.ProjectCreatorID,
		UserGroupIDs:      currentGroupIDs,
		GroupNames:        groupNames,
		Assignments:       currentAssignments,
		Overrides:         currentOverrides,
		Now:               now,
	})

	// Build hypothetical state cleanly without mutating live records.
	afterVis := in.ProjectVisibility
	if in.HypotheticalVis != "" {
		afterVis = in.HypotheticalVis
	}
	afterGroupIDs := make([]string, 0, len(currentGroupIDs)+len(in.AddToGroupIDs))
	for _, gid := range currentGroupIDs {
		if !slices.Contains(in.RemoveFromGroupIDs, gid) {
			afterGroupIDs = append(afterGroupIDs, gid)
		}
	}
	for _, gid := range in.AddToGroupIDs {
		if !slices.Contains(afterGroupIDs, gid) {
			afterGroupIDs = append(afterGroupIDs, gid)
		}
	}

	afterAssignments := make([]ProjectRoleAssignment, 0, len(currentAssignments)+len(in.AddAssignments))
	for _, a := range currentAssignments {
		if !slices.Contains(in.RemoveAssignmentIDs, a.ID) {
			afterAssignments = append(afterAssignments, a)
		}
	}
	afterAssignments = append(afterAssignments, in.AddAssignments...)

	afterOverrides := make([]ProjectPermissionOverride, 0, len(currentOverrides)+len(in.AddOverrides))
	for _, o := range currentOverrides {
		if !slices.Contains(in.RemoveOverrideIDs, o.ID) {
			afterOverrides = append(afterOverrides, o)
		}
	}
	afterOverrides = append(afterOverrides, in.AddOverrides...)

	after := EvaluateProjectPermissions(EvalProjectPermissionsInput{
		UserID:            in.TargetUserID,
		WorkspaceRole:     targetMember.Role,
		ProjectVisibility: afterVis,
		ProjectCreatorID:  in.ProjectCreatorID,
		UserGroupIDs:      afterGroupIDs,
		GroupNames:        groupNames,
		Assignments:       afterAssignments,
		Overrides:         afterOverrides,
		Now:               now,
	})

	return PermissionPreviewResult{
		TargetUserID:   targetUser.ID,
		TargetUsername: targetUser.Username,
		TargetDisplay:  targetUser.DisplayName,
		WorkspaceRole:  targetMember.Role,
		Before:         before,
		After:          after,
		Changes:        DiffProjectPermissions(before, after),
	}, nil
}

func isValidProjectRole(role ProjectRole) bool {
	switch role {
	case ProjectRoleLead, ProjectRoleDeveloper, ProjectRoleOperator, ProjectRoleTester, ProjectRoleGuest:
		return true
	default:
		return false
	}
}

func isValidProjectPermission(perm ProjectPermission) bool {
	for _, p := range permissionCatalog {
		if p.Key == perm {
			return true
		}
	}
	return false
}
