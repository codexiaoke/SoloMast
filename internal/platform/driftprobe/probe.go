// Package driftprobe defines the bounded, secret-free inventory shared with devices.
package driftprobe

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"solomast/internal/platform/id"
)

// Reading is one fixed field. Key is the immutable Docker ID or a relative configuration name.
type Reading struct {
	Kind, Key, Name, Actual, Ports string
	Owner, Service                 string
}

// Report keeps partial reads distinct from confirmed resource removal.
type Report struct {
	Items   []Reading
	Partial bool
}

var (
	digest     = regexp.MustCompile(`^[a-f0-9]{64}$`)
	restart    = regexp.MustCompile(`^(no|always|unless-stopped|on-failure(:[1-9][0-9]{0,8})?)$`)
	dockerName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,254}$`)
	app        = regexp.MustCompile(`^app_[0-7][0-9a-hjkmnp-tv-z]{25}$`)
	service    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	file       = regexp.MustCompile(`^[a-zA-Z0-9_@*][a-zA-Z0-9_.@*+-]{0,254}$`)
)

// Digest fingerprints rendered bytes without transporting the configuration.
func Digest(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Policy accepts only single Docker restart settings, never CLI arguments.
func Policy(v string) bool { return restart.MatchString(v) }

// ContainerID rejects short prefixes, names and flags.
func ContainerID(key string) bool { return digest.MatchString(key) }

// Valid bounds both the device output and persisted inventory.
func (r Reading) Valid() bool {
	if r.Ports != "" && ((r.Kind != "site" && r.Kind != "nginx") || !validPorts(r.Ports)) {
		return false
	}
	if r.Kind == "docker" {
		return ContainerID(r.Key) && Policy(r.Actual) && dockerName.MatchString(r.Name) &&
			(r.Owner == "" && r.Service == "" || app.MatchString(r.Owner) && service.MatchString(r.Service) ||
				id.ValidHosting(r.Owner) && r.Service == "" && r.Name == "solomast-"+r.Owner)
	}
	if r.Name != r.Key || !digest.MatchString(r.Actual) || r.Service != "" {
		return false
	}
	if r.Kind == "site" {
		return id.ValidHosting(r.Key) && r.Owner == r.Key
	}
	if r.Owner != "" {
		return false
	}
	switch r.Kind {
	case "nginx":
		dir, n, _ := strings.Cut(r.Key, "/")
		return (dir == "conf.d" && strings.HasSuffix(n, ".conf") || dir == "sites-enabled") && file.MatchString(n)
	case "systemd":
		return file.MatchString(r.Key) && strings.HasSuffix(r.Key, ".service") && !strings.HasPrefix(r.Key, "solomast-")
	case "cron":
		return file.MatchString(r.Key)
	}
	return false
}

var listen = regexp.MustCompile(`(?:^|[{])\s*listen\s+(?:(?:[0-9.]+|\[[0-9a-fA-F:]+\]|\*):)?([1-9][0-9]{0,4})(?:\s|$)`)

// ListenPorts extracts numeric hints from literal Nginx directives, never the process state.
// Omit the hints when ambiguous or excessive; the full content digest still detects edits.
func ListenPorts(data []byte) string {
	text := string(data)
	if !strings.Contains(text, "listen") {
		return ""
	}
	var ports []int
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		if strings.ContainsAny(line, "'\"") {
			continue
		}
		for directive := range strings.SplitSeq(line, ";") {
			m := listen.FindStringSubmatch(directive)
			if m == nil {
				continue
			}
			n, err := strconv.ParseUint(m[1], 10, 16)
			if err == nil && !slices.Contains(ports, int(n)) {
				ports = append(ports, int(n))
				if len(ports) > 32 {
					return ""
				}
			}
		}
	}
	slices.Sort(ports)
	values := make([]string, 0, len(ports))
	for _, n := range ports {
		values = append(values, strconv.Itoa(n))
	}
	return strings.Join(values, ",")
}

func validPorts(s string) bool {
	if len(s) > 191 {
		return false
	}
	last := 0
	for p := range strings.SplitSeq(s, ",") {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil || int(n) <= last || p != strconv.Itoa(int(n)) {
			return false
		}
		last = int(n)
	}
	return true
}
