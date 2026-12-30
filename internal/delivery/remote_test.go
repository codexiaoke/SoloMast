package delivery_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
)

func TestParseRemoteLocator(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		input, display, scheme, user, host, path string
		port                                     int
		absolute                                 bool
	}{
		{"HTTPS://Git.Example.org/Org/Case.git/", "https://git.example.org/Org/Case.git", "https", "", "git.example.org", "Org/Case.git", 443, true},
		{"https://example.org:8443/Org/A", "https://example.org:8443/Org/A", "https", "", "example.org", "Org/A", 8443, true},
		{"ssh://Me@Git.EXAMPLE.Org:2222/Org/A.git", "ssh://Me@git.example.org:2222/Org/A.git", "ssh", "Me", "git.example.org", "Org/A.git", 2222, true},
		{"ssh://[2001:db8::1]/A", "ssh://[2001:db8::1]/A", "ssh", "", "2001:db8::1", "A", 22, true},
		{"git@Host:Org/Repo.git", "git@host:Org/Repo.git", "ssh", "git", "host", "Org/Repo.git", 22, false},
		{"git@host:/Org/Repo.git", "ssh://git@host/Org/Repo.git", "ssh", "git", "host", "Org/Repo.git", 22, true},
		{"git@[::1]:Org/Repo.git", "git@[::1]:Org/Repo.git", "ssh", "git", "::1", "Org/Repo.git", 22, false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := delivery.ParseRemoteLocator(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			want := delivery.RemoteLocator{Scheme: tc.scheme, User: tc.user, Host: tc.host, Path: tc.path, Port: tc.port, Absolute: tc.absolute}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Error(diff)
			}
			if got.RedactedURL() != tc.display {
				t.Error(got.RedactedURL())
			}
			if roundtrip, err := delivery.ParseRemoteLocator(got.RedactedURL()); err != nil || roundtrip != got {
				t.Errorf("round trip: %v, %v", roundtrip, err)
			}
		})
	}
	key := func(raw string) string {
		t.Helper()
		l, err := delivery.ParseRemoteLocator(raw)
		if err != nil {
			t.Fatal(err)
		}
		return l.CanonicalKey()
	}
	base := key("git@Example.org:/Org/A.git")
	if base != key("ssh://git@example.org:22/Org/A") {
		t.Fatal("equivalent keys differ")
	}
	for _, raw := range []string{"git@example.org:Org/A.git", "ssh://git@example.org/org/A", "ssh://git@example.org:2222/Org/A", "ssh://me@example.org/Org/A", "https://example.org/Org/A"} {
		if key(raw) == base {
			t.Errorf("colliding key: %s", raw)
		}
	}
}

func TestRemoteLocatorRejectsUnsafeInputs(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		"", "file:///tmp/x", "http://host/Repo", "ftp://host/Repo", "git://host/Repo", "ext::foo", "other::https://host/a",
		"/tmp/a", "C:\\tmp\\a", "../foo", "./foo", "host:repo", "-git@host:path", "git@-o:repo",
		"https://user:secret@host/repo", "https://secret@host/repo", "ssh://user:secret@host/x", "git:secret@host:path",
		"ssh://-o@host/x", "https://host", "https://host/", "https://host:/x", "https://host:0/x", "https://host:65536/x",
		"git@host:-flag", "git@host:path::foo", "git@host:path?x", "git@host:/a#b", "git@host:../a", "git@host:a;id",
		"https://host/../a", "https://host/%2e%2e/a", "https://host/a%2Fb", "ssh://host/a%0ab", "https://host/a%00b",
		"https://host/a?token=secret", "https://host/a#", "https://host/a//b", "https://host/a b", "https://host/a\tb",
		"ssh://host/a\n", "ssh://host/a\\b", "https://host/-c", "https://host/a%20b", "https://host/$(cmd)",
		"https://127.1/a", "https://0x7f000001/a", "https://2130706433/x", "https://[fe80::1%25eth0]/x",
	} {
		out, err := delivery.ParseRemoteLocator(raw)
		if err == nil || strings.Contains(err.Error(), "secret") || out != (delivery.RemoteLocator{}) {
			t.Errorf("unsafe parse for %q: %v, %v", raw, out, err)
		}
	}
}

