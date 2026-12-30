package delivery

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// RemoteLocator preserves the transport path, including any literal .git suffix.
// Absolute distinguishes server-root paths from home-relative SCP paths.
type RemoteLocator struct {
	Scheme, User, Host, Path string
	Port                     int
	Absolute                 bool
}

var (
	errRemoteAddress = errors.New("invalid Git remote address")
	sshUser          = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,63}$")
	remotePath       = regexp.MustCompile(`^[\pL\pM\pN._+@/-]+$`)
	dnsLabel         = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
	numericHost      = regexp.MustCompile(`^(0x[0-9a-f]+|[0-9]+)(\.(0x[0-9a-f]+|[0-9]+))*$`)
)

func remoteHost(raw string) (string, error) {
	host := strings.ToLower(raw)
	if addr, err := netip.ParseAddr(host); err == nil && addr.Zone() == "" {
		return addr.String(), nil
	}
	// Some transports accept abbreviated, octal or hexadecimal IPv4 literals.
	if len(host) > 253 || numericHost.MatchString(host) {
		return "", errRemoteAddress
	}
	for label := range strings.SplitSeq(host, ".") {
		if !dnsLabel.MatchString(label) {
			return "", errRemoteAddress
		}
	}
	return host, nil
}

// ParseRemoteLocator accepts only unambiguous Git transports without inline secrets.
func ParseRemoteLocator(raw string) (RemoteLocator, error) {
	var loc RemoteLocator
	if len(raw) == 0 || len(raw) > 4096 || raw[0] == '-' || strings.ContainsAny(raw, "?#\\") ||
		strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return loc, errRemoteAddress
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || strings.HasSuffix(u.Host, ":") || !strings.HasPrefix(u.Path, "/") ||
			strings.HasPrefix(u.Host, "[") != strings.Contains(u.Hostname(), ":") ||
			(u.Scheme != "https" && u.Scheme != "ssh") || strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") {
			return loc, errRemoteAddress
		}
		loc.Scheme, loc.Host, loc.Path, loc.Absolute = u.Scheme, u.Hostname(), u.Path[1:], true
		// A token alone is also valid HTTPS userinfo, so reject all userinfo there.
		if u.User != nil {
			if _, password := u.User.Password(); password || u.Scheme != "ssh" || !sshUser.MatchString(u.User.Username()) {
				return RemoteLocator{}, errRemoteAddress
			}
			loc.User = u.User.Username()
		}
		loc.Port = 443
		if loc.Scheme == "ssh" {
			loc.Port = 22
		}
		if port := u.Port(); port != "" {
			loc.Port, err = strconv.Atoi(port)
			if err != nil || loc.Port < 1 || loc.Port > 65535 {
				return RemoteLocator{}, errRemoteAddress
			}
		}
	} else {
		user, rest, ok := strings.Cut(raw, "@")
		if !ok || !sshUser.MatchString(user) {
			return loc, errRemoteAddress
		}
		host, path, ok := strings.Cut(rest, ":")
		if strings.HasPrefix(rest, "[") {
			host, path, ok = strings.Cut(rest[1:], "]:")
			ok = ok && strings.Contains(host, ":")
		}
		if !ok {
			return loc, errRemoteAddress
		}
		loc.Scheme, loc.User, loc.Host, loc.Port = "ssh", user, host, 22
		loc.Path, loc.Absolute = strings.CutPrefix(path, "/")
	}
	host, err := remoteHost(loc.Host)
	loc.Host = host
	loc.Path = strings.TrimSuffix(loc.Path, "/")
	if err != nil || !remotePath.MatchString(loc.Path) || strings.HasPrefix(loc.Path, "-") {
		return RemoteLocator{}, errRemoteAddress
	}
	for segment := range strings.SplitSeq(loc.Path, "/") {
		if segment == "" || segment == "." || segment == ".." || segment == ".git" {
			return RemoteLocator{}, errRemoteAddress
		}
	}
	return loc, nil
}

// RedactedURL retains the SSH login and the exact fetch path, never authentication material.
func (l RemoteLocator) RedactedURL() string {
	host := l.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if !l.Absolute {
		return l.User + "@" + host + ":" + l.Path
	}
	if l.Scheme == "https" && l.Port != 443 || l.Scheme == "ssh" && l.Port != 22 {
		host = net.JoinHostPort(l.Host, strconv.Itoa(l.Port))
	}
	u := url.URL{Scheme: l.Scheme, Host: host, Path: "/" + l.Path}
	if l.User != "" {
		u.User = url.User(l.User)
	}
	return u.String()
}

