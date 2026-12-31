package webspec

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"solomast/internal/platform/id"
)

func TestInvalidDeclarations(t *testing.T) {
	v := Spec{Name: "demo", Kind: "site", Type: "proxy", Hosts: []string{"web.example.com"}, Target: "http://127.0.0.1:8080"}
	if err := v.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Spec){
		func(s *Spec) { s.Hosts = []string{"evil; include /etc/secret;"} },
		func(s *Spec) { s.Target = "http://127.0.0.1:0" },
		func(s *Spec) { s.Target = "http://169.254.169.254:80" },
		func(s *Spec) { s.Routes = []Route{{Path: "/api\n}", Target: s.Target}} },
		func(s *Spec) { s.Allow = "all;" },
		func(s *Spec) { s.Username = "demo" },
		func(s *Spec) { s.HSTS = true },
		func(s *Spec) { s.TLS = "auto"; s.HSTSSubdomains = true },
		func(s *Spec) { s.TLS = "auto"; s.TLSPolicy = "TLSv1.0" },
		func(s *Spec) { s.Username = "demo"; s.TLS = "auto" },
		func(s *Spec) { s.Type = "static"; s.Directory = "/srv/solomast/../../etc" },
		func(s *Spec) { s.Type = "redirect"; s.Target = "https://x.com/$remote_addr" },
	} {
		c := v
		change(&c)
		if c.Validate() == nil {
			t.Errorf("accepted %#v", c)
		}
	}
}
func TestArchive(t *testing.T) {
	for _, name := range []string{"index.html", "public/font.woff", "../index.html", "/etc/hosts", "a/.env"} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		f, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = f.Write([]byte("test"))
		_ = z.Close()
		s := Spec{Format: "zip", Content: base64.StdEncoding.EncodeToString(b.Bytes())}
		if (s.CheckContent() == nil) != (name == "index.html" || name == "public/font.woff") {
			t.Error(name)
		}
	}
}
func TestRender(t *testing.T) {
	p := Plan{ID: id.NewHosting(), Revision: 1, Spec: Spec{Kind: "site", Name: "demo", Type: "static", Content: "hi", Hosts: []string{"demo.test"}, Routes: []Route{{"/api", "http://127.0.0.1:8100", true}}}, Gateway: Spec{Kind: "gateway", Name: "main", Port: 80, HTTPSPort: 443}}
	for _, engine := range []string{"openresty", "nginx", "caddy"} {
		p.Gateway.Engine = engine
		data, err := p.Render()
		if err != nil || !strings.Contains(data, "127.0.0.1:8100") || !strings.Contains(data, "demo.test") || !strings.Contains(data, p.DocumentRoot()) {
			t.Errorf("%s: %v", engine, err)
		}
	}
}

func TestManagedHTTPVerification(t *testing.T) {
	p := Plan{ID: id.NewHosting(), Revision: 1, Spec: Spec{Name: "demo", Kind: "site", Type: "static", Content: "test", Hosts: []string{"example.org"}, TLS: "acme", ACMEEmail: "operator@example.org", ACMETerms: true}, Gateway: Spec{Name: "gateway", Kind: "gateway", Engine: "openresty", Port: 80, HTTPSPort: 443}, Proofs: []HTTPProof{{"example.org", "sampleTokenForTest", "sampleTokenForTest.exampleProofValue"}}}
	if preview, e := p.Render(); e != nil || !strings.Contains(preview, "ssl_certificate") || p.CheckCertificate() == nil {
		t.Fatalf("wrong preview: %v", e)
	}
	if config, e := p.WithHTTPProofs(""); e != nil || !strings.Contains(config, "return 404") {
		t.Fatal("missing challenge isolation")
	}
	p.Proofs[0].Value += "; include /etc/secret;"
	if _, e := p.WithHTTPProofs(""); e == nil {
		t.Fatal("accepted injected token")
	}
	p.Gateway.Port = 8080
	if p.Validate() == nil {
		t.Fatal("accepted nonstandard HTTP challenge port")
	}
	p.Gateway.Port = 80
	for _, h := range []string{"*.example.org", "localhost", "127.0.0.1"} {
		p.Spec.Hosts = []string{h}
		if p.Validate() == nil {
			t.Fatal("accepted unsupported host")
		}
	}
	p.Spec.Hosts = []string{"example.org"}
	p.Spec.ACMETerms = false
	if p.Validate() == nil {
		t.Fatal("accepted absent consent")
	}
}

func TestProxyUploadLimit(t *testing.T) {
	p := Plan{
		ID: id.NewHosting(), Revision: 1,
		Spec: Spec{Name: "repo", Kind: "site", Type: "proxy", Hosts: []string{"repo.test"},
			Target: "http://127.0.0.1:8181", Routes: []Route{{"/git", "http://127.0.0.1:8181", true}}},
		Gateway: Spec{Name: "main", Kind: "gateway", Engine: "openresty", Port: 80, HTTPSPort: 443},
	}
	if config, err := p.Render(); err != nil || strings.Contains(config, "client_max_body_size") {
		t.Fatal("default must inherit the gateway limit", err)
	}
	p.Spec.UploadLimitMiB = 16
	for _, engine := range []string{"openresty", "nginx"} {
		p.Gateway.Engine = engine
		config, err := p.Render()
		if err != nil || strings.Count(config, "client_max_body_size 16m;") != 2 || strings.Count(config, "proxy_request_buffering off;") != 2 {
			t.Fatalf("%s: upload limit missing on proxied locations: %v", engine, err)
		}
	}
	for _, limit := range []int{-1, 2049} {
		p.Spec.UploadLimitMiB = limit
		if _, err := p.Render(); err == nil {
			t.Fatalf("accepted invalid upload limit %d", limit)
		}
	}
}

func TestPublicIPCertificate(t *testing.T) {
	t.Parallel()
	cert := Spec{Name: "public IP", Kind: "certificate", Type: "acme", Validation: "http", ValidationDeviceID: id.NewDevice().String(), ACMETerms: true, AutoRenew: true}
	site := Spec{Name: "demo", Kind: "site", Type: "static", Content: "test", TLS: "acme", ACMEEmail: "admin@example.com", ACMETerms: true}
	for _, host := range []string{"1.1.1.1", "127.0.0.1", "10.0.0.5", "100.64.0.1", "169.254.1.1", "192.0.2.1", "224.2.1.1", "999.0.0.1", "01.2.3.4"} {
		cert.Hosts, site.Hosts = []string{host}, []string{host}
		want := host == "1.1.1.1"
		if (cert.Validate() == nil) != want || (site.Validate() == nil) != want {
			t.Errorf("wrong HTTP validation eligibility for %s", host)
		}
	}
	cert.Validation, cert.ValidationDeviceID, cert.AutoRenew = "manual", "", false
	for _, h := range []string{"1.1.1.1", "*.1.1.1.1"} {
		cert.Hosts = []string{h}
		if cert.Validate() == nil {
			t.Errorf("allowed DNS validation for %s", h)
		}
	}
}
