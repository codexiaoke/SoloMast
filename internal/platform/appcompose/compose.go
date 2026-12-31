// Package appcompose limits deployment input to a portable subset of Compose.
package appcompose

import (
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

var (
	name        = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	image       = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/-]{0,192}(:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}|@sha256:[a-f0-9]{64})$`)
	port        = regexp.MustCompile(`^(?:(127\.0\.0\.1|0\.0\.0\.0):)?([1-9][0-9]{0,4}):([1-9][0-9]{0,4})(?:/(tcp|udp))?$`)
	mount       = regexp.MustCompile(`^([a-z0-9][a-z0-9_-]{0,62}):(/[a-zA-Z0-9_./-]+)(?::ro)?$`)
	key         = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
	cpuLimit    = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})(\.[0-9]{1,3})?$`)
	memoryLimit = regexp.MustCompile(`(?i)^([1-9][0-9]{0,6})([mg])b?$`)
	errInvalid  = errors.New("invalid or unsupported Compose configuration")
)

type service struct {
	ContainerName string      `yaml:"container_name" json:"container_name,omitempty"`
	CPUs          string      `yaml:"cpus" json:"cpus,omitempty"`
	Memory        string      `yaml:"mem_limit" json:"mem_limit,omitempty"`
	Image         string      `yaml:"image" json:"image"`
	Restart       string      `yaml:"restart" json:"restart,omitempty"`
	Ports         []string    `yaml:"ports" json:"ports,omitempty"`
	Volumes       []string    `yaml:"volumes" json:"volumes,omitempty"`
	Environment   environment `yaml:"environment" json:"environment,omitempty"`
	Command       any         `yaml:"command" json:"command,omitempty"`
	Needs         []string    `yaml:"depends_on" json:"depends_on,omitempty"`
	Health        *health     `yaml:"healthcheck" json:"healthcheck,omitempty"`
}

