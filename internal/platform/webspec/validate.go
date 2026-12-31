package webspec

import (
	"encoding/json"
	"errors"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"solomast/internal/platform/id"
)

var (
	errInvalid = errors.New("invalid hosting declaration")
	label      = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	file       = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9._-]{0,127}$`)
	safePath   = regexp.MustCompile(`^/[a-zA-Z0-9_./-]*$`)
	tag        = regexp.MustCompile(`^[0-9][0-9a-zA-Z_.-]{0,47}$`)
)

// Hostname validates ASCII names before they appear in gateway directives or DNS queries.
func Hostname(h string) bool {
	if len(h) > 253 || h == "" {
		return false
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.To4() != nil && !strings.Contains(h, ":")
	}
	for p := range strings.SplitSeq(h, ".") {
		if !label.MatchString(p) {
			return false
		}
	}
	return true
}

// Global unicast also includes documentation, shared and reserved IPv4 ranges.
var specialIPv4 = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
}

// PublicHTTPHost filters local names before a panel installer offers public issuance.
func PublicHTTPHost(host string) bool {
	if !Hostname(host) || !acmeHost(host, true) {
		return false
	}
	for _, suffix := range []string{".local", ".lan", ".internal", ".home.arpa", ".test", ".example", ".invalid"} {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}

func acmeHost(host string, httpProof bool) bool {
	name := strings.TrimPrefix(host, "*.")
	if addr, err := netip.ParseAddr(name); err == nil {
		return httpProof && host == name && addr.Is4() && addr.IsGlobalUnicast() && !addr.IsPrivate() &&
			!slices.ContainsFunc(specialIPv4, func(prefix netip.Prefix) bool { return prefix.Contains(addr) })
	}
	return (!httpProof || host == name) && strings.Contains(name, ".") && !strings.HasSuffix(name, ".localhost") &&
		strings.Trim(name, "0123456789.") != ""
}

func validPort(port int) bool { return port > 0 && port <= 65535 }
func socket(s string) bool {
	h, p, e := net.SplitHostPort(s)
	port, err := strconv.Atoi(p)
	if e != nil || err != nil || !validPort(port) || strconv.Itoa(port) != p || !Hostname(h) {
		return false
	}
	if ip := net.ParseIP(h); ip != nil && (ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified()) {
		return false
	}
	return h != "metadata.google.internal" && h != "metadata"
}
func backend(s string) bool {
	u, e := url.Parse(s)
	return e == nil && (u.Scheme == "http" || u.Scheme == "https") && socket(u.Host) && s == u.Scheme+"://"+u.Host
}
func clean(s string) bool {
	return safePath.MatchString(s) && path.Clean(s) == s && !strings.Contains(s, "/.") && len(s) <= 384
}
func sourceDir(s string) bool {
	return clean(s) && (strings.HasPrefix(s, "/srv/solomast/") || strings.HasPrefix(s, "/var/www/"))
}

// Validate is called on both sides of the device boundary.
func (s Spec) Validate() error {
	raw, err := json.Marshal(s)
	if err != nil || len(raw) > 900<<10 || strings.Contains(string(raw), "PRIVATE KEY-----") || strings.TrimSpace(s.Name) == "" || len(s.Name) > 180 || len(s.Note) > 1024 || len(s.Group) > 96 || strings.ContainsAny(s.Name, "\r\n\x00") {
		return errInvalid
	}
	if s.Expires != "" {
		if _, err = time.Parse(time.DateOnly, s.Expires); err != nil {
			return errInvalid
		}
	}
	if s.ProjectID != "" {
		if _, err = id.ParseProject(s.ProjectID); err != nil {
			return errInvalid
		}
	}
	for _, ref := range []string{s.RuntimeID, s.CertificateID, s.ParentID, s.TemplateID, s.AccountID, s.AuthorityID} {
		if ref != "" && !id.ValidHosting(ref) {
			return errInvalid
		}
	}
	if s.Kind == "site" || s.Kind == "gateway" || s.Kind == "runtime" {
		if s.DeviceID != "" {
			if _, err = id.ParseDevice(s.DeviceID); err != nil {
				return errInvalid
			}
		}
	} else if s.DeviceID != "" {
		return errInvalid
	}
	if s.Kind != "certificate" && (s.AccountID != "" || s.AuthorityID != "" || s.Validation != "" || s.ValidationDeviceID != "") {
		return errInvalid
	}
	if s.Kind != "certificate" && s.Kind != "authority" && s.Pem != "" || s.Kind != "template" && s.Kind != "site" && s.Content != "" {
		return errInvalid
	}
	switch s.Kind {
	case "gateway":
		if !slices.Contains([]string{"nginx", "openresty", "caddy"}, s.Engine) || !validPort(s.Port) || !validPort(s.HTTPSPort) || s.Port == s.HTTPSPort {
			return errInvalid
		}
	case "domain":
		if !Hostname(s.Name) || net.ParseIP(s.Name) != nil {
			return errInvalid
		}
	case "template":
		return s.CheckContent()
	case "authority":
		if len(s.Name) > 64 || len(s.Pem) > 65536 || s.Algorithm != "" && s.Algorithm != "ec256" && s.Algorithm != "ec384" {
			return errInvalid
		}
	case "acmeAccount":
		email, err := mail.ParseAddress(s.ACMEEmail)
		if err != nil || email.Address != s.ACMEEmail || !s.ACMETerms || s.Name != s.ACMEEmail || s.Provider != "letsencrypt" || s.Algorithm != "" && s.Algorithm != "ec256" && s.Algorithm != "ec384" {
			return errInvalid
		}
	case "certificate":
		return s.checkCertificate()
	case "runtime":
		if !slices.Contains([]string{"node", "go", "php", "python", "dotnet", "java"}, s.Type) || !slices.Contains([]string{"native", "docker"}, s.Mode) || !validPort(s.Port) || s.Port < 1024 || !sourceDir(s.Directory) || s.Mode == "docker" && !tag.MatchString(s.Version) || len(s.Args) > 24 {
			return errInvalid
		}
		if !file.MatchString(s.Entry) && s.Type != "php" {
			return errInvalid
		}
		for _, arg := range s.Args {
			if len(arg) > 240 || strings.ContainsAny(arg, "\x00\r\n") {
				return errInvalid
			}
		}
	case "site":
		return s.checkSite()
	default:
		return errInvalid
	}
	return nil
}

func (s Spec) checkSite() error {
	if s.UploadLimitMiB < 0 || s.UploadLimitMiB > 2048 {
		return errInvalid
	}
	if !slices.Contains([]string{"", "compatible", "modern"}, s.TLSPolicy) || s.HSTSSubdomains && !s.HSTS || (s.HSTS || s.HTTP3 || s.TLSPolicy != "") && (s.TLS == "" || s.TLS == "off") {
		return errInvalid
	}
	if s.Username != "" && (!s.ForceHTTPS || s.TLS != "certificate" && s.TLS != "auto" && s.TLS != "acme" || s.Type == "redirect") {
		return errInvalid
	}
	if len(s.Backends) > 32 || len(s.Routes) > 48 || s.Timeout < 0 || s.Timeout > 3600 || s.RateLimit < 0 || s.RateLimit > 100000 || s.Username != "" && !file.MatchString(s.Username) {
		return errInvalid
	}
	for cidr := range strings.FieldsSeq(s.Allow) {
		if _, _, e := net.ParseCIDR(cidr); e != nil && net.ParseIP(cidr) == nil {
			return errInvalid
		}
	}
	if s.Origin != "" && s.Origin != "*" {
		u, e := url.Parse(s.Origin)
		if e != nil || u.Scheme != "https" && u.Scheme != "http" || !Hostname(u.Host) && !socket(u.Host) || s.Origin != u.Scheme+"://"+u.Host {
			return errInvalid
		}
	}
	if s.Type == "tcp" || s.Type == "udp" {
		if !validPort(s.Port) || len(s.Backends) == 0 || len(s.Routes) > 0 || s.TLS != "" && s.TLS != "off" || s.Username != "" || s.Allow != "" {
			return errInvalid
		}
		for _, v := range s.Backends {
			if !socket(v) {
				return errInvalid
			}
		}
		return nil
	}
	if len(s.Hosts) == 0 || len(s.Hosts) > 48 || !slices.Contains([]string{"", "off", "auto", "certificate", "acme"}, s.TLS) || s.TLS == "certificate" && s.CertificateID == "" {
		return errInvalid
	}
	if s.TLS == "acme" {
		address, err := mail.ParseAddress(s.ACMEEmail)
		if err != nil || address.Address != s.ACMEEmail || !s.ACMETerms || len(s.ACMEEmail) > 254 {
			return errInvalid
		}
	}
	names := map[string]bool{}
	for _, h := range s.Hosts {
		if !Hostname(h) || names[h] || s.TLS == "acme" && !acmeHost(h, true) {
			return errInvalid
		}
		names[h] = true
	}
	paths := map[string]bool{}
	for _, r := range s.Routes {
		if !clean(r.Path) || r.Path == "/" || paths[r.Path] || !backend(r.Target) {
			return errInvalid
		}
		paths[r.Path] = true
	}
	for _, b := range s.Backends {
		if !backend(b) || !strings.HasPrefix(b, "http://") {
			return errInvalid
		}
	}
	switch s.Type {
	case "static":
		if s.Directory != "" {
			if !sourceDir(s.Directory) || s.Content != "" {
				return errInvalid
			}
		} else if err := s.CheckContent(); err != nil {
			return err
		}
	case "child":
		if s.ParentID == "" || !clean("/"+s.Directory) || s.Directory == "" {
			return errInvalid
		}
	case "proxy", "project", "app", "runtime", "tunnel":
		if !backend(s.Target) || s.Type == "app" && s.AppID == "" || s.Type == "runtime" && s.RuntimeID == "" || s.Type == "project" && s.ProjectID == "" || len(s.Backends) > 0 && !strings.HasPrefix(s.Target, "http://") {
			return errInvalid
		}
	case "redirect":
		u, e := url.Parse(s.Target)
		if e != nil || u.Scheme != "https" && u.Scheme != "http" || !Hostname(u.Host) && !socket(u.Host) || !safePath.MatchString(u.Path+"/") || s.Target != u.Scheme+"://"+u.Host+u.Path {
			return errInvalid
		}
	default:
		return errInvalid
	}
	if s.Index != "" && !file.MatchString(s.Index) {
		return errInvalid
	}
	return nil
}

func (s Spec) checkCertificate() error {
	if !slices.Contains([]string{"upload", "self", "acme", "ca"}, s.Type) || len(s.Pem) > 64<<10 || len(s.Hosts) > 64 || len(s.Hosts) == 0 && s.Type != "upload" || (s.Type == "ca") != (s.AuthorityID != "") || s.Type != "acme" && s.AccountID != "" {
		return errInvalid
	}
	if s.Type != "upload" && s.Algorithm != "" && s.Algorithm != "ec256" && s.Algorithm != "ec384" {
		return errInvalid
	}
	for i, h := range s.Hosts {
		plain := strings.TrimPrefix(h, "*.")
		if !Hostname(plain) || slices.Contains(s.Hosts[:i], h) || s.Type == "acme" && !acmeHost(h, s.Validation == "http") {
			return errInvalid
		}
	}
	if s.Validation != "http" && s.ValidationDeviceID != "" || s.Validation != "dns" && (s.ConnectionID != "" || s.DNSZone != "" || s.ConnectionRevision != 0) {
		return errInvalid
	}
	if s.Type != "acme" {
		if s.Validation != "" || s.AutoRenew {
			return errInvalid
		}
		return nil
	}
	// A managed order has no separate account record to attest to acceptance.
	if s.AccountID == "" && (!s.ACMETerms || s.ACMEEmail != "") {
		return errInvalid
	}
	switch s.Validation {
	case "http":
		if _, err := id.ParseDevice(s.ValidationDeviceID); err != nil || len(s.Hosts) > 48 {
			return errInvalid
		}
	case "manual":
		if s.AutoRenew {
			return errInvalid
		}
	case "dns":
		if s.ConnectionID == "" || s.ConnectionRevision < 1 || !Hostname(s.DNSZone) || !strings.Contains(s.DNSZone, ".") || net.ParseIP(s.DNSZone) != nil {
			return errInvalid
		}
		for _, h := range s.Hosts {
			if h != s.DNSZone && !strings.HasSuffix(h, "."+s.DNSZone) {
				return errInvalid
			}
		}
	default:
		return errInvalid
	}
	return nil
}
