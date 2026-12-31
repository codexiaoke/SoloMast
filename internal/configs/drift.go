package configs

import (
	"slices"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/driftprobe"
	"solomast/internal/platform/id"
)

// DriftHost is a device-scoped inventory. The generation serializes scan and decision receipts.
type DriftHost struct {
	DeviceID, Name, Issue       string
	EnabledBy                   id.UserID
	Allowed, Online, Authorized bool
	CheckedAt                   *time.Time
	Generation                  int64
	Items                       []DriftItem
	Events                      []DriftEvent
}

// DriftSource pins an observation to an acknowledged deployment, never an editable draft.
type DriftSource struct {
	Label, ProjectID, Environment, Expected, Kind, Ports string
	Revision                                             int
	Protected                                            bool
}

// DriftItem keeps observations separate from the owner's versioned local override.
type DriftItem struct {
	ExpectedPorts                                   string
	Project                                         string `json:"-"`
	AutoBy                                          id.UserID
	ID                                              string
	Reading                                         driftprobe.Reading
	Source                                          DriftSource
	Expected, Confirmed, Policy, Disposition        string
	Revision, Version, StartHour, EndHour, Failures int
	FoundAt, CheckedAt                              time.Time
	Pending                                         bool
	History                                         []DriftEvent
}

// DriftEvent records evidence and decisions without configuration bodies.
type DriftEvent struct {
	ItemID, Action, Actual, Expected string
	Actor                            id.UserID
	At                               time.Time
	Version                          int
}

// DriftChange includes the exact revision seen when opening the review.
type DriftChange struct {
	DeviceID, ID, Action, Policy string
	Revision, StartHour, EndHour int
}

// DriftConflict tells the client to refresh rather than replay a stale decision.
func DriftConflict() error {
	return apperr.Conflict("DRIFT_CHANGED", "Refresh and review the latest device configuration.")
}

// State prioritizes missing evidence over previous resolutions.
func (i DriftItem) State() string {
	switch {
	case i.Pending:
		return "unknown"
	case i.Source.Protected:
		return "protected"
	case i.Disposition != "":
		return i.Disposition
	case i.Expected == "":
		return "candidate"
	case i.Expected == i.Reading.Actual:
		return "matched"
	case i.Failures >= 3:
		return "failed"
	default:
		return "changed"
	}
}

// Writable limits automatic and manual recovery to a verified, unprotected field.
func (i DriftItem) Writable() bool {
	return i.Reading.Kind == "docker" && !i.Source.Protected && !i.Pending && i.Expected != "" && i.Policy != "observe"
}

func (h *DriftHost) record(i *DriftItem, action string, actor id.UserID, now time.Time) {
	i.Revision++
	e := DriftEvent{ItemID: i.ID, Action: action, Actual: i.Reading.Actual, Expected: i.Expected, Version: i.Version, Actor: actor, At: now}
	h.Events = append(h.Events, e)
	i.History = append([]DriftEvent{e}, i.History...)
	i.History = i.History[:min(len(i.History), 12)]
}

func (h *DriftHost) reconcile(report driftprobe.Report, sources map[string]DriftSource, now time.Time) {
	index := make(map[string]int, len(h.Items))
	for n, i := range h.Items {
		index[i.Reading.Kind+"/"+i.Reading.Key] = n
	}
	seen := make(map[string]bool)
	h.CheckedAt = &now
	h.Issue = ""
	if report.Partial {
		h.Issue = "partial"
	}
	for _, r := range report.Items {
		key := r.Kind + "/" + r.Key
		src, known := sources[r.Owner+"/"+r.Service]
		if !r.Valid() || seen[key] || (r.Owner != "" && (!known || src.Kind != r.Kind)) {
			h.Issue = "partial"
			continue
		}
		seen[key] = true
		n, exists := index[key]
		if !exists {
			n = len(h.Items)
			h.Items = append(h.Items, DriftItem{ID: id.NewDriftItem(), Policy: "assist", FoundAt: now})
		}
		i := &h.Items[n]
		changed := i.Reading != r || i.Source != src
		wasPending := i.Pending
		if !exists || i.Source.Revision != src.Revision || i.Reading.Owner != r.Owner || i.Source.Expected != src.Expected {
			i.Expected, i.Confirmed = src.Expected, src.Expected
			i.ExpectedPorts = src.Ports
			if src.Expected != "" {
				i.Version++
			}
			// Automatic grants never follow a replacement deployment or a new target.
			i.Policy, i.Failures, i.AutoBy = "assist", 0, ""
			i.StartHour, i.EndHour = 0, 0
		}
		if changed {
			i.Disposition = ""
			i.FoundAt = now
		}
		i.Reading, i.Source, i.CheckedAt, i.Pending = r, src, now, false
		if i.Expected == r.Actual {
			i.Confirmed = r.Actual
			i.Failures = 0
		}
		if changed || wasPending {
			h.record(i, i.State(), "", now)
		}
	}
	for n := range h.Items {
		i := &h.Items[n]
		if !seen[i.Reading.Kind+"/"+i.Reading.Key] && !i.Pending {
			i.Pending = true
			h.record(i, "unknown", "", now)
		}
	}
}

func (i DriftItem) due(now time.Time) bool {
	if i.Policy != "auto" || !i.Writable() || i.State() != "changed" {
		return false
	}
	hour := (now.UTC().Hour() + 8) % 24
	if i.StartHour < i.EndHour {
		return hour >= i.StartHour && hour < i.EndHour
	}
	return hour >= i.StartHour || hour < i.EndHour
}

func (i *DriftItem) decide(c DriftChange) error {
	if i.Revision != c.Revision || i.Pending || i.Source.Protected {
		return DriftConflict()
	}
	changed := i.Expected != "" && i.Expected != i.Reading.Actual
	switch c.Action {
	case "enroll", "adopt":
		if c.Action == "enroll" && i.Expected != "" || c.Action == "adopt" && !changed {
			return DriftConflict()
		}
		i.Expected, i.Confirmed = i.Reading.Actual, i.Reading.Actual
		i.ExpectedPorts = i.Reading.Ports
		i.Version++
		i.Disposition, i.Failures = "", 0
		if i.Policy == "auto" {
			i.Policy, i.AutoBy = "assist", ""
		}
	case "ignore":
		if i.Expected != "" {
			return DriftConflict()
		}
		i.Disposition = "ignored"
	case "defer":
		if !changed {
			return DriftConflict()
		}
		i.Disposition = "deferred"
	case "restore":
		if !i.Writable() || !changed {
			return DriftConflict()
		}
	case "policy":
		if i.Expected == "" || !slices.Contains([]string{"observe", "assist", "auto"}, c.Policy) {
			return DriftConflict()
		}
		if c.Policy == "auto" && (i.Reading.Kind != "docker" || c.StartHour < 0 || c.StartHour > 23 || c.EndHour < 1 || c.EndHour > 24 || c.StartHour == c.EndHour) {
			return DriftConflict()
		}
		if c.Policy != "auto" {
			c.StartHour, c.EndHour = 0, 0
		}
		i.Policy, i.StartHour, i.EndHour = c.Policy, c.StartHour, c.EndHour
		i.Disposition, i.Failures = "", 0
	default:
		return DriftConflict()
	}
	return nil
}
