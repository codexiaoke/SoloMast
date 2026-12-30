package projects

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// EnvironmentChange distinguishes an omitted field from an intentional clear.
type EnvironmentChange struct {
	ServiceID      string  `json:"serviceId"`
	BaseVersion    int32   `json:"baseVersion"`
	Environment    *string `json:"environment"`
	Service        *string `json:"service"`
	Device         *string `json:"device"`
	URL            *string `json:"url"`
	Port           *int32  `json:"port"`
	Method         *string `json:"method"`
	Repository     *string `json:"repository"`
	Branch         *string `json:"branch"`
	CurrentVersion *string `json:"currentVersion"`
	Commit         *string `json:"commit"`
	ServiceCheck
}

var deploymentCommitPattern = regexp.MustCompile("^[a-fA-F0-9]{7,64}$")
var repositoryName = regexp.MustCompile("^[[:alnum:]_.:/-]+$")

func validEntryURL(raw string) bool {
	if len(raw) > 2048 || strings.ContainsAny(raw, "?#\\ \t\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		return err == nil && n != 0
	}
	return true
}

func validateService(v EnvironmentService) error {
	if v.Environment == "" || v.Service == "" || len(v.Environment) > 120 || len(v.Service) > 180 ||
		len(v.Device) > 255 || len(v.Method) > 160 || len(v.Branch) > 255 || len(v.CurrentVersion) > 160 || v.Port < 0 || v.Port > 65535 {
		return invalidEnvironment("Check the environment, service, device, port and field lengths.")
	}
	if v.URL != "" && !validEntryURL(v.URL) {
		return invalidEnvironment("Use an HTTP(S) address with a valid port and no credentials, query or fragment.")
	}
	if v.Repository != "" && !validEntryURL(v.Repository) && (len(v.Repository) > 300 || !repositoryName.MatchString(v.Repository) || strings.Contains(v.Repository, "://")) {
		return invalidEnvironment("Use a repository name or a credential-free HTTP(S) repository URL.")
	}
	if v.Commit != "" && !deploymentCommitPattern.MatchString(v.Commit) {
		return invalidEnvironment("Expected a Git commit hash.")
	}
	return nil
}

func (v *EnvironmentService) observe(check ServiceCheck, agent string, reset bool, now time.Time) error {
	if check.Health == "" && check.CheckedAt == nil && !reset {
		return nil
	}
	if check.Health == "" || check.Health == "unknown" {
		if check.CheckedAt != nil {
			return invalidEnvironment("Provide a health result with checkedAt.")
		}
		v.ServiceCheck = ServiceCheck{Health: "unknown"}
		v.CheckedBy = ""
		return nil
	}
	if !slices.Contains([]string{"healthy", "degraded", "unavailable"}, check.Health) || check.CheckedAt == nil ||
		check.CheckedAt.IsZero() || check.CheckedAt.After(now.Add(time.Minute)) ||
		(v.CheckedAt != nil && check.CheckedAt.Before(*v.CheckedAt)) || (v.LastAttemptAt != nil && check.CheckedAt.Before(*v.LastAttemptAt)) {
		return invalidEnvironment("Provide a valid, recent observation with its actual checkedAt timestamp.")
	}
	v.ServiceCheck = check
	v.CheckedBy = agent
	return nil
}

func loadService(ctx context.Context, tx Tx, scope ProjectScope, raw string, base int32) (EnvironmentService, error) {
	key, err := id.ParseEnvironmentService(raw)
	if err != nil {
		return EnvironmentService{}, invalidEnvironment("Invalid service ID.")
	}
	v, err := tx.EnvironmentService(ctx, scope, key)
	if err != nil {
		return EnvironmentService{}, err
	}
	if v.Revision != base {
		return EnvironmentService{}, apperr.Conflict("ENVIRONMENT_CONFLICT", "Read the latest service revision before reporting.")
	}
	return v, nil
}

// SaveEnvironment registers or patches observed service metadata without contacting a device.
func (s *Service) SaveEnvironment(ctx context.Context, scope ProjectScope, c EnvironmentChange) (EnvironmentService, error) {
	var saved EnvironmentService
	if c == (EnvironmentChange{ServiceID: c.ServiceID, BaseVersion: c.BaseVersion}) || c.ServiceID == "" && c.BaseVersion != 0 {
		return saved, invalidEnvironment("Provide service fields and the current revision for edits.")
	}
	err := writeProjectRecord(ctx, s, scope, "environment.saved", func(tx Tx, _ Project) (id.EnvironmentServiceID, int32, error) {
		var v EnvironmentService
		var err error
		if c.ServiceID == "" {
			v.ID = id.NewEnvironmentService()
		} else {
			v, err = loadService(ctx, tx, scope, c.ServiceID, c.BaseVersion)
			if err != nil {
				return "", 0, err
			}
		}
		previous := v
		planText(&v.Environment, c.Environment)
		planText(&v.Service, c.Service)
		planText(&v.Device, c.Device)
		planText(&v.URL, c.URL)
		planText(&v.Method, c.Method)
		planText(&v.Repository, c.Repository)
		planText(&v.Branch, c.Branch)
		planText(&v.CurrentVersion, c.CurrentVersion)
		if previous.CurrentVersion != v.CurrentVersion {
			v.Commit = ""
		}
		planText(&v.Commit, c.Commit)
		if c.Port != nil {
			v.Port = *c.Port
		}
		if err = validateService(v); err != nil {
			return "", 0, err
		}
		reset := c.ServiceID == "" || previous.ServiceLocation != v.ServiceLocation || previous.CurrentVersion != v.CurrentVersion || previous.Commit != v.Commit
		if err = v.observe(c.ServiceCheck, scope.AgentName, reset, s.clock.Now()); err != nil {
			return "", 0, err
		}
		v.Revision++
		saved, err = tx.SaveEnvironmentService(ctx, scope, v)
		return saved.ID, saved.Revision, err
	})
	return saved, err
}
