// Package appstore owns application catalogs and device-scoped deployments.
package appstore

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"solomast/internal/platform/appcompose"
	"solomast/internal/platform/apperr"
)

//go:embed catalog/index.json
var bundled []byte

// Parameter describes a form field without carrying a runtime secret.
type Parameter struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Default  string   `json:"default"`
	Advanced bool     `json:"advanced"`
	Options  []string `json:"options"`
}

// Release is self-contained so removing a catalog never invalidates a deployment.
type Release struct {
	App         string      `json:"app"`
	Name        string      `json:"name"`
	Category    string      `json:"category"`
	Description string      `json:"description"`
	Version     string      `json:"version"`
	Notes       string      `json:"notes"`
	Website     string      `json:"website"`
	MemoryMB    int         `json:"memoryMB"`
	DiskMB      int         `json:"diskMB"`
	Parameters  []Parameter `json:"parameters"`
	Compose     string      `json:"compose"`
}

// Source keeps the encrypted fetch credential outside the public catalog.
type Source struct {
	ID, Name, Kind, URL, Credential, UpdatedAt string
	Revision                                   int
	Releases                                   []Release
}

var (
	slug          = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	placeholder   = regexp.MustCompile(`\$\{([a-zA-Z_][a-zA-Z0-9_]*)(?::-([a-zA-Z0-9_./-]+))?\}`)
	sensitive     = regexp.MustCompile(`(?i)(PASSWORD|PASSWD|SECRET|TOKEN|API_KEY|PRIVATE_KEY|ACCESS_KEY|AUTH_KEY|^PASS$)`)
	literal       = regexp.MustCompile(`(?i)(?:password|passwd|secret|token|api_key|private_key|access_key|requirepass)["']?\s*[:=, ]+\s*["']?[^$"'\s]`)
	urlCredential = regexp.MustCompile(`://[^/\s:@]+:[^@$\s]+@`)
	redactedValue = regexp.MustCompile(`SM_REDACTED_[a-zA-Z0-9_]+`)
	safeValue     = regexp.MustCompile(`^[A-Za-z0-9_./@+-]{1,160}$`)
)

func invalid() error {
	return apperr.InvalidArgument("APP_TEMPLATE_INVALID", "Check the template fields, parameters and supported Compose syntax.")
}

// Conflict prevents stale plans and interleaved device operations.
func Conflict() error {
	return apperr.Conflict("APP_CHANGED", "Refresh the instance or source and preview the change again.")
}

func official() (Source, error) {
	releases, err := readCatalog(bundled)
	return Source{ID: "official", Kind: "official", Name: "SoloMast", Releases: releases, Revision: 1}, err
}

