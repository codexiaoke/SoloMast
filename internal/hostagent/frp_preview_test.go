package hostagent

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPreviewRequiresScopedPrivateGrant(t *testing.T) {
	dir := t.TempDir()
	ctl := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", dir, "test", HostRoleDevChannel)
	ctl.SetInitialPanelURL("https://panel.test")
	h := ctl.Handler()
	grant := previewGrant{PanelURL: "https://panel.test", Port: 5173, Server: "relay.test", ServerPort: 7000, Token: randomHex(32), TrustedCA: "invalid", ValidUntil: time.Now().Add(time.Hour), PublicURL: "https://preview.test", AccessCodeHash: randomHex(32)}
	if !grant.valid(5173, "https://panel.test", time.Now().Add(time.Minute)) {
		t.Fatal("expected valid scope")
	}
	if grant.valid(5174, grant.PanelURL, time.Now()) || grant.valid(5173, "https://other.test", time.Now()) || grant.valid(5173, grant.PanelURL, time.Now().Add(2*time.Hour)) {
		t.Fatal("grant passed outside scope")
	}
	if err := os.Mkdir(filepath.Join(dir, "network-grants"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "network-grants", "preview-5173.json")
	buf, _ := json.Marshal(grant)
	if err := os.WriteFile(path, buf, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if readPrivateProfile(dir, "preview-5173.json", &grant) == nil {
		t.Fatal("accepted world-readable profile")
	}
	previewRequest(t, h, "POST", "/v1/previews/publish", `{"port":5173,"ttlMinutes":30}`, 409)
	if ctl.snapshotStatus().ActiveShares != 0 {
		t.Fatal("failed publish left a share")
	}
}

func TestPreviewProofAndExpiry(t *testing.T) {
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("private")) }))
	defer app.Close()
	p := newPreviewGateway(LocalShare{LocalTarget: app.Listener.Addr().String()}, previewGrant{}, time.Now().Add(time.Hour))
	w := httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil))
	if w.Code != 503 {
		t.Fatal("accepted traffic before route verification")
	}
	p.expires = time.Now().Add(-time.Second)
	w = httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", p.path, nil))
	if w.Code != 410 {
		t.Fatal("expired proof succeeded")
	}
}

func tcpPort(t *testing.T, a net.Addr) int {
	t.Helper()
	tcp, ok := a.(*net.TCPAddr)
	if !ok {
		t.Fatal("expected a TCP listener")
	}
	return tcp.Port
}

func loopbackPort(t *testing.T) int {
	t.Helper()
	var lc net.ListenConfig
	c, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	return tcpPort(t, c.Addr())
}

