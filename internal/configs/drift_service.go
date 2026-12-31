package configs

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"solomast/internal/devices"
	"solomast/internal/platform/apperr"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/driftprobe"
	"solomast/internal/platform/id"
)

// DriftStore rechecks host ownership and deployment references before a decision commits.
type DriftStore interface {
	DriftHosts(context.Context, Actor, string) ([]DriftHost, error)
	DriftSources(context.Context, Actor, string) (map[string]DriftSource, error)
	SaveDrift(context.Context, Actor, *DriftHost, string, *DriftItem) error
}

// DriftFleet restricts inventory collection to authenticated device connections.
type DriftFleet interface {
	Online(string, string) bool
	Operate(context.Context, devices.Key, proto.Frame) (proto.Frame, error)
}

// DriftService serializes device operations without holding database locks during I/O.
type DriftService struct {
	Store DriftStore
	Fleet DriftFleet
	busy  sync.Map
	queue chan devices.Key
}

// NewDriftService bounds pending heartbeat work independently of interactive traffic.
func NewDriftService(store DriftStore, fleet DriftFleet) *DriftService {
	return &DriftService{Store: store, Fleet: fleet, queue: make(chan devices.Key, 256)}
}

// Schedule coalesces overload by leaving retries to the next heartbeat.
func (s *DriftService) Schedule(k devices.Key) {
	select {
	case s.queue <- k:
	default:
	}
}

// Run consumes device check-ins until the panel shuts down.
func (s *DriftService) Run(ctx context.Context, onError func(error)) {
	for {
		select {
		case <-ctx.Done():
			return
		case k := <-s.queue:
			if err := s.Change(ctx, Actor{Workspace: id.WorkspaceID(k.Workspace)}, DriftChange{DeviceID: k.ID, Action: "scheduled"}); err != nil && ctx.Err() == nil {
				onError(err)
			}
		}
	}
}

// Read never dispatches an operation or treats offline resources as removed.
func (s *DriftService) Read(ctx context.Context, a Actor) ([]DriftHost, error) {
	hosts, err := s.Store.DriftHosts(ctx, a, "")
	for n := range hosts {
		h := &hosts[n]
		h.Online = s.Fleet.Online(a.Workspace.String(), h.DeviceID)
		if !h.Online || !h.Allowed || h.Issue == "unavailable" {
			for j := range h.Items {
				h.Items[j].Pending = true
			}
		}
	}
	return hosts, err
}

