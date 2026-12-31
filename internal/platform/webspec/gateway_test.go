package webspec

import (
	"crypto/x509"
	"encoding/pem"
	"net/http/httptest"

	"golang.org/x/crypto/bcrypt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"solomast/internal/platform/id"
)

// TestGatewayContainers keeps all probes on the container loopback network.
func TestGatewayContainers(t *testing.T) {
	if os.Getenv("SOLOMAST_TEST_WEB_GATEWAYS") != "1" || testing.Short() {
		t.Skip("local gateway images required")
	}
	srv := httptest.NewTLSServer(nil)
	pair := srv.TLS.Certificates[0]
	srv.Close()
	der, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	chain := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]}))
	key := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	hash, err := bcrypt.GenerateFromPassword([]byte("test-passphrase"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for engine, image := range map[string]string{"nginx": "nginx:alpine", "openresty": "openresty/openresty:alpine", "caddy": "caddy:2-alpine"} {
		t.Run(engine, func(t *testing.T) {
			root := t.TempDir()
			write := func(path, text string) {
				target := filepath.Join(root, strings.TrimPrefix(path, Root))
				if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, []byte(text), 0644); err != nil {
					t.Fatal(err)
				}
			}
			gateway := Plan{ID: id.NewHosting(), Revision: 1, Spec: Spec{Name: "main", Kind: "gateway", Engine: engine, Port: 8180, HTTPSPort: 8443}}
			p := Plan{ID: id.NewHosting(), Revision: 1, Spec: Spec{Name: "site", Kind: "site", Type: "static", Hosts: []string{"site.example.com", "www.example.com"}, Content: "working", Gzip: true, Spa: true, Websocket: true, Routes: []Route{{Path: "/api", Target: "http://127.0.0.1:8181", Strip: true}}}, Gateway: gateway.Spec}
			global, e := gateway.Render()
			if e != nil {
				t.Fatal(e)
			}
			if engine == "caddy" {
				// Exercise both protocols on a site that does not redirect HTTP to HTTPS.
				p.Spec.TLS, p.Spec.CertificateID = "certificate", id.NewHosting()
				p.Certificate, p.Key = chain, key
				write(p.Folder()+"/chain.pem", chain)
				write(p.Folder()+"/private.pem", key)
			}
			site, e := p.Render()
			if e != nil {
				t.Fatal(e)
			}
			if engine == "caddy" {
				site += "http://:8181 {\n respond proxied\n}\n"
			} else {
				site += "server { listen 8181; return 200 proxied; }\n"
			}
			secure := Plan{ID: id.NewHosting(), Revision: 1, Spec: Spec{Name: "secure", Kind: "site", Type: "static", Hosts: []string{"example.com"}, Content: "protected", Username: "demo", TLS: "certificate", CertificateID: id.NewHosting(), ForceHTTPS: true, HSTS: true, HSTSSubdomains: true, TLSPolicy: "compatible", HTTP3: engine == "nginx"}, Gateway: gateway.Spec, Certificate: chain, Key: key, Hash: string(hash)}
			secureConfig, err := secure.Render()
			if err != nil {
				t.Fatal(err)
			}
			write(secure.Folder()+"/chain.pem", chain)
			write(secure.Folder()+"/private.pem", key)
			write(secure.Folder()+"/passwd", "demo:"+string(hash)+"\n")
			write(secure.DocumentRoot()+"/index.html", "protected")
			if engine != "caddy" {
				// Exercise new names and a live password-protected vhost during HTTP-01.
				secure.Gateway.Port = 80
				secure.Spec.TLS = "acme"
				secure.Spec.Hosts = append(secure.Spec.Hosts, "new.test")
				secure.Proofs = []HTTPProof{{"example.com", "sampleTokenForTest", "sampleTokenForTest.exampleProofValue"}, {"new.test", "secondTokenForTest", "secondTokenForTest.anotherProofValue"}}
				secureConfig, err = secure.WithHTTPProofs(strings.ReplaceAll(secureConfig, "listen 8180;", "listen 80;"))
				if err != nil {
					t.Fatal(err)
				}
				secureConfig = strings.ReplaceAll(secureConfig, "listen 80;", "listen 8180;")
			}
			write("/sites/secure.conf", secureConfig)
			write("/sites/site.conf", site)
			write(p.DocumentRoot()+"/index.html", "working")
			write("/logs/.empty", "")
			write("/nginx.conf", global)
			command := `openresty -t -c /var/lib/solomast-web/nginx.conf && openresty -c /var/lib/solomast-web/nginx.conf`
			switch engine {
			case "nginx":
				command = "cp /var/lib/solomast-web/nginx.conf /etc/nginx/conf.d/solomast.conf && nginx -t && nginx"
			case "caddy":
				write("/Caddyfile", global)
				command = "caddy validate --config /var/lib/solomast-web/Caddyfile && caddy start --config /var/lib/solomast-web/Caddyfile && caddy reload --config /var/lib/solomast-web/Caddyfile --address unix//run/solomast-caddy.sock"
			default:
				p.Spec = Spec{Name: "stream", Kind: "site", Type: "tcp", Port: 9300, Backends: []string{"127.0.0.1:8180"}}
				stream, e := p.Render()
				if e != nil {
					t.Fatal(e)
				}
				write("/sites/test.stream", stream)
			}
			command = `set -e; ` + command + `; wget -qO- --header='Host: site.example.com' http://127.0.0.1:8180/ | grep working; wget -qO- --header='Host: site.example.com' http://127.0.0.1:8180/api/ | grep proxied; wget -S -O- --no-check-certificate http://example.com:8180/ 2>&1 | grep -i 'location: https://example.com:8443/'; wget -S -O- --no-check-certificate https://example.com:8443/ 2>&1 | grep '401'; wget -S -O- --no-check-certificate --header='Authorization: Basic ZGVtbzp0ZXN0LXBhc3NwaHJhc2U=' https://example.com:8443/ 2>&1 | grep -i 'strict-transport-security: max-age=31536000; includeSubDomains'; wget -O- --no-check-certificate --header='Authorization: Basic ZGVtbzp0ZXN0LXBhc3NwaHJhc2U=' https://example.com:8443/ | grep protected`
			command += `; wget -qO- --header='Host: www.example.com' http://127.0.0.1:8180/ | grep working`
			if engine != "caddy" {
				command += `; wget -qO- --header='Host: example.com' http://127.0.0.1:8180/.well-known/acme-challenge/sampleTokenForTest | grep exampleProofValue; wget -qO- --header='Host: new.test' http://127.0.0.1:8180/.well-known/acme-challenge/secondTokenForTest | grep anotherProofValue`
			}
			if engine == "caddy" {
				command += `; wget -qO- --no-check-certificate https://site.example.com:8443/ | grep working`
			}
			cmd := exec.CommandContext(t.Context(), "docker", "run", "--rm", "--network", "none", "--add-host", "example.com:127.0.0.1", "--add-host", "site.example.com:127.0.0.1", "-v", root+":"+Root+":ro", "--tmpfs", Root+"/logs", image, "sh", "-c", command) //nolint:gosec // The test uses a fixed probe and official local images.
			if b, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("%v %s\n%s", e, b, site)
			}
		})
	}
}