func TestPreviewWithRealFRP(t *testing.T) {
	bin := os.Getenv("SOLOMAST_TEST_FRP_DIR")
	if bin == "" || testing.Short() {
		t.Skip("set SOLOMAST_TEST_FRP_DIR to a directory containing frpc and frps")
	}
	dir := t.TempDir()
	write := func(file string, data []byte) string {
		t.Helper()
		name := filepath.Join(dir, file)
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("preview credential reached application")
		}
		_, _ = io.WriteString(w, "confirmed:"+r.URL.RequestURI())
	}))
	defer app.Close()
	port := tcpPort(t, app.Listener.Addr())
	ctrl, web := loopbackPort(t), loopbackPort(t)
	target, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(web))
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(502) }
	gateway := httptest.NewTLSServer(proxy)
	defer gateway.Close()
	pair := gateway.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]})
	certFile := write("server.crt", ca)
	keyFile := write("server.key", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}))
	token, code := randomHex(32), randomHex(24)
	cfg := fmt.Sprintf(`bindAddr="127.0.0.1"
bindPort=%d
proxyBindAddr="127.0.0.1"
vhostHTTPPort=%d
auth.token=%q
transport.tls.force=true
transport.tls.certFile=%q
transport.tls.keyFile=%q
`, ctrl, web, token, certFile, keyFile)
	server := exec.CommandContext(t.Context(), filepath.Join(bin, "frps"), "-c", write("frps.toml", []byte(cfg)))
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Process.Kill(); _ = server.Wait() }()
	wait, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	for {
		var dialer net.Dialer
		c, err := dialer.DialContext(wait, "tcp", target.Host)
		if err == nil {
			_ = c.Close()
			break
		}
		if wait.Err() != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	ctl := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", dir, "test", HostRoleDevChannel)
	defer ctl.stopShares()
	ctl.SetInitialPanelURL("https://panel.test")
	ctl.frpcPath = filepath.Join(bin, "frpc")
	grant := previewGrant{PanelURL: "https://panel.test", Port: port, Server: "127.0.0.1", ServerPort: ctrl, Token: token, PublicURL: gateway.URL, TrustedCA: string(ca), AccessCodeHash: fmt.Sprintf("%x", sha256.Sum256([]byte(code))), ValidUntil: time.Now().Add(time.Hour)}
	data, _ := json.Marshal(grant)
	if err := os.Mkdir(filepath.Join(dir, "network-grants"), 0700); err != nil {
		t.Fatal(err)
	}
	write(fmt.Sprintf("network-grants/preview-%d.json", port), data)
	handler := ctl.Handler()
	req := fmt.Sprintf(`{"port":%d,"ttlMinutes":5}`, port)
	share := previewRequest(t, handler, "POST", "/v1/previews/publish", req, 201)
	if share.VerifiedAt == "" || share.PublicURL == nil || *share.PublicURL != gateway.URL {
		t.Fatal("no verified URL")
	}
	previewRequest(t, handler, "POST", "/v1/previews/publish", req, 409)
	status, _ := json.Marshal(ctl.snapshotStatus())
	if strings.Contains(string(status), code) || strings.Contains(string(status), token) {
		t.Fatal("grant leaked in status")
	}
	client := gateway.Client()
	client.Timeout = 2 * time.Second
	get := func(password string) (int, string) {
		t.Helper()
		r, _ := http.NewRequestWithContext(t.Context(), "GET", gateway.URL+"/demo?x=1", nil)
		r.SetBasicAuth("preview", password)
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(io.LimitReader(res.Body, 1024))
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, string(b)
	}
	if n, _ := get("wrong"); n != 401 {
		t.Fatalf("wrong password: %d", n)
	}
	if n, b := get(code); n != 200 || b != "confirmed:/demo?x=1" {
		t.Fatalf("wrong forwarding result: %d %s", n, b)
	}
	local := previewRequest(t, handler, "POST", "/v1/previews", req, 201)
	previewRequest(t, handler, "DELETE", "/v1/shares/"+share.ID, "", 200)
	if n, _ := get(code); n == 200 {
		t.Fatal("still serving after stop")
	}
	if got := ctl.snapshotStatus(); got.ActiveShares != 1 || got.Shares[0].ID != local.ID {
		t.Fatal("unrelated preview stopped")
	}
	previewRequest(t, handler, "POST", "/v1/previews/publish", req, 201)
	previewRequest(t, handler, "POST", "/v1/emergency/unbind", "", 200)
	if _, err := os.Stat(filepath.Join(dir, "network-grants")); !os.IsNotExist(err) {
		t.Fatal("grants survived emergency unbind")
	}
	if n, _ := get(code); n == 200 {
		t.Fatal("still serving after unbind")
	}
}

func TestPreviewRejectsUnrelatedHTTPSPage(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("unrelated success page")) }))
	defer server.Close()
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())
	gateway := newPreviewGateway(LocalShare{LocalTarget: "127.0.0.1:5173"}, previewGrant{}, time.Now().Add(time.Hour))
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	if gateway.verify(ctx, server.URL, pool) {
		t.Fatal("unrelated HTTPS success accepted")
	}
}
