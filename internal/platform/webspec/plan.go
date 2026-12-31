package webspec

import (
	"crypto/tls"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"solomast/internal/platform/id"
)

// Plan pins all dependencies needed to render a single version on a device.
type Plan struct {
	ID                     string
	Revision               int
	Spec                   Spec
	Gateway                Spec
	Certificate, Key, Hash string
	ParentRoot             string
	Proofs                 []HTTPProof `json:",omitempty"`
}

// Root confines generated paths to the administrator-owned gateway tree.
const Root = "/var/lib/solomast-web"

// Folder isolates immutable files for each publication from other sites.
func (p Plan) Folder() string { return fmt.Sprintf("%s/data/%s/%d", Root, p.ID, p.Revision) }

// Validate refuses unsupported security features instead of silently making a site public.
func (p Plan) Validate() error {
	v, g := p.Spec, p.Gateway
	if !id.ValidHosting(p.ID) || p.Revision <= 0 || v.Validate() != nil {
		return errInvalid
	}
	if v.Kind == "gateway" || v.Kind == "runtime" {
		return nil
	}
	if v.Kind != "site" || g.Kind != "gateway" || g.Validate() != nil || v.DeviceID != g.DeviceID {
		return errInvalid
	}
	if v.Type == "child" {
		prefix := Root + "/data/" + v.ParentID + "/"
		rev, e := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(p.ParentRoot, prefix), "/public"))
		if e != nil || rev <= 0 || p.ParentRoot != prefix+strconv.Itoa(rev)+"/public" {
			return errInvalid
		}
	}
	if v.Type == "tcp" || v.Type == "udp" {
		if g.Engine != "openresty" || v.Port == g.Port || v.Port == g.HTTPSPort {
			return errInvalid
		}
		return nil
	}
	if v.HTTP3 && g.Engine != "nginx" {
		return errInvalid
	}
	if v.TLS == "acme" && (g.Port != 80 || g.Engine == "caddy") || v.TLS == "auto" && g.Engine != "caddy" || (v.RateLimit != 0 || v.UploadLimitMiB != 0) && g.Engine == "caddy" {
		return errInvalid
	}
	if v.TLS == "certificate" || v.TLS == "acme" && (p.Key != "" || p.Certificate != "") {
		if p.CheckCertificate() != nil {
			return errInvalid
		}
	}
	if v.Username != "" && (len(p.Hash) != 60 || !strings.HasPrefix(p.Hash, "$2") || strings.ContainsAny(p.Hash, " \t\r\n;{}#")) {
		return errInvalid
	}
	if !slices.Contains([]string{"static", "child"}, v.Type) && v.Directory != "" {
		return errInvalid
	}
	return nil
}

// DocumentRoot resolves the directory after the declaration has passed validation.
func (p Plan) DocumentRoot() string {
	if p.Spec.Type == "child" {
		return p.ParentRoot + "/" + p.Spec.Directory
	}
	return p.Folder() + "/public"
}

// Render produces the exact device configuration, excluding TLS key material.
func (p Plan) Render() (string, error) {
	if e := p.Validate(); e != nil {
		return "", e
	}
	switch p.Spec.Kind {
	case "gateway":
		return p.gateway(), nil
	case "runtime":
		return strings.Join(p.Command(), " "), nil
	}
	if p.Gateway.Engine == "caddy" {
		return p.caddy(), nil
	}
	return p.nginx(), nil
}

func (p Plan) gateway() string {
	switch p.Spec.Engine {
	case "caddy":
		return fmt.Sprintf("{\n admin unix//run/solomast-caddy.sock\n http_port %d\n https_port %d\n}\nimport %s/sites/*.conf\n", p.Spec.Port, p.Spec.HTTPSPort, Root)
	case "nginx":
		return "include " + Root + "/sites/*.conf;\n"
	default:
		return fmt.Sprintf(`worker_processes auto;
events { worker_connections 1024; }
http {
 include /usr/local/openresty/nginx/conf/mime.types;
 default_type application/octet-stream;
 server_tokens off;
 server { listen %d default_server; server_name _; return 404; }
 include %s/sites/*.conf;
}
stream { include %s/sites/*.stream; }
`, p.Spec.Port, Root, Root)
	}
}

// CheckCertificate also runs on the device before writing any certificate files.
func (p Plan) CheckCertificate() error {
	pair, e := tls.X509KeyPair([]byte(p.Certificate), []byte(p.Key))
	if e != nil || pair.Leaf == nil || time.Now().After(pair.Leaf.NotAfter) || time.Now().Before(pair.Leaf.NotBefore) || len(p.Spec.Hosts) == 0 {
		return errInvalid
	}
	for _, h := range p.Spec.Hosts {
		if pair.Leaf.VerifyHostname(h) != nil {
			return errInvalid
		}
	}
	return nil
}