// Change rereads the device before acting on a submitted revision.
func (s *DriftService) Change(ctx context.Context, a Actor, c DriftChange) error {
	if _, err := id.ParseDevice(c.DeviceID); err != nil {
		return DriftConflict()
	}
	k := devices.Key{Workspace: a.Workspace.String(), ID: c.DeviceID}
	scheduled := c.Action == "scheduled" && a.User.IsZero()
	if _, loaded := s.busy.LoadOrStore(k, true); loaded {
		if scheduled {
			return nil
		}
		return apperr.Conflict("DRIFT_BUSY", "A device check is in progress.")
	}
	defer s.busy.Delete(k)
	hosts, err := s.Store.DriftHosts(ctx, a, c.DeviceID)
	if err != nil {
		return err
	}
	if len(hosts) != 1 {
		return DriftConflict()
	}
	h := &hosts[0]
	if scheduled {
		if !h.Authorized || !h.Allowed || !s.Fleet.Online(k.Workspace, k.ID) {
			return nil
		}
		a.User = h.EnabledBy
	} else if a.User.IsZero() {
		return Denied()
	}
	switch c.Action {
	case "disable":
		h.EnabledBy = ""
		return s.Store.SaveDrift(ctx, a, h, "disable", nil)
	case "enable":
		if !h.Allowed || !s.Fleet.Online(k.Workspace, k.ID) {
			return DriftConflict()
		}

	case "scan", "scheduled":
	default:
		if c.ID == "" || c.Revision <= 0 {
			return DriftConflict()
		}
	}
	if err = s.scan(ctx, a, k, h); err != nil {
		return err
	}
	if h.Issue == "unavailable" {
		if scheduled {
			return nil
		}
		return apperr.Conflict("DRIFT_UNAVAILABLE", "Cannot verify device inventory.")
	}
	if c.Action == "enable" {
		h.EnabledBy = a.User
		for n := range h.Items {
			i := &h.Items[n]
			if i.Policy == "auto" && i.AutoBy != a.User {
				i.Policy, i.AutoBy = "assist", ""
				h.record(i, "policy", a.User, time.Now().UTC())
			}
		}
		return s.Store.SaveDrift(ctx, a, h, "enable", nil)
	}
	if c.Action == "scan" {
		return nil
	}
	for n := range h.Items {
		i := &h.Items[n]
		if scheduled {
			if i.AutoBy == a.User && i.due(time.Now()) {
				if err = s.restore(ctx, a, k, h, i, "auto"); err != nil {
					return err
				}
			}
			continue
		}
		if i.ID != c.ID {
			continue
		}
		if err = i.decide(c); err != nil {
			return err
		}
		if c.Action == "restore" {
			return s.restore(ctx, a, k, h, i, "restore")
		}
		if c.Action == "policy" {
			i.AutoBy = ""
			if i.Policy == "auto" {
				if !h.EnabledBy.IsZero() && h.EnabledBy != a.User {
					return Denied()
				}
				i.AutoBy = a.User
			}
		}
		h.record(i, c.Action, a.User, time.Now().UTC())
		return s.Store.SaveDrift(ctx, a, h, c.Action, i)
	}
	if scheduled {
		return nil
	}
	return DriftConflict()
}

func (s *DriftService) scan(ctx context.Context, a Actor, k devices.Key, h *DriftHost) error {
	var report driftprobe.Report
	h.Issue = "unavailable"
	if h.Allowed && s.Fleet.Online(k.Workspace, k.ID) {
		out, err := s.Fleet.Operate(ctx, k, proto.Frame{Action: "drift", Destination: "scan", RootAccess: true})
		if err == nil && len(out.Data) <= 1<<20 && json.Unmarshal(out.Data, &report) == nil && len(report.Items) <= 1024 {
			sources, e := s.Store.DriftSources(ctx, a, k.ID)
			if e != nil {
				return e
			}
			h.reconcile(report, sources, time.Now().UTC())
		}
	}
	return s.Store.SaveDrift(ctx, a, h, "scan", nil)
}

func (s *DriftService) restore(ctx context.Context, a Actor, k devices.Key, h *DriftHost, i *DriftItem, action string) error {
	raw, err := json.Marshal(i.Reading)
	if err != nil {
		return err
	}
	i.Pending = true
	i.Disposition = ""
	h.record(i, action, a.User, time.Now().UTC())
	if err = s.Store.SaveDrift(ctx, a, h, action, i); err != nil {
		return err
	}
	// A disappearing browser must not lose the outcome of an accepted device operation.
	op, cancel := context.WithTimeout(context.WithoutCancel(ctx), 18*time.Second)
	defer cancel()
	out, dispatch := s.Fleet.Operate(op, k, proto.Frame{Action: "drift", Destination: "restore", RootAccess: true, Data: raw, Content: i.Expected})
	now := time.Now().UTC()
	result := "verified"
	if dispatch != nil || out.Content != i.Expected {
		result = "unconfirmed"
		i.Failures++
		if i.Failures >= 3 {
			i.Policy, i.AutoBy = "assist", ""
		}
	} else {
		i.Pending = false
		i.Reading.Actual, i.Confirmed, i.CheckedAt, i.Failures = i.Expected, i.Expected, now, 0
	}
	h.record(i, result, a.User, now)
	if err = s.Store.SaveDrift(op, a, h, result, nil); err != nil {
		return err
	}
	if result == "unconfirmed" && action == "restore" {
		return apperr.Conflict("DRIFT_UNCONFIRMED", "Check the device before retrying.")
	}
	return nil
}
