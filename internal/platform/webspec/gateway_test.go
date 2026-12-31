package webspec

import (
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
			p := Plan{ID: id.NewHosting(), Revision: 1, Spec: Spec{Name: "site", Kind: "site", Type: "static", Hosts: []string{"site.test"}, Content: "working", Gzip: true, Spa: true, Websocket: true, Routes: []Route{{Path: "/api", Target: "http://127.0.0.1:8181", Strip: true}}}, Gateway: gateway.Spec}
			global, e := gateway.Render()
			if e != nil {
				t.Fatal(e)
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
			command = `set -e; ` + command + `; wget -qO- --header='Host: site.test' http://127.0.0.1:8180/ | grep working; wget -qO- --header='Host: site.test' http://127.0.0.1:8180/api/ | grep proxied`
			cmd := exec.CommandContext(t.Context(), "docker", "run", "--rm", "--network", "none", "-v", root+":"+Root+":ro", "--tmpfs", Root+"/logs", image, "sh", "-c", command) //nolint:gosec // The test uses a fixed probe and official local images.
			if b, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("%v %s\n%s", e, b, site)
			}
		})
	}
}
