package appstore

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"solomast/internal/devices"
	"solomast/internal/platform/appcompose"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

// Change validates a workspace operation before any external side effect.
func (s *Service) Change(ctx context.Context, a Actor, c Change) (Result, error) {
	switch c.Action {
	case "add", "sync", "template", "import", "forget":
		return s.source(ctx, a, c)
	case "preview", "deploy", "start", "stop", "restart", "remove", "inspect", "history", "lock", "unlock", "reveal":
	default:
		return Result{}, invalid()
	}
	v, err := s.List(ctx, a)
	if err != nil {
		return Result{}, err
	}
	var i Instance
	if c.ID != "" {
		for _, item := range v.Instances {
			if item.ID == c.ID {
				i = item
				break
			}
		}
		if i.ID == "" || i.Generation != c.Generation {
			return Result{}, Conflict()
		}
		switch c.Action {
		case "history":
			history, err := s.Store.History(ctx, a, i.ID)
			return Result{History: history}, err
		case "lock", "unlock", "reveal":
			if err = s.Store.Reserve(ctx, a, c.Action, i); err != nil {
				return Result{}, err
			}
			if c.Action != "reveal" {
				return Result{ID: i.ID}, nil
			}
			secrets, e := s.credentials(a, i)
			if e != nil {
				return Result{}, e
			}
			if secrets[c.Key] == "" {
				return Result{}, invalid()
			}
			return Result{ID: i.ID, Secret: secrets[c.Key]}, nil
		}
	} else {
		if c.Action != "preview" && c.Action != "deploy" || !validName(c.Name) {
			return Result{}, invalid()
		}
		i = Instance{ID: id.NewAppInstance(), Name: c.Name, SourceID: c.SourceID, DeviceID: c.DeviceID, App: c.App}
	}
	var host devices.Host
	for _, h := range v.Devices {
		if h.ID == i.DeviceID {
			host = h
			break
		}
	}
	if !host.Online || host.Snapshot.Paused || !host.Snapshot.Apps || !host.Snapshot.Docker {
		return Result{}, apperr.Conflict("APP_HOST", "Check the device grant and Docker installation.")
	}
	key := devices.Key{Workspace: a.Workspace.String(), ID: i.DeviceID}
	secrets, err := s.credentials(a, i)
	if err != nil {
		return Result{}, err
	}
	var old appcompose.Plan
	if c.ID != "" {
		old, _, err = render(i.Current.Release, i.Current.Compose, i.Current.Params, secrets)
		if err != nil {
			return Result{}, err
		}
	}
	frame := proto.Frame{Action: "application", RootAccess: true, Target: i.ID, Destination: c.Action, Content: old.Content}
	deployment := c.Action == "deploy" || c.Action == "preview"
	if deployment {
		// Restore the recorded template even if the publisher has dropped that version.
		if i.Generation > 0 && i.Current.Release.Version != c.Version {
			history, e := s.Store.History(ctx, a, i.ID)
			if e != nil {
				return Result{}, e
			}
			for _, rev := range history {
				if rev.Release.Version == c.Version {
					v.Sources = append(v.Sources, Source{ID: i.SourceID, Name: i.SourceName, Releases: []Release{rev.Release}})
					break
				}
			}
		}
		if err = selectRelease(&i, c, v.Sources); err != nil {
			return Result{}, err
		}
		r := i.Current.Release
		if host.Snapshot.Available < int64(r.MemoryMB)<<20 || host.Snapshot.Free < int64(r.DiskMB)<<20 {
			return Result{}, apperr.Conflict("APP_RESOURCES", "Insufficient memory or disk space.")
		}
		plan, preview, e := render(r, i.Current.Compose, i.Current.Params, nil)
		if e != nil {
			return Result{}, e
		}
		if slices.ContainsFunc(plan.Images, func(v string) bool { return strings.Contains(v, "SM_REDACTED_") }) {
			return Result{}, invalid()
		}
		if i.Locked && !slices.Equal(plan.Images, old.Images) {
			return Result{}, Conflict()
		}
		if c.ID != "" && i.SourceID == "official" && i.App == "postgresql" && !slices.Equal(plan.Images, old.Images) {
			return Result{}, apperr.Conflict("APP_MIGRATION", "Migrate PostgreSQL to a new instance before switching major versions.")
		}
		proof := planProof(a, c, r, preview)
		if c.Action == "preview" {
			if err := s.checkPorts(ctx, key, old.Ports, plan.Ports); err != nil {
				return Result{}, err
			}
			frame.Content, frame.Destination = plan.Content, "check"
			resp, e := s.Fleet.Operate(ctx, key, frame)
			if e != nil {
				return Result{}, e
			}
			if resp.Content != "ready" {
				return Result{}, apperr.Conflict("APP_COMPOSE", "Docker Compose could not validate this project.")
			}
			return Result{Preview: preview, Proof: proof, Services: plan.Services, Volumes: plan.Volumes, Ports: plan.Ports}, nil
		}
		if proof != c.Proof {
			return Result{}, Conflict()
		}
		for _, p := range r.Parameters {
			if p.Type != "secret" {
				continue
			}
			if c.Params[p.Key] != "" {
				secrets[p.Key] = c.Params[p.Key]
			}
			if secrets[p.Key] == "" {
				secrets[p.Key], err = crypto.RandomToken(24)
				if err != nil {
					return Result{}, err
				}
			}
		}
		actual, _, e := render(r, i.Current.Compose, i.Current.Params, secrets)
		if e != nil {
			return Result{}, e
		}
		raw, e := json.Marshal(secrets)
		if e != nil {
			return Result{}, e
		}
		i.Current.Secrets, err = s.Cipher.Encrypt(string(raw), a.Workspace.String()+":app:"+i.ID)
		if err != nil {
			return Result{}, err
		}
		frame.Content = actual.Content
		if i.Current.Revision > 0 && i.State != "missing" {
			frame.Payload, frame.Revision = old.Content, i.State
		}
	}
	if err = s.Store.Reserve(ctx, a, c.Action, i); err != nil {
		return Result{}, err
	}
	// A disconnected client must not abandon a deployment after reservation.
	operation, cancel := context.WithTimeout(context.WithoutCancel(ctx), 265*time.Second)
	defer cancel()
	resp, dispatchErr := s.Fleet.Operate(operation, key, frame)
	state := resp.Content
	if dispatchErr != nil || !slices.Contains([]string{"running", "stopped", "unknown", "missing", "degraded", "failed", "backup_failed", "removed"}, state) || (state == "removed" && c.Action != "remove") {
		state = "unknown"
	}
	i.State = state
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if err = s.Store.Finish(finish, a, i, deployment && state == "running" && i.Generation > 0); err != nil {
		return Result{}, err
	}
	if dispatchErr != nil {
		return Result{}, dispatchErr
	}
	return Result{ID: i.ID, State: state}, nil
}

