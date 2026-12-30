package projects

import (
	"context"
	"slices"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// IterationChange distinguishes omitted values from explicit clears on an existing iteration.
type IterationChange struct {
	IterationID string         `json:"iterationId"`
	BaseVersion int32          `json:"baseVersion"`
	Title       *string        `json:"title"`
	Goal        *string        `json:"goal"`
	Status      *string        `json:"status"`
	StartDate   *string        `json:"startDate"`
	TargetDate  *string        `json:"targetDate"`
	Blocker     *string        `json:"blocker"`
	Delivery    *string        `json:"delivery"`
	Acceptance  *string        `json:"acceptance"`
	WorkItemIDs *[]string      `json:"workItemIds"`
	Release     *ReleaseReport `json:"release"`
}

// ReleaseReport records a release that already happened, without executing a deployment.
type ReleaseReport struct {
	Version     string   `json:"version"`
	Channel     string   `json:"channel"`
	PublishedOn string   `json:"publishedOn"`
	Notes       string   `json:"notes"`
	WorkItemIDs []string `json:"workItemIds"`
}

// MilestoneChange can detach a milestone from an iteration with an explicit empty iteration ID.
type MilestoneChange struct {
	MilestoneID string  `json:"milestoneId"`
	BaseVersion int32   `json:"baseVersion"`
	IterationID *string `json:"iterationId"`
	Title       *string `json:"title"`
	TargetDate  *string `json:"targetDate"`
	Status      *string `json:"status"`
	ReachedOn   *string `json:"reachedOn"`
	Result      *string `json:"result"`
}

func planText(dst *string, change *string) {
	if change != nil {
		*dst = strings.TrimSpace(*change)
	}
}

func invalidPlan(message string) error {
	return apperr.InvalidArgument("INVALID_PROJECT_PLAN", message)
}

func checkPlanVersion(current, base int32) error {
	if current != base {
		return apperr.Conflict("PLAN_CONFLICT", "Read the latest project plan before saving.")
	}
	return nil
}

func validPlanDate(day string) bool {
	if day == "" {
		return true
	}
	_, err := time.Parse(time.DateOnly, day)
	return err == nil && !strings.HasPrefix(day, "0000")
}

// SaveIteration commits a conditional plan revision and its audit event atomically.
func (s *Service) SaveIteration(ctx context.Context, scope ProjectScope, c IterationChange) (Iteration, error) {
	var saved Iteration
	if c == (IterationChange{IterationID: c.IterationID, BaseVersion: c.BaseVersion}) {
		return saved, invalidPlan("Provide an iteration change.")
	}
	action := "iteration.saved"
	if c.Release != nil {
		action = "iteration.release_recorded"
	}
	err := writeProjectRecord(ctx, s, scope, action, func(tx Tx, _ Project) (id.IterationID, int32, error) {
		row := Iteration{Status: "planned", Releases: []IterationRelease{}, WorkItemIDs: []string{}}
		if c.IterationID == "" {
			row.ID = id.NewIteration()
		} else {
			key, err := id.ParseIteration(c.IterationID)
			if err != nil {
				return "", 0, invalidPlan("Invalid iteration ID.")
			}
			row, err = tx.ProjectIteration(ctx, scope, key)
			if err != nil {
				return "", 0, err
			}
		}
		if err := checkPlanVersion(row.Version, c.BaseVersion); err != nil {
			return "", 0, err
		}
		planText(&row.Title, c.Title)
		planText(&row.Goal, c.Goal)
		planText(&row.Status, c.Status)
		planText(&row.StartDate, c.StartDate)
		planText(&row.TargetDate, c.TargetDate)
		planText(&row.Blocker, c.Blocker)
		planText(&row.Delivery, c.Delivery)
		planText(&row.Acceptance, c.Acceptance)
		if row.Title == "" || len(row.Title) > 300 || len(row.Goal) > 4000 || len(row.Blocker) > 2000 || len(row.Delivery) > 8000 || len(row.Acceptance) > 4000 || !slices.Contains([]string{"planned", "active", "completed", "canceled"}, row.Status) {
			return "", 0, invalidPlan("Check iteration title, text lengths and status.")
		}
		if !validPlanDate(row.StartDate) || !validPlanDate(row.TargetDate) || row.TargetDate != "" && row.StartDate > row.TargetDate {
			return "", 0, invalidPlan("Expected ordered YYYY-MM-DD iteration dates.")
		}
		if c.WorkItemIDs != nil {
			row.WorkItemIDs = *c.WorkItemIDs
		}
		if len(row.WorkItemIDs) > 200 {
			return "", 0, invalidPlan("Use at most 200 work items.")
		}
		if c.WorkItemIDs != nil || c.Release != nil {
			tasks, err := linkedProjectTasks(ctx, tx, scope, row.WorkItemIDs)
			if err != nil {
				return "", 0, err
			}
			if len(tasks) != len(row.WorkItemIDs) {
				return "", 0, invalidPlan("Duplicate work item.")
			}
			if c.Release != nil {
				if err := appendRelease(&row, scope, *c.Release, tasks, s.clock.Now()); err != nil {
					return "", 0, err
				}
			}
		}
		row.Version++
		var err error
		saved, err = tx.SaveProjectIteration(ctx, scope, row)
		return saved.ID, saved.Version, err
	})
	return saved, err
}

func appendRelease(row *Iteration, scope ProjectScope, input ReleaseReport, tasks map[string]WorkItem, now time.Time) error {
	release := IterationRelease{Version: strings.TrimSpace(input.Version), Channel: strings.TrimSpace(input.Channel), PublishedOn: input.PublishedOn, Notes: strings.TrimSpace(input.Notes), Items: []ReleasedWorkItem{}, AgentID: scope.AgentID, AgentName: scope.AgentName}
	if row.Status == "canceled" || release.Version == "" || release.Channel == "" || len(release.Channel) > 120 || len(release.Version) > 120 || len(release.Notes) > 4000 || !occurred(release.PublishedOn, now) {
		return invalidPlan("Record an actual release with version, channel and publication date.")
	}
	for _, prior := range row.Releases {
		if prior.Version == release.Version && prior.Channel == release.Channel {
			return apperr.Conflict("RELEASE_EXISTS", "This version was already recorded on this channel.")
		}
	}
	for _, key := range input.WorkItemIDs {
		task, ok := tasks[key]
		if !ok || task.Status != WorkItemStatusDone {
			return invalidPlan("Release items must be distinct, completed tasks in this iteration.")
		}
		release.Items = append(release.Items, ReleasedWorkItem{ID: key, Title: task.Title})
		delete(tasks, key)
	}
	row.Releases = append(row.Releases, release)
	return nil
}

func occurred(day string, now time.Time) bool {
	// Date-only reports may originate in a timezone already ahead of UTC.
	return day != "" && validPlanDate(day) && day <= now.UTC().Add(14*time.Hour).Format(time.DateOnly)
}

// SaveMilestone records the actual achievement separately from the target date.
func (s *Service) SaveMilestone(ctx context.Context, scope ProjectScope, c MilestoneChange) (Milestone, error) {
	var saved Milestone
	if c == (MilestoneChange{MilestoneID: c.MilestoneID, BaseVersion: c.BaseVersion}) {
		return saved, invalidPlan("Provide a milestone change.")
	}
	err := writeProjectRecord(ctx, s, scope, "milestone.saved", func(tx Tx, _ Project) (id.MilestoneID, int32, error) {
		row := Milestone{Status: "planned"}
		if c.MilestoneID == "" {
			row.ID = id.NewMilestone()
		} else {
			key, err := id.ParseMilestone(c.MilestoneID)
			if err != nil {
				return "", 0, invalidPlan("Invalid milestone ID.")
			}
			row, err = tx.ProjectMilestone(ctx, scope, key)
			if err != nil {
				return "", 0, err
			}
		}
		if err := checkPlanVersion(row.Version, c.BaseVersion); err != nil {
			return "", 0, err
		}
		if c.IterationID != nil {
			row.IterationID = ""
			if *c.IterationID != "" {
				key, err := id.ParseIteration(*c.IterationID)
				if err != nil {
					return "", 0, invalidPlan("Invalid iteration ID.")
				}
				if _, err = tx.ProjectIteration(ctx, scope, key); err != nil {
					return "", 0, err
				}
				row.IterationID = key
			}
		}
		planText(&row.Title, c.Title)
		planText(&row.Status, c.Status)
		planText(&row.TargetDate, c.TargetDate)
		if row.Status != "reached" {
			row.ReachedOn = ""
		}
		planText(&row.ReachedOn, c.ReachedOn)
		planText(&row.Result, c.Result)
		if row.Title == "" || len(row.Title) > 300 || len(row.Result) > 4000 || !validPlanDate(row.TargetDate) || !slices.Contains([]string{"planned", "active", "reached", "canceled"}, row.Status) {
			return "", 0, invalidPlan("Check milestone title, date, result and status.")
		}
		if row.Status == "reached" && !occurred(row.ReachedOn, s.clock.Now()) || row.Status != "reached" && row.ReachedOn != "" {
			return "", 0, invalidPlan("Only reached milestones require an actual reachedOn date.")
		}
		row.Version++
		var err error
		saved, err = tx.SaveProjectMilestone(ctx, scope, row)
		return saved.ID, saved.Version, err
	})
	return saved, err
}
