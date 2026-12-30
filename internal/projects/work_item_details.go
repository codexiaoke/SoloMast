package projects

import (
	"context"
	"fmt"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// ChecklistEntry belongs to one work item and has no independent task lifecycle.
type ChecklistEntry struct {
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// WorkItemDetails keeps the authenticated writer and optional project-specific fields.
// Absence and explicit clearing differ for work items with legacy browser-only data.
type WorkItemDetails struct {
	AgentID       id.AgentID        `json:"agentId"`
	AgentName     string            `json:"agentName"`
	Kind          *string           `json:"kind,omitempty"`
	Criteria      *string           `json:"criteria,omitempty"`
	Branch        *string           `json:"branch,omitempty"`
	Checklist     *[]ChecklistEntry `json:"checklist,omitempty"`
	ManagedParent bool              `json:"managedParent,omitempty"`
}

// AgentWorkItemPatch binds a partial change to the project authorized by the gateway.
type AgentWorkItemPatch struct {
	ProjectID id.ProjectID
	AgentID   id.AgentID
	AgentName string
	ParentID  *string
	Kind      *string
	Criteria  *string
	Branch    *string
	Checklist *[]ChecklistEntry
}

func applyAgentPatch(ctx context.Context, tx Tx, item *WorkItem, patch *AgentWorkItemPatch) error {
	if patch == nil {
		return nil
	}
	if patch.AgentID.IsZero() || item.ProjectID.IsZero() || item.ProjectID != patch.ProjectID || item.PersonalOnly {
		return apperr.Forbidden("PROJECT_WRITE_DENIED", "The task is outside the authorized project.")
	}
	var details WorkItemDetails
	if item.Details != nil {
		details = *item.Details
	}
	details.AgentID, details.AgentName = patch.AgentID, patch.AgentName
	if patch.Kind != nil {
		switch *patch.Kind {
		case "epic", "requirement", "task", "bug":
			details.Kind = patch.Kind
		default:
			return apperr.InvalidArgument("INVALID_TASK_KIND", "Unsupported work item kind.")
		}
	}
	if patch.Criteria != nil {
		if len(*patch.Criteria) > maxWorkItemDescLen {
			return apperr.InvalidArgument("INVALID_CRITERIA", "Acceptance criteria exceed 5000 bytes.")
		}
		details.Criteria = patch.Criteria
	}
	if patch.Branch != nil {
		if len(*patch.Branch) > 255 {
			return apperr.InvalidArgument("INVALID_BRANCH", "Branch exceeds 255 bytes.")
		}
		details.Branch = patch.Branch
	}
	if patch.Checklist != nil {
		if len(*patch.Checklist) > 50 {
			return apperr.InvalidArgument("INVALID_CHECKLIST", "A checklist supports at most 50 entries.")
		}
		for _, entry := range *patch.Checklist {
			if strings.TrimSpace(entry.Title) == "" || len(entry.Title) > maxTitleLen {
				return apperr.InvalidArgument("INVALID_CHECKLIST", "Checklist titles must be 1-200 bytes.")
			}
		}
		details.Checklist = patch.Checklist
	}
	if patch.ParentID != nil {
		details.ManagedParent = true
		item.ParentID = ""
		if *patch.ParentID != "" {
			parent, err := id.ParseWorkItem(*patch.ParentID)
			if err != nil || parent == item.ID {
				return apperr.InvalidArgument("INVALID_PARENT", "Invalid parent work item.")
			}
			ok, err := tx.CanParentWorkItem(ctx, item.WorkspaceID, item.ProjectID, item.ID, parent)
			if err != nil {
				return fmt.Errorf("check task ancestry: %w", err)
			}
			if !ok {
				return apperr.InvalidArgument("INVALID_PARENT", "Parent must be in the same project and cannot be a descendant.")
			}
			item.ParentID = parent
		}
	}
	item.Details = &details
	return nil
}

func agentAudit(patch *AgentWorkItemPatch) map[string]any {
	if patch == nil {
		return nil
	}
	return map[string]any{"agentId": patch.AgentID.String(), "projectId": patch.ProjectID.String()}
}
