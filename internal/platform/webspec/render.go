package webspec

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

func (p Plan) nginx() string {
	v, g := p.Spec, p.Gateway
	var buf strings.Builder
	put := func(f string, a ...any) { fmt.Fprintf(&buf, f+"\n", a...) }
	if v.Type == "tcp" || v.Type == "udp" {
		put("upstream %s {", p.ID)
		for _, addr := range v.Backends {
			put("  server %s;", addr)
		}
		transport := ""
		if v.Type == "udp" {
			transport = " udp"
		}
		put("}\nserver { listen %d%s; proxy_pass %s; }", v.Port, transport, p.ID)
		return buf.String()
	}
	target := v.Target
	if len(v.Backends) > 0 {
		put("upstream %s {", p.ID)
		for _, addr := range append([]string{target}, v.Backends...) {
			put("  server %s;", strings.TrimPrefix(addr, "http://"))
		}
		put("}")
		target = "http://" + p.ID
	}
	tls := v.TLS == "certificate" || v.TLS == "acme"
	names := strings.Join(v.Hosts, " ")
	listen := func(n int, extra string) {
		put("  listen %d%s;", n, extra)
		if v.Ipv6 {
			put("  listen [::]:%d%s;", n, extra)
		}
	}
	if tls && v.ForceHTTPS {
		port := ""
		if g.HTTPSPort != 443 {
			port = fmt.Sprintf(":%d", g.HTTPSPort)
		}
		put("server {")
		listen(g.Port, "")
		put("  server_name %s;\n  return 308 https://$host%s$request_uri;\n}", names, port)
	}
	put("server {")
	if !tls || !v.ForceHTTPS {
		listen(g.Port, "")
	}
	if tls {
		listen(g.HTTPSPort, " ssl")
		switch v.TLSPolicy {
		case "modern":
			put("  ssl_protocols TLSv1.3;")
		case "compatible":
			put("  ssl_protocols TLSv1.2 TLSv1.3;")
		}
		if v.HTTP3 {
			listen(g.HTTPSPort, " quic")
			put("  http3 on;")
			put("  add_header Alt-Svc 'h3=\":%d\"; ma=86400' always;", g.HTTPSPort)
		}
		if v.HSTS {
			put("  set $sm_hsts '';")
			put("  if ($https = on) { set $sm_hsts '%s'; }", v.hstsValue())
			put("  add_header Strict-Transport-Security $sm_hsts always;")
		}
		put("  ssl_certificate %s/chain.pem;\n  ssl_certificate_key %s/private.pem;", p.Folder(), p.Folder())
	}
	put("  server_name %s;", names)
	put("  access_log %s/logs/%s.access;\n  error_log %s/logs/%s.error;", Root, p.ID, Root, p.ID)
	if v.Gzip {
		put("  gzip on;\n  gzip_types text/css application/javascript application/json;")
	}
	if v.Allow != "" {
		for ip := range strings.FieldsSeq(v.Allow) {
			put("  allow %s;", ip)
		}
		put("  deny all;")
	}
	if v.Origin != "" {
		put("  add_header Access-Control-Allow-Origin '%s' always;", v.Origin)
	}
	if v.Username != "" {
		put("  auth_basic \"Restricted\";\n  auth_basic_user_file %s/passwd;", p.Folder())
	}
	if v.RateLimit > 0 {
		put("  limit_rate %dk;", v.RateLimit)
	}
	proxy := func(prefix, dest string, strip bool) {
		put("  location %s {", prefix)
		if strip {
			put("    rewrite ^%s/?(.*)$ /$1 break;", strings.ReplaceAll(prefix, ".", "\\."))
		}
		if v.UploadLimitMiB > 0 {
			// Stream large pushes instead of spooling the whole request to gateway disk.
			put("    client_max_body_size %dm;", v.UploadLimitMiB)
			put("    proxy_request_buffering off;")
		}
		put("    proxy_pass %s;\n    proxy_http_version 1.1;", dest)
		put("    proxy_set_header Host $host;\n    proxy_set_header X-Forwarded-Proto $scheme;\n    proxy_set_header X-Forwarded-For $remote_addr;")
		if v.Websocket {
			put("    proxy_set_header Upgrade $http_upgrade;\n    proxy_set_header Connection upgrade;")
		}
		if strings.HasPrefix(dest, "https://") {
			put("    proxy_ssl_server_name on;\n    proxy_ssl_verify on;\n    proxy_ssl_trusted_certificate /etc/ssl/certs/ca-certificates.crt;")
		}
		if v.Timeout > 0 {
			put("    proxy_read_timeout %ds;", v.Timeout)
		}
		put("  }")
	}
	for _, r := range v.Routes {
		proxy(r.Path, r.Target, r.Strip)
	}
	switch v.Type {
	case "static", "child":
		name := cmp.Or(v.Index, "index.html")
		put("  root %s;\n  index %s;\n  disable_symlinks on;", p.DocumentRoot(), name)
		fallback := "=404"
		if v.Spa {
			fallback = "/" + name
		}
		put("  location / { try_files $uri $uri/ %s; }", fallback)
	case "redirect":
		code := 302
		if v.Permanent {
			code = 301
		}
		put("  location / { return %d %s; }", code, v.Target)
	default:
		proxy("/", target, false)
	}
	put("}")
	return buf.String()
}

