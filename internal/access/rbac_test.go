package access_test

import (
	"testing"
	"time"

	"solomast/internal/access"
	"solomast/internal/platform/id"
)

func decisionMap(eval access.ProjectPermissionEvaluation) map[access.ProjectPermission]access.ProjectPermissionDecision {
	out := make(map[access.ProjectPermission]access.ProjectPermissionDecision, len(eval.Decisions))
	for _, d := range eval.Decisions {
		out[d.Permission] = d
	}
	return out
}

func TestEvaluateProjectPermissions(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	future := now.Add(48 * time.Hour)
	past := now.Add(-1 * time.Hour)

	wsID := id.NewWorkspace()
	prjID := id.NewProject()
	ownerID := id.NewUser()
	devID := id.NewUser()
	grpFrontend := id.NewMemberGroup()

	t.Run("private project does not inherit group assignment", func(t *testing.T) {
		t.Parallel()
		eval := access.EvaluateProjectPermissions(access.EvalProjectPermissionsInput{
			UserID:            devID,
			WorkspaceRole:     access.WorkspaceRoleMember,
			ProjectVisibility: "private",
			ProjectCreatorID:  ownerID,
			UserGroupIDs:      []string{grpFrontend},
			GroupNames:        map[string]string{grpFrontend: "前端组"},
			Assignments: []access.ProjectRoleAssignment{
				{
					ID:          id.NewProjectRoleAssignment(),
					WorkspaceID: wsID,
					ProjectID:   prjID,
					SubjectType: access.SubjectTypeGroup,
					SubjectID:   grpFrontend,
					Role:        access.ProjectRoleDeveloper,
				},
			},
			Now: now,
		})
		if eval.CanView {
			t.Fatalf("expected private project to ignore group grant")
		}
	})

	t.Run("members visibility inherits group role and explicit deny wins over role", func(t *testing.T) {
		t.Parallel()
		eval := access.EvaluateProjectPermissions(access.EvalProjectPermissionsInput{
			UserID:            devID,
			WorkspaceRole:     access.WorkspaceRoleMember,
			ProjectVisibility: "members",
			ProjectCreatorID:  ownerID,
			UserGroupIDs:      []string{grpFrontend},
			GroupNames:        map[string]string{grpFrontend: "前端组"},
			Assignments: []access.ProjectRoleAssignment{
				{
					ID:          id.NewProjectRoleAssignment(),
					WorkspaceID: wsID,
					ProjectID:   prjID,
					SubjectType: access.SubjectTypeGroup,
					SubjectID:   grpFrontend,
					Role:        access.ProjectRoleDeveloper,
				},
			},
			Overrides: []access.ProjectPermissionOverride{
				{
					ID:          id.NewProjectPermissionOverride(),
					WorkspaceID: wsID,
					ProjectID:   prjID,
					UserID:      devID,
					Permission:  access.PermProjectGitWrite,
					Effect:      access.PermissionEffectDeny,
					Reason:      "外包只读期限制推送",
				},
				{
					ID:          id.NewProjectPermissionOverride(),
					WorkspaceID: wsID,
					ProjectID:   prjID,
					UserID:      devID,
					Permission:  access.PermProjectDeployProd,
					Effect:      access.PermissionEffectAllow,
					Reason:      "值班临时放行",
					ExpiresAt:   &future,
				},
			},
			Now: now,
		})

		if !eval.CanView {
			t.Fatalf("expected group member to view members-visible project")
		}
		dm := decisionMap(eval)
		if !dm[access.PermProjectDocsEdit].Allowed {
			t.Fatalf("expected docs edit via group developer role")
		}
		if dm[access.PermProjectGitWrite].Allowed {
			t.Fatalf("expected explicit deny to override developer role git write")
		}
		if dm[access.PermProjectGitWrite].DeniedBy != "外包只读期限制推送" {
			t.Fatalf("unexpected deny reason: %q", dm[access.PermProjectGitWrite].DeniedBy)
		}
		if !dm[access.PermProjectDeployProd].Allowed || dm[access.PermProjectDeployProd].ExpiresAt == nil {
			t.Fatalf("expected temporary explicit prod deploy grant with expiry")
		}
		if dm[access.PermProjectSecretsReadPlain].Allowed {
			t.Fatalf("sensitive secret plaintext must stay denied without explicit grant")
		}
	})

	t.Run("expired temporary grant is ignored and preview diff detects removal", func(t *testing.T) {
		t.Parallel()
		before := access.EvaluateProjectPermissions(access.EvalProjectPermissionsInput{
			UserID:            devID,
			WorkspaceRole:     access.WorkspaceRoleMember,
			ProjectVisibility: "members",
			ProjectCreatorID:  ownerID,
			UserGroupIDs:      []string{grpFrontend},
			GroupNames:        map[string]string{grpFrontend: "前端组"},
			Assignments: []access.ProjectRoleAssignment{
				{
					ID:          id.NewProjectRoleAssignment(),
					WorkspaceID: wsID,
					ProjectID:   prjID,
					SubjectType: access.SubjectTypeGroup,
					SubjectID:   grpFrontend,
					Role:        access.ProjectRoleDeveloper,
				},
				{
					ID:          id.NewProjectRoleAssignment(),
					WorkspaceID: wsID,
					ProjectID:   prjID,
					SubjectType: access.SubjectTypeUser,
					SubjectID:   devID.String(),
					Role:        access.ProjectRoleLead,
					ExpiresAt:   &past,
				},
			},
			Now: now,
		})
		after := access.EvaluateProjectPermissions(access.EvalProjectPermissionsInput{
			UserID:            devID,
			WorkspaceRole:     access.WorkspaceRoleMember,
			ProjectVisibility: "members",
			ProjectCreatorID:  ownerID,
			UserGroupIDs:      nil,
			Assignments: []access.ProjectRoleAssignment{
				{
					ID:          id.NewProjectRoleAssignment(),
					WorkspaceID: wsID,
					ProjectID:   prjID,
					SubjectType: access.SubjectTypeGroup,
					SubjectID:   grpFrontend,
					Role:        access.ProjectRoleDeveloper,
				},
			},
			Now: now,
		})

		beforeMap := decisionMap(before)
		if beforeMap[access.PermProjectAdmin].Allowed {
			t.Fatalf("expired lead assignment should not grant project.admin")
		}
		if after.CanView {
			t.Fatalf("removing user from frontend group should revoke access")
		}
		changes := access.DiffProjectPermissions(before, after)
		if len(changes) == 0 {
			t.Fatalf("expected non-empty permission diff when removing user from group")
		}
	})
}
