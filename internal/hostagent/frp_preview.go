package hostagent

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"solomast/internal/platform/webspec"
)

// The local owner provisions each port separately. IPC callers can select only
// an approved port, never a binary, a configuration path, or an upstream host.
type previewGrant struct {
	PanelURL       string    `json:"panelUrl"`
	Port           int       `json:"port"`
	Server         string    `json:"server"`
	ServerPort     int       `json:"serverPort"`
	Token          string    `json:"token"`
	PublicURL      string    `json:"publicUrl"`
	TrustedCA      string    `json:"trustedCa"`
	AccessCodeHash string    `json:"accessCodeHash"`
	ValidUntil     time.Time `json:"validUntil"`
}

type previewRun struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func readPrivateProfile(stateDir, name string, dst any) error {
	if stateDir == "" {
		return errors.New("missing device state")
	}
	root, err := os.OpenRoot(stateDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(filepath.Join("network-grants", name))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 64<<10 {
		return errors.New("expected a private profile")
	}
	d := json.NewDecoder(io.LimitReader(f, 64<<10))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		return errors.New("invalid profile")
	}
	return nil
}

func (g previewGrant) valid(port int, panel string, expires time.Time) bool {
	u, err := url.Parse(g.PublicURL)
	digest, e := hex.DecodeString(g.AccessCodeHash)
	return err == nil && u.Scheme == "https" && u.Host != "" && webspec.Hostname(u.Hostname()) &&
		g.PublicURL == "https://"+u.Host && g.PanelURL == panel && panel != "" &&
		g.Port == port && g.ServerPort > 0 && g.ServerPort <= 65535 && webspec.Hostname(g.Server) &&
		len(g.Token) >= 16 && !strings.Contains(g.Token, "{{") && e == nil && len(digest) == sha256.Size && !expires.After(g.ValidUntil)
}

func (g previewGrant) config(dir, id, socket string) (string, *x509.CertPool, error) {
	u, err := url.Parse(g.PublicURL)
	if err != nil {
		return "", nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(g.TrustedCA)) {
		return "", nil, errors.New("missing trust anchor")
	}
	ca := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(ca, []byte(g.TrustedCA), 0600); err != nil {
		return "", nil, err
	}
	cfg := map[string]any{
		"serverAddr": g.Server, "serverPort": g.ServerPort, "loginFailExit": true,
		"auth":      map[string]string{"method": "token", "token": g.Token},
		"transport": map[string]any{"tls": map[string]any{"enable": true, "trustedCaFile": ca, "serverName": g.Server}},
		"proxies": []map[string]any{{
			"name": id, "type": "http", "customDomains": []string{u.Hostname()},
			"plugin": map[string]string{"type": "unix_domain_socket", "unixPath": socket},
		}},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "frpc.json")
	return path, roots, os.WriteFile(path, data, 0600)
}

type previewGateway struct {
	enabled     atomic.Bool
	path, proof string
	expires     time.Time
	digest      []byte
	target      *url.URL
	proxy       *httputil.ReverseProxy
}

func newPreviewGateway(share LocalShare, grant previewGrant, expires time.Time) *previewGateway {
	u := &url.URL{Scheme: "http", Host: share.LocalTarget}
	digest, _ := hex.DecodeString(grant.AccessCodeHash)
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(u)
			r.Out.Header.Del("Authorization")
			r.Out.Header.Del("Proxy-Authorization")
			r.Out.Header.Del("X-Real-IP")
		},
		Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext, DisableKeepAlives: true, ResponseHeaderTimeout: 30 * time.Second},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Service unavailable", http.StatusBadGateway)
		},
	}
	return &previewGateway{path: "/.well-known/solomast-preview/" + randomHex(16), proof: randomHex(32), digest: digest, target: u, expires: expires, proxy: proxy}
}