func readCatalog(data []byte) ([]Release, error) {
	var index struct {
		Releases []Release `json:"releases"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if len(data) > 1<<20 || d.Decode(&index) != nil || d.Decode(new(any)) != io.EOF || len(index.Releases) == 0 || len(index.Releases) > 300 {
		return nil, invalid()
	}
	seen := map[[2]string]bool{}
	for i := range index.Releases {
		r := &index.Releases[i]
		k := [2]string{r.App, r.Version}
		if seen[k] || !slug.MatchString(r.App) || !validName(r.Name) || !validName(r.Version) || len(r.Category) > 60 || len(r.Notes) > 4000 || len(r.Description) > 2048 || r.MemoryMB < 0 || r.DiskMB < 0 || r.MemoryMB > 1<<24 || r.DiskMB > 1<<26 {
			return nil, invalid()
		}
		seen[k] = true
		if r.Website != "" {
			u, err := url.Parse(r.Website)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
				return nil, invalid()
			}
		}
		if r.Category == "" {
			r.Category = "自定义"
		}
		if err := r.prepare(); err != nil {
			return nil, err
		}
	}
	return index.Releases, nil
}

func validName(n string) bool {
	return len(n) > 0 && len(n) <= 100 && n == strings.TrimSpace(n) && !strings.ContainsAny(n, "\r\n\x00")
}

func (r *Release) prepare() error {
	defs := map[string]Parameter{}
	for _, p := range r.Parameters {
		if p.Key == "" || defs[p.Key].Key != "" || !slices.Contains([]string{"port", "secret", "text", "select", "boolean", "memory"}, p.Type) {
			return invalid()
		}
		defs[p.Key] = p
	}
	r.Parameters = []Parameter{}
	seen := map[string]bool{}
	for _, m := range placeholder.FindAllStringSubmatch(r.Compose, -1) {
		k := m[1]
		if seen[k] {
			continue
		}
		seen[k] = true
		p := defs[k]
		if p.Key == "" {
			p.Key, p.Type = k, "text"
			switch {
			case sensitive.MatchString(k):
				p.Type = "secret"
			case strings.HasSuffix(strings.ToUpper(k), "PORT"):
				p.Type = "port"
			}
		}
		if p.Label == "" {
			p.Label = k
		}
		if p.Options == nil {
			p.Options = []string{}
		}
		if p.Default == "" {
			p.Default = m[2]
		}
		if sensitive.MatchString(k) && p.Type != "secret" || p.Type == "secret" && (p.Default != "" || len(p.Options) > 0) {
			return invalid()
		}
		r.Parameters = append(r.Parameters, p)
		delete(defs, k)
	}
	if len(defs) > 0 || len(r.Parameters) > 48 {
		return invalid()
	}
	// Required fields with no default are supplied on the installation form.
	sample := map[string]string{}
	port := 8000
	for _, p := range r.Parameters {
		if p.Default != "" || p.Type == "secret" {
			continue
		}
		switch p.Type {
		case "port":
			port++
			sample[p.Key] = strconv.Itoa(port)
		case "text", "memory":
			sample[p.Key] = "example"
		}
	}
	_, _, err := render(*r, r.Compose, sample, nil)
	return err
}

func render(r Release, raw string, params, secrets map[string]string) (appcompose.Plan, string, error) {
	var empty appcompose.Plan
	if len(raw) > 64<<10 || strings.Contains(raw, "SM_REDACTED_") || literal.MatchString(raw) || strings.Contains(raw, "PRIVATE KEY-----") {
		return empty, "", invalid()
	}
	values := map[string]string{}
	private := map[string]bool{}
	for _, p := range r.Parameters {
		v, ok := params[p.Key]
		if !ok {
			v = p.Default
		}
		switch p.Type {
		case "secret":
			private[p.Key] = true
			v = "SM_REDACTED_" + p.Key
			if secrets != nil {
				v = secrets[p.Key]
			}
		case "port":
			n, err := strconv.ParseUint(v, 10, 16)
			if err != nil || n == 0 {
				return empty, "", invalid()
			}
		case "boolean":
			if v != "true" && v != "false" {
				return empty, "", invalid()
			}
		case "select":
			if !slices.Contains(p.Options, v) {
				return empty, "", invalid()
			}
		}
		if !safeValue.MatchString(v) || strings.Contains(v, "SM_REDACTED_") && p.Type != "secret" {
			return empty, "", invalid()
		}
		values[p.Key] = v
	}
	for k := range params {
		if _, ok := values[k]; !ok {
			return empty, "", invalid()
		}
	}
	rendered := placeholder.ReplaceAllStringFunc(raw, func(m string) string {
		match := placeholder.FindStringSubmatch(m)
		if private[match[1]] && match[2] != "" {
			return m
		}
		if v, ok := values[match[1]]; ok {
			return v
		}
		return m
	})
	plan, err := appcompose.Inspect(rendered)
	if err != nil {
		return empty, "", invalid()
	}
	// Check resolved fields as well as YAML so a renamed public parameter cannot carry a password.
	if secrets == nil {
		masked := redactedValue.ReplaceAllLiteralString(plan.Content, "$")
		if literal.MatchString(masked) || urlCredential.MatchString(masked) {
			return empty, "", invalid()
		}
	}
	return plan, rendered, nil
}

// BuildIndex validates the complete publication using the same limits as a remote sync.
func BuildIndex(releases []Release) ([]byte, error) {
	data, err := json.Marshal(map[string][]Release{"releases": releases})
	if err != nil {
		return nil, err
	}
	normalized, err := readCatalog(data)
	if err != nil {
		return nil, err
	}
	data, err = json.Marshal(map[string][]Release{"releases": normalized})
	if len(data) > 1<<20 {
		return nil, invalid()
	}
	return data, err
}

// RestartPolicies projects the confirmed template without requesting application credentials.
func (r Revision) RestartPolicies() map[string]string {
	plan, _, err := render(r.Release, r.Compose, r.Params, nil)
	if err != nil {
		return nil
	}
	return plan.Restart
}
