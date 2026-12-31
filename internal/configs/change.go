package configs

import (
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/magiconair/properties"
	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"

	"solomast/internal/platform/apperr"
)

var (
	filename    = regexp.MustCompile(`^\.?[A-Za-z0-9_][A-Za-z0-9_.-]{0,119}$`)
	variable    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,119}$`)
	sensitive   = regexp.MustCompile(`(?i)(password|passwd|secret|token|private[._-]?key|access[._-]?key|api[._-]?key|credential)`)
	placeholder = regexp.MustCompile(`^\$\{(secret|connection)\.[A-Za-z0-9_.-]{1,128}\}$`)
	literal     = regexp.MustCompile(`(?i)-----BEGIN [A-Z ]*PRIVATE KEY-----|://[^/\s:]+:[^/\s]+@|sm_(agt|cfg)_[a-z0-9_-]{15,}`)
)

func unsafeValue(key string, value any, depth int) bool {
	if depth > 64 {
		return true
	}
	switch v := value.(type) {
	case map[string]any:
		for k, child := range v {
			if unsafeValue(k, child, depth+1) {
				return true
			}
		}
	case map[any]any:
		return true
	case []any:
		for _, child := range v {
			if unsafeValue(key, child, depth+1) {
				return true
			}
		}
	case string:
		return literal.MatchString(v) || sensitive.MatchString(key) && v != "" && !placeholder.MatchString(strings.TrimSpace(v))
	default:
		return v != nil && sensitive.MatchString(key)
	}
	return false
}

func validatePolicy(e Entry) bool {
	switch e.Name {
	case "runtime.pollSeconds", "runtime.tokenDays":
		n, err := strconv.Atoi(e.Content)
		return e.Removed || err == nil && ((e.Name == "runtime.pollSeconds" && n >= 5 && n <= 3600) || (e.Name == "runtime.tokenDays" && n >= 1 && n <= 365))
	case "agents.directWrites":
		return e.ServiceID != "" && development(e.Environment) && (e.Removed || e.Content == "true" || e.Content == "false")
	}
	return false
}

func validate(e Entry) error {
	if !filename.MatchString(e.Name) || strings.HasSuffix(e.Name, ".") || len(e.Content) > 65536 || strings.ContainsRune(e.Content, 0) || e.Removed && e.Content != "" {
		return Invalid()
	}
	if e.Format == "policy" {
		if !validatePolicy(e) {
			return Invalid()
		}
		return nil
	}
	if e.ProjectID == "" || e.Name == "runtime.pollSeconds" || e.Name == "runtime.tokenDays" || e.Name == "agents.directWrites" {
		return Invalid()
	}
	if e.Removed {
		return nil
	}
	var root any
	data := []byte(e.Content)
	switch e.Format {
	case "variable":
		if !variable.MatchString(e.Name) || strings.HasPrefix(e.Name, "SOLOMAST_") {
			return Invalid()
		}
		root = map[string]any{e.Name: e.Content}
	case "env":
		fields := map[string]any{}
		for line := range strings.SplitSeq(e.Content, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			key, v, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
			key = strings.TrimSpace(key)
			if !ok || !variable.MatchString(key) {
				return Invalid()
			}
			if _, exists := fields[key]; exists {
				return Invalid()
			}
			fields[key] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
		root = fields
	case "yaml":
		d := yaml.NewDecoder(strings.NewReader(e.Content))
		if d.Decode(&root) != nil || d.Decode(new(any)) != io.EOF {
			return Invalid()
		}
	case "json":
		if json.Unmarshal(data, &root) != nil {
			return Invalid()
		}
	case "toml":
		var table map[string]any
		if toml.Unmarshal(data, &table) != nil {
			return Invalid()
		}
		root = table
	case "properties":
		p, err := (&properties.Loader{DisableExpansion: true}).LoadBytes(data)
		if err != nil {
			return Invalid()
		}
		fields := map[string]any{}
		for _, k := range p.Keys() {
			fields[k] = p.GetString(k, "")
		}
		root = fields
	default:
		return Invalid()
	}
	if literal.MatchString(e.Content) || unsafeValue("", root, 0) {
		return apperr.InvalidArgument("CONFIG_SECRET", "Replace sensitive values with secret or connection references.")
	}
	return nil
}

// Plan checks both the base revision and the effective impact, including
// inherited values that could change between preview and publication.
func Plan(a Actor, c Change, index Index) (Preview, error) {
	e := c.Entry
	out := Preview{Impacts: []Impact{}, State: "preview", Approval: !a.Agent.IsZero()}
	if !a.Agent.IsZero() && (e.ProjectID == "" || e.Format == "policy" || c.ReviewID != "") {
		return out, Denied()
	}
	if err := validate(e); err != nil {
		return out, err
	}
	if e.ServiceID != "" && e.Environment == "" {
		return out, Invalid()
	}
	next := make([]Revision, 0, len(index.Entries)+1)
	base := Revision{}
	total := len(e.Content)
	active := 0
	for _, r := range index.Entries {
		if e.SameKey(r.Entry) {
			base = r
			continue
		}
		if r.Entry.ProjectID == e.ProjectID && !r.Entry.Removed {
			active++
			total += len(r.Entry.Content)
		}
		next = append(next, r)
	}
	if base.Revision != c.BaseRevision {
		return out, Conflict()
	}
	if (e.Removed && (base.Revision == 0 || base.Entry.Removed || base.Entry.Format != e.Format)) || base.Entry == e {
		return out, Invalid()
	}
	if !e.Removed && (total > 1<<20 || active >= 512) {
		return out, apperr.InvalidArgument("CONFIG_LIMIT", "Project configuration limit reached.")
	}
	next = append(next, Revision{Entry: e})
	var affected []Target
	for _, t := range index.Targets {
		if !e.applies(t) {
			continue
		}
		before, _ := Resolve(t, index.Entries)
		after, _ := Resolve(t, next)
		if e.ServiceID != "" && before.DirectWrites {
			out.Approval = false
		}
		label := t.Service
		if e.ProjectID == "" {
			label = t.ProjectName + " / " + label
		}
		out.Impacts = append(out.Impacts, Impact{t.ID, t.Environment, label, before != after})
		affected = append(affected, before, after)
	}
	if e.Environment != "" && len(affected) == 0 {
		return out, Invalid()
	}
	out.Preview = digest([]any{a.Workspace, a.User, a.Agent, e, base.ID, c.ReviewID, out.Approval, out.Impacts, affected})
	if c.Action != "preview" && c.Preview != out.Preview {
		return out, Conflict()
	}
	return out, nil
}