func selectRelease(i *Instance, c Change, sources []Source) error {
	r := i.Current.Release
	if i.Locked && r.Version != c.Version {
		return Conflict()
	}
	// A detached instance remains editable even after its catalog has disappeared.
	if r.Version != c.Version || i.Generation == 0 {
		for _, src := range sources {
			if src.ID != i.SourceID || r.Version == c.Version {
				continue
			}
			for _, release := range src.Releases {
				if release.App == i.App && release.Version == c.Version {
					i.SourceName = src.Name
					r = release
					break
				}
			}
		}
	}
	if r.Version == "" || r.Version != c.Version || i.SourceName == "" {
		return Conflict()
	}
	i.Current.Release = r
	i.Current.Compose = c.Compose
	if i.Current.Compose == "" {
		i.Current.Compose = r.Compose
	}
	i.Current.Params = map[string]string{}
	for _, p := range r.Parameters {
		if p.Type == "secret" {
			if i.Generation > 0 && c.Params[p.Key] != "" {
				return invalid()
			}
			if c.Params[p.Key] != "" && (!safeValue.MatchString(c.Params[p.Key]) || len(c.Params[p.Key]) < 8) {
				return invalid()
			}
			continue
		}
		v, ok := c.Params[p.Key]
		if !ok {
			v = p.Default
		}
		i.Current.Params[p.Key] = v
	}
	return nil
}

func planProof(a Actor, c Change, r Release, preview string) string {
	// Exclude low-entropy credentials from the public preview fingerprint.
	data, _ := json.Marshal([]any{a.Workspace, a.User, c.ID, c.DeviceID, c.SourceID, c.Name, c.Generation, r, c.Compose, preview})
	return crypto.HashToken(strings.TrimSpace(string(data)))
}

func (s *Service) checkPorts(ctx context.Context, key devices.Key, old, next []string) error {
	if len(next) == 0 || slices.Equal(old, next) {
		return nil
	}
	rows, err := s.Fleet.Operate(ctx, key, proto.Frame{Action: "ports"})
	if err != nil {
		return err
	}
	// Rebinding a service will release its previous listener, but not a different interface's.
	owned := map[string]bool{}
	for _, v := range old {
		address, port, protocol := publishedPort(v)
		owned[address+":"+port+"/"+protocol] = true
	}
	for _, v := range next {
		_, port, protocol := publishedPort(v)
		if slices.Contains(old, v) {
			continue
		}
		for _, row := range rows.Rows {
			if strings.HasSuffix(row.Name, ":"+port) && strings.EqualFold(row.Value, protocol) && !owned[row.Name+"/"+protocol] {
				return apperr.Conflict("APP_PORT", "The host port is in use.")
			}
		}
	}
	return nil
}

func publishedPort(v string) (address, port, protocol string) {
	binding, protocol, ok := strings.Cut(v, "/")
	if !ok {
		protocol = "tcp"
	}
	parts := strings.Split(binding, ":")
	address = "0.0.0.0"
	if len(parts) == 3 {
		address = parts[0]
	}
	return address, parts[len(parts)-2], protocol
}