func (s service) validLimits() bool {
	if s.CPUs != "" {
		n, err := strconv.ParseFloat(s.CPUs, 64)
		if err != nil || !cpuLimit.MatchString(s.CPUs) || n < 0.01 || n > 1024 {
			return false
		}
	}
	if s.Memory == "" {
		return true
	}
	m := memoryLimit.FindStringSubmatch(s.Memory)
	if m == nil {
		return false
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	if strings.EqualFold(m[2], "g") {
		n *= 1024
	}
	return n >= 6 && n <= 1<<20
}

type environment map[string]string

// UnmarshalYAML rejects bare keys so no environment is inherited from the helper.
func (e *environment) UnmarshalYAML(node *yaml.Node) error {
	values := map[string]string{}
	switch node.Kind {
	case yaml.DocumentNode, yaml.ScalarNode, yaml.AliasNode:
		return errInvalid
	case yaml.MappingNode:
		for _, n := range node.Content {
			if n.Tag == "!!null" {
				return errInvalid
			}
		}
		if node.Decode(&values) != nil {
			return errInvalid
		}
	case yaml.SequenceNode:
		for _, n := range node.Content {
			k, v, ok := strings.Cut(n.Value, "=")
			if _, dup := values[k]; dup || !ok || n.Tag != "!!str" {
				return errInvalid
			}
			values[k] = v
		}
	default:
		return errInvalid
	}
	*e = values
	return nil
}

type health struct {
	Test     []string `yaml:"test" json:"test"`
	Interval string   `yaml:"interval" json:"interval,omitempty"`
	Timeout  string   `yaml:"timeout" json:"timeout,omitempty"`
	Retries  int      `yaml:"retries" json:"retries,omitempty"`
}

type project struct {
	Version  string              `yaml:"version" json:"-"`
	Services map[string]service  `yaml:"services" json:"services"`
	Volumes  map[string]struct{} `yaml:"volumes" json:"volumes,omitempty"`
}

// Plan contains only normalized Compose input and display-safe resource names.
type Plan struct {
	Restart                          map[string]string
	Content                          string
	Services, Ports, Volumes, Images []string
}

// Inspect rebuilds a document from known fields so Docker never parses arbitrary YAML.
func Inspect(raw string) (Plan, error) {
	plan := Plan{Restart: map[string]string{}, Services: []string{}, Volumes: []string{}, Ports: []string{}}
	if len(raw) > 128<<10 || strings.ContainsAny(raw, "$\x00") {
		return plan, errInvalid
	}
	var p project
	d := yaml.NewDecoder(strings.NewReader(raw))
	d.KnownFields(true)
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF || len(p.Services) < 1 || len(p.Services) > 24 || len(p.Volumes) > 48 {
		return plan, errInvalid
	}
	for v := range p.Volumes {
		if !name.MatchString(v) {
			return plan, errInvalid
		}
		plan.Volumes = append(plan.Volumes, v)
	}
	seen := map[string]bool{}
	containers := map[string]bool{}
	for n, s := range p.Services {
		if !s.validLimits() {
			return plan, errInvalid
		}
		if c := s.ContainerName; c != "" {
			if !name.MatchString(c) || containers[c] {
				return plan, errInvalid
			}
			containers[c] = true
		}
		if !name.MatchString(n) || !image.MatchString(s.Image) || !slices.Contains([]string{"", "always", "no", "unless-stopped", "on-failure"}, s.Restart) {
			return plan, errInvalid
		}
		plan.Restart[n] = s.Restart
		if s.Restart == "" {
			plan.Restart[n] = "no"
		}
		switch command := s.Command.(type) {
		case nil, string:
		case []any:
			for _, arg := range command {
				if _, ok := arg.(string); !ok {
					return plan, errInvalid
				}
			}
		default:
			return plan, errInvalid
		}
		plan.Services = append(plan.Services, n)
		plan.Images = append(plan.Images, n+"="+s.Image)
		for k := range s.Environment {
			if !key.MatchString(k) {
				return plan, errInvalid
			}
		}
		for _, v := range s.Volumes {
			m := mount.FindStringSubmatch(v)
			if m == nil || strings.Contains(v, "..") {
				return plan, errInvalid
			}
			if _, ok := p.Volumes[m[1]]; !ok {
				return plan, errInvalid
			}
		}
		for _, v := range s.Ports {
			m := port.FindStringSubmatch(v)
			if m == nil || !validPort(m[2]) || !validPort(m[3]) || seen[m[2]+strings.TrimSuffix(m[4], "tcp")] {
				return plan, errInvalid
			}
			seen[m[2]+strings.TrimSuffix(m[4], "tcp")] = true
			plan.Ports = append(plan.Ports, v)
		}
		if s.Health != nil && (len(s.Health.Test) < 2 || s.Health.Test[0] != "CMD") {
			return plan, errInvalid
		}
	}
	visited := map[string]bool{}
	var acyclic func(string) bool
	acyclic = func(node string) bool {
		if done, ok := visited[node]; ok {
			return done
		}
		visited[node] = false
		s, ok := p.Services[node]
		if !ok {
			return false
		}
		for _, dep := range s.Needs {
			if !acyclic(dep) {
				return false
			}
		}
		visited[node] = true
		return true
	}
	for n := range p.Services {
		if !acyclic(n) {
			return plan, errInvalid
		}
	}
	slices.Sort(plan.Services)
	slices.Sort(plan.Ports)
	slices.Sort(plan.Volumes)
	slices.Sort(plan.Images)
	content, err := json.Marshal(p)
	if err != nil || len(content) > 128<<10 || strings.ContainsAny(string(content), "$") {
		return plan, errInvalid
	}
	plan.Content = string(content)
	return plan, nil
}

func validPort(s string) bool { n, err := strconv.ParseUint(s, 10, 16); return err == nil && n > 0 }