func TestOutboundPolicy(t *testing.T) {
	t.Parallel()
	for _, ip := range []string{
		"0.0.0.0", "0.1.2.3", "::", "127.1.2.3", "::1", "::ffff:127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.2",
		"fc00::1", "fd00::1", "fe80::1", "169.254.169.254", "168.63.129.16", "100.64.0.1", "224.1.2.3", "ff02::1", "192.0.2.1",
		"198.18.0.1", "203.0.113.1", "240.0.0.1", "255.255.255.255", "2001:db8::1", "2002:7f00:1::", "64:ff9b::7f00:1",
	} {
		got, err := delivery.ValidateOutboundHost(t.Context(), ip, 443, delivery.OutboundPolicy{}, nil)
		if err == nil || got != nil {
			t.Errorf("accepted restricted IP %s", ip)
		}
	}
	for _, tc := range []struct {
		name          string
		answers, want []string
		policy        delivery.OutboundPolicy
	}{
		{"public", []string{"8.8.8.8", "2606:4700:4700::1111"}, []string{"8.8.8.8", "2606:4700:4700::1111"}, delivery.OutboundPolicy{}},
		{"mixed", []string{"8.8.8.8", "169.254.169.254"}, nil, delivery.OutboundPolicy{}},
		{"empty", nil, nil, delivery.OutboundPolicy{}},
		{"mapped", []string{"::ffff:127.0.0.1"}, []string{"127.0.0.1"}, delivery.OutboundPolicy{AllowLoopbackForTest: true}},
		{"CIDR", []string{"::ffff:10.1.2.3"}, []string{"10.1.2.3"}, delivery.OutboundPolicy{AllowedCIDRs: []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16")}}},
		{"host", []string{"10.0.0.1"}, []string{"10.0.0.1"}, delivery.OutboundPolicy{AllowedHosts: []string{"Git.local:443"}}},
		{"wrong port", []string{"10.0.0.1"}, nil, delivery.OutboundPolicy{AllowedHosts: []string{"git.local:22"}}},
		{"restricted ports", []string{"8.8.8.8"}, nil, delivery.OutboundPolicy{AllowedPorts: []int{22}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lookup := func(_ context.Context, host string) ([]netip.Addr, error) {
				if host != "git.local" {
					t.Error(host)
				}
				var ips []netip.Addr
				for _, answer := range tc.answers {
					ips = append(ips, netip.MustParseAddr(answer))
				}
				return ips, nil
			}
			got, err := delivery.ValidateOutboundHost(t.Context(), "GIT.local", 443, tc.policy, lookup)
			if (err != nil) != (tc.want == nil) {
				t.Fatalf("got %v, %v", got, err)
			}
			var values []string
			for _, addr := range got {
				values = append(values, addr.String())
			}
			if diff := cmp.Diff(tc.want, values); diff != "" {
				t.Error(diff)
			}
		})
	}
	dnsErr := errors.New("resolver unavailable")
	_, err := delivery.ValidateOutboundHost(t.Context(), "git.local", 22, delivery.OutboundPolicy{}, func(context.Context, string) ([]netip.Addr, error) { return nil, dnsErr })
	if !errors.Is(err, dnsErr) {
		t.Fatal(err)
	}
}

func TestRemoteAuthRedacted(t *testing.T) {
	t.Parallel()
	a := delivery.RemoteAuth{Username: "secret-name", Token: "secret-token", SSHPrivateKey: []byte("secret-key"), KnownHostLine: "secret-host", HostKeyFingerprint: "secret-fingerprint"}
	data, err := json.Marshal(a)
	if err != nil || string(data) != "{}" {
		t.Fatal("auth serialized")
	}
	if strings.Contains(fmt.Sprintf("%s %v %+v %#v %#v", a, a, a, &a, a), "secret") {
		t.Error("auth leaked in logs")
	}
}