func (v Spec) hstsValue() string {
	value := "max-age=31536000"
	if v.HSTSSubdomains {
		value += "; includeSubDomains"
	}
	return value
}

func (p Plan) caddy() string {
	secure := p.Spec.TLS == "auto" || p.Spec.TLS == "certificate"
	if secure && !p.Spec.ForceHTTPS {
		// Caddy applies TLS policies to every address in a block, including explicit HTTP listeners.
		return p.caddyBlock(true) + p.caddyBlock(false)
	}
	return p.caddyBlock(secure)
}

func (p Plan) caddyBlock(secure bool) string {
	v, g := p.Spec, p.Gateway
	var buf strings.Builder
	put := func(f string, a ...any) { fmt.Fprintf(&buf, f+"\n", a...) }
	names := []string{}
	redirects := []string{}
	for _, host := range v.Hosts {
		if secure {
			names = append(names, fmt.Sprintf("https://%s:%d", host, g.HTTPSPort))
			if v.ForceHTTPS {
				redirects = append(redirects, fmt.Sprintf("http://%s:%d", host, g.Port))
			}
		} else {
			names = append(names, fmt.Sprintf("http://%s:%d", host, g.Port))
		}
	}
	// Caddy assumes the external HTTPS port is 443 even when https_port is customized.
	if len(redirects) > 0 {
		port := ""
		if g.HTTPSPort != 443 {
			port = fmt.Sprintf(":%d", g.HTTPSPort)
		}
		put("%s {", strings.Join(redirects, ", "))
		if !v.Ipv6 {
			put("  bind 0.0.0.0")
		}
		put("  redir https://{host}%s{uri} 308\n}", port)
	}
	put("%s {", strings.Join(names, ", "))
	if !v.Ipv6 {
		put("  bind 0.0.0.0")
	}
	tlsDirective := "  tls"
	if secure && v.TLS == "certificate" {
		tlsDirective += fmt.Sprintf(" %s/chain.pem %s/private.pem", p.Folder(), p.Folder())
	}
	if secure && v.TLSPolicy != "" {
		minimum := "tls1.2"
		switch v.TLSPolicy {
		case "modern":
			minimum = "tls1.3"
		}
		put("%s {\n    protocols %s tls1.3\n  }", tlsDirective, minimum)
	} else if secure && v.TLS == "certificate" {
		put("%s", tlsDirective)
	}
	if secure && v.HSTS {
		put("  @secure protocol https")
		put("  header @secure Strict-Transport-Security \"%s\"", v.hstsValue())
	}
	if v.Allow != "" {
		put("  @blocked not remote_ip %s\n  respond @blocked 403", strings.Join(strings.Fields(v.Allow), " "))
	}
	if v.Username != "" {
		put("  basic_auth {\n    %s %s\n  }", v.Username, p.Hash)
	}
	if v.Gzip {
		put("  encode gzip")
	}
	if v.Origin != "" {
		put("  header Access-Control-Allow-Origin %s", v.Origin)
	}
	put("  log {\n    output file %s/logs/%s.access\n  }", Root, p.ID)
	proxy := func(targets string) {
		put("    reverse_proxy %s {", targets)
		if v.Timeout != 0 {
			put("      transport http {\n        response_header_timeout %ds\n      }", v.Timeout)
		}
		put("    }")
	}
	routes := slices.Clone(v.Routes)
	slices.SortFunc(routes, func(a, b Route) int { return len(b.Path) - len(a.Path) })
	for _, r := range routes {
		put("  handle %s* {", r.Path)
		if r.Strip {
			put("    uri strip_prefix %s", r.Path)
		}
		proxy(r.Target)
		put("  }")
	}
	put("  handle {")
	switch v.Type {
	case "static", "child":
		name := cmp.Or(v.Index, "index.html")
		put("    root * %s", p.DocumentRoot())
		if v.Spa {
			put("    try_files {path} /%s", name)
		}
		put("    file_server {\n      index %s\n    }", name)
	case "redirect":
		code := 302
		if v.Permanent {
			code = 301
		}
		put("    redir %s %d", v.Target, code)
	default:
		proxy(strings.Join(append([]string{v.Target}, v.Backends...), " "))
	}
	put("  }\n}")
	return buf.String()
}
