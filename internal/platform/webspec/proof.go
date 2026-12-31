package webspec

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// HTTPProof is the bounded response to one ACME HTTP-01 challenge.
type HTTPProof struct {
	Host, Token, Value string
}

var proofPart = regexp.MustCompile(`^[A-Za-z0-9_-]{16,200}$`)

// CheckHTTPProofs confines gateway probes and rendered locations to the same challenge paths.
func (p Plan) CheckHTTPProofs() error {
	if p.Gateway.Port != 80 || p.Gateway.Engine != "nginx" && p.Gateway.Engine != "openresty" || p.Spec.TLS != "acme" || len(p.Proofs) == 0 || len(p.Proofs) > 48 {
		return errInvalid
	}
	for _, proof := range p.Proofs {
		token, digest, ok := strings.Cut(proof.Value, ".")
		if !ok || token != proof.Token || !proofPart.MatchString(token) || !proofPart.MatchString(digest) || !Hostname(proof.Host) || !slices.Contains(p.Spec.Hosts, proof.Host) {
			return errInvalid
		}
	}
	return nil
}

// WithHTTPProofs overlays exact verification paths on the current HTTP vhost.
// Existing routes and TLS listeners keep serving while the order is pending.
func (p Plan) WithHTTPProofs(old string) (string, error) {
	if err := p.CheckHTTPProofs(); err != nil {
		return "", err
	}
	var locations strings.Builder
	names := []string{}
	for _, proof := range p.Proofs {
		fmt.Fprintf(&locations, "  location = /.well-known/acme-challenge/%s { default_type text/plain; return 200 %s; }\n", proof.Token, proof.Value)
		if !slices.Contains(names, proof.Host) {
			names = append(names, proof.Host)
		}
	}
	if old != "" {
		// Only the first managed server listens for HTTP. A server-level redirect
		// would otherwise run before the challenge's exact location is evaluated.
		before, rest, ok := strings.Cut(old, "  server_name ")
		hosts, after, end := strings.Cut(rest, ";\n")
		if !ok || !end || !strings.Contains(before, "  listen 80;") {
			return "", errInvalid
		}
		active := strings.Fields(hosts)
		names = slices.DeleteFunc(names, func(n string) bool { return slices.Contains(active, n) })
		if strings.HasPrefix(after, "  return 308 ") {
			redirect, tail, ok := strings.Cut(after, ";\n")
			if !ok {
				return "", errInvalid
			}
			after = "  location / { " + strings.TrimSpace(redirect) + "; }\n" + tail
		}
		old = before + "  server_name " + hosts + ";\n" + locations.String() + after
	}
	if len(names) > 0 {
		listen := "  listen 80;\n"
		if p.Spec.Ipv6 {
			listen += "  listen [::]:80;\n"
		}
		old += "server {\n" + listen + "  server_name " + strings.Join(names, " ") + ";\n" + locations.String() + "  location / { return 404; }\n}\n"
	}
	return old, nil
}