func (p *previewGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !time.Now().Before(p.expires) {
		http.Error(w, "Expired", http.StatusGone)
		return
	}
	if !p.enabled.Load() {
		if r.Method == http.MethodGet && r.URL.Path == p.path {
			// A TCP accept alone does not prove the approved port serves HTTP.
			req, err := http.NewRequestWithContext(r.Context(), http.MethodHead, p.target.String(), nil)
			if err != nil {
				http.Error(w, "Not ready", http.StatusServiceUnavailable)
				return
			}
			client := &http.Client{Timeout: time.Second, Transport: p.proxy.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			res, err := client.Do(req) //nolint:gosec // G704: The only destination is a fixed loopback port from the approved profile.
			if err == nil {
				_ = res.Body.Close()
				if res.StatusCode >= 500 {
					http.Error(w, "Not ready", http.StatusServiceUnavailable)
					return
				}
				_, _ = io.WriteString(w, p.proof)
				return
			}
		}
		http.Error(w, "Not ready", http.StatusServiceUnavailable)
		return
	}
	user, code, ok := r.BasicAuth()
	digest := sha256.Sum256([]byte(code))
	if !ok || len(code) < 24 || user != "preview" || subtle.ConstantTimeCompare(digest[:], p.digest) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="SoloMast preview"`)
		http.Error(w, "Access required", http.StatusUnauthorized)
		return
	}
	p.proxy.ServeHTTP(w, r)
}

func (p *previewGateway) verify(ctx context.Context, base string, roots *x509.CertPool) bool {
	client := &http.Client{
		Timeout:       1500 * time.Millisecond,
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+p.path, nil)
			if err != nil {
				return false
			}
			res, err := client.Do(req) //nolint:gosec // G704: Only an owner-provisioned HTTPS origin with a pinned CA is used, without redirects.
			if err != nil {
				continue
			}
			body, e := io.ReadAll(io.LimitReader(res.Body, 128))
			_ = res.Body.Close()
			if res.StatusCode == 200 && e == nil && string(body) == p.proof {
				return true
			}
		}
	}
}

func (s *LocalControlServer) publish(ctx context.Context, share LocalShare, port int, expires time.Time) (LocalShare, error) {
	s.mu.Lock()
	panel, epoch := s.panelURL, s.grantEpoch
	s.mu.Unlock()
	var grant previewGrant
	if readPrivateProfile(s.stateDir, fmt.Sprintf("preview-%d.json", port), &grant) != nil || !grant.valid(port, panel, expires) {
		return share, errors.New("no valid private preview grant for this panel, port and lifetime")
	}
	s.mu.Lock()
	if s.hostRole == HostRoleClientOnly || epoch != s.grantEpoch || panel != s.panelURL || s.closed || s.frpcPath == "" {
		s.mu.Unlock()
		return share, errors.New("enable the local development channel first")
	}
	for _, v := range s.shares {
		if v.run != nil && v.LocalTarget == share.LocalTarget {
			s.mu.Unlock()
			return share, errors.New("this port is already being published")
		}
	}
	// Keep the share alive after the caller disconnects, bounded by the grant and daemon lifecycle.
	life, cancel := context.WithDeadline(context.Background(), expires)
	run := &previewRun{cancel: cancel, done: make(chan struct{})}
	share.run = run
	s.shares[share.ID] = share
	s.mu.Unlock()
	ready := make(chan struct{}, 1)
	go func() {
		defer s.stopShare(share.ID)
		defer close(run.done)
		defer cancel()
		s.runPreview(life, share, grant, expires, ready)
	}()
	select {
	case <-ctx.Done():
	case <-run.done:
	case <-ready:
		s.mu.Lock()
		current, ok := s.shares[share.ID]
		if ok && current.run == run && life.Err() == nil && ctx.Err() == nil {
			current.PublicURL = &grant.PublicURL
			s.shares[share.ID] = current
			s.mu.Unlock()
			return current, nil
		}
		s.mu.Unlock()
	}
	cancel()
	<-run.done
	return share, errors.New("unable to verify the HTTPS route, frpc or local service")
}

func (s *LocalControlServer) runPreview(ctx context.Context, share LocalShare, g previewGrant, end time.Time, ready chan<- struct{}) {
	dir, err := os.MkdirTemp("", "sm-preview-")
	if err != nil {
		return
	}
	defer func() { _ = os.RemoveAll(dir) }()
	socket := filepath.Join(dir, "p.sock")
	config, roots, err := g.config(dir, share.ID, socket)
	if err != nil {
		return
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "unix", socket)
	if err != nil {
		return
	}
	gate := newPreviewGateway(share, g, end)
	server := http.Server{Handler: gate, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	exited := make(chan struct{})
	go func() { defer close(exited); _ = server.Serve(ln) }()
	defer func() { _ = server.Close(); <-exited }()
	cmd := exec.CommandContext(ctx, s.frpcPath, "-c", config) //nolint:gosec // G204: The installed sibling binary and private generated configuration are never supplied via IPC.
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir}
	if cmd.Start() != nil {
		return
	}
	check, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	reaped := make(chan struct{})
	go func() { _ = cmd.Wait(); close(reaped); stop() }()
	if gate.verify(check, g.PublicURL, roots) {
		// frpc has loaded its configuration. Do not retain its credential in the temporary directory.
		_ = os.Remove(config)
		gate.enabled.Store(true)
		ready <- struct{}{}
		select {
		case <-reaped:
			return
		case <-exited:
		case <-ctx.Done():
		}
	}
	_ = cmd.Process.Kill()
	<-reaped
}