// CanonicalKey groups conventional suffix variants without folding server-side path case.
func (l RemoteLocator) CanonicalKey() string {
	authority := net.JoinHostPort(l.Host, strconv.Itoa(l.Port))
	if l.User != "" {
		authority = l.User + "@" + authority
	}
	separator := ":"
	if l.Absolute {
		separator = "/"
	}
	return l.Scheme + "://" + authority + separator + strings.TrimSuffix(l.Path, ".git")
}

// OutboundPolicy grants explicit exceptions for approved private destinations.
// AllowedHosts matches exact host or host:port pairs. AllowedPorts, when set,
// constrains all destinations, including public ones.
type OutboundPolicy struct {
	AllowedCIDRs         []netip.Prefix
	AllowedHosts         []string
	AllowedPorts         []int
	AllowLoopbackForTest bool   `json:"-"`
	TestCAFile           string `json:"-"`
}

// IsGlobalUnicast still includes private, documentation and transition networks.
var specialNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("168.63.129.16/32"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}

func publicRemoteIP(ip netip.Addr) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	return !slices.ContainsFunc(specialNetworks, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// ValidateOutboundHost rejects the entire answer if any address falls outside policy.
// Callers must pin the returned addresses to avoid a second, unchecked DNS resolution.
func ValidateOutboundHost(ctx context.Context, host string, port int, policy OutboundPolicy,
	lookup func(context.Context, string) ([]netip.Addr, error)) ([]netip.Addr, error) {
	host, err := remoteHost(host)
	if err != nil || port < 1 || port > 65535 || len(policy.AllowedPorts) != 0 && !slices.Contains(policy.AllowedPorts, port) {
		return nil, errRemoteAddress
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var ips []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		ips = []netip.Addr{ip}
	} else {
		if lookup == nil {
			lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
				return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			}
		}
		ips, err = lookup(ctx, host)
		if err != nil {
			return nil, err
		}
	}
	if len(ips) == 0 {
		return nil, errors.New("no addresses for Git remote")
	}
	endpoint := net.JoinHostPort(host, strconv.Itoa(port))
	trusted := slices.ContainsFunc(policy.AllowedHosts, func(entry string) bool {
		return strings.EqualFold(entry, host) || strings.EqualFold(entry, endpoint)
	})
	result := make([]netip.Addr, 0, len(ips))
	for _, addr := range ips {
		ip := addr.Unmap()
		allowed := trusted || publicRemoteIP(ip) || policy.AllowLoopbackForTest && ip.IsLoopback() ||
			slices.ContainsFunc(policy.AllowedCIDRs, func(p netip.Prefix) bool { return p.Contains(ip) })
		if !ip.IsValid() || addr.Zone() != "" || !allowed {
			return nil, errors.New("remote address blocked by outbound policy")
		}
		result = append(result, ip)
	}
	return result, nil
}

// RemoteAuth is transient material for one operation. The zero value is anonymous HTTPS.
type RemoteAuth struct {
	Username, Token                   string `json:"-"`
	SSHPrivateKey                     []byte `json:"-"`
	KnownHostLine, HostKeyFingerprint string `json:"-"`
}

// String prevents accidental disclosure in formatted logs.
func (RemoteAuth) String() string { return "[redacted Git credentials]" }

// GoString also redacts diagnostic Go syntax.
func (a RemoteAuth) GoString() string { return a.String() }

// RemoteRef keeps the full ref name and both identities of an annotated tag.
type RemoteRef struct {
	Name, OID, PeeledOID string
	IsAnnotatedTag       bool
}

// RemoteProbeResult is a preview of ordinary Git refs at one point in time.
type RemoteProbeResult struct {
	Locator                     RemoteLocator
	DefaultBranch, ObjectFormat string
	Branches, Tags              []RemoteRef
	SkippedInternalRefCount     int
}

// ImportSelection accepts short or fully qualified names. An empty selection
// imports all advertised branches and tags. Snapshot pins a previously reviewed preview.
type ImportSelection struct {
	Branches, Tags []string
	Snapshot       *RemoteProbeResult
}

// LFSPointerRef locates an LFS object at the commit that introduced its pointer.
type LFSPointerRef struct {
	CommitOID, Path, OID string
	Size                 int64
}

// SubmoduleRef describes a tip's .gitmodules entry without granting network access.
type SubmoduleRef struct{ CommitOID, Path, URL string }

// RefDrift records source movement since preview. A missing current OID denotes deletion.
type RefDrift struct{ Name, ExpectedOID, CurrentOID string }

// ImportVerification keeps incomplete imports distinguishable from publishable snapshots.
type ImportVerification struct {
	OperationID, ObjectFormat      string
	ImportedBranches, ImportedTags []RemoteRef
	FsckPassed                     bool
	MissingLFS                     []LFSPointerRef
	Submodules                     []SubmoduleRef
	DriftedRefs                    []RefDrift
	ReadyToPublish                 bool
}
