package hostagent

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"golang.org/x/sync/errgroup"

	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

// Daemon owns the device key and one reconnecting outbound session.
type Daemon struct {
	logger     *slog.Logger
	policies   *PolicyStore
	state      string
	online     atomic.Bool
	autoEnroll bool
}

// NewDaemon keeps private identity separate from the shared file area.
func NewDaemon(logger *slog.Logger, policies *PolicyStore) *Daemon {
	return &Daemon{logger: logger, policies: policies, state: os.Getenv("STATE_DIRECTORY"), autoEnroll: true}
}

type identity struct {
	Address     string
	Root        []byte
	Key         ed25519.PrivateKey
	Certificate []byte
}

// InstallerGateway validates the pairing destination before local consent without printing credentials.
func InstallerGateway(source io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(source, 4097))
	if err != nil || len(raw) > 4096 {
		return "", errors.New("invalid invitation size")
	}
	inv, err := decodeInvitation(string(raw))
	if err != nil || len(inv.Token) < 32 || !regexp.MustCompile(`^[a-zA-Z0-9.-]+:18443$`).MatchString(inv.Address) {
		return "", errors.New("invalid device invitation")
	}
	if _, err := id.ParseWorkspace(inv.Workspace); err != nil {
		return "", errors.New("invalid invitation workspace")
	}
	return inv.Address, nil
}

// IdentitySummary verifies a staged identity before the installer asks for local consent.
// The operator must compare the issuer fingerprint against the trusted panel.
func IdentitySummary(source io.Reader) (string, error) {
	invalid := errors.New("invalid or expired device identity")
	raw, err := io.ReadAll(io.LimitReader(source, 32769))
	var i identity
	if err != nil || len(raw) > 32768 || json.Unmarshal(raw, &i) != nil || len(i.Key) != ed25519.PrivateKeySize {
		return "", invalid
	}
	host, port, err := net.SplitHostPort(i.Address)
	if err != nil || port != "18443" || host == "" || strings.ContainsAny(host, "/@?#") || strings.IndexFunc(host, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		return "", invalid
	}
	issuer, err := x509.ParseCertificate(i.Root)
	if err != nil || !issuer.IsCA {
		return "", invalid
	}
	cert, err := x509.ParseCertificate(i.Certificate)
	if err != nil || cert.IsCA || len(cert.Subject.Organization) != 1 {
		return "", invalid
	}
	pub, ok := cert.PublicKey.(ed25519.PublicKey)
	if !ok || !ed25519.NewKeyFromSeed(i.Key.Seed()).Equal(i.Key) || !pub.Equal(i.Key.Public()) {
		return "", invalid
	}
	device, err := id.ParseDevice(cert.Subject.CommonName)
	if err != nil {
		return "", invalid
	}
	if _, err := id.ParseWorkspace(cert.Subject.Organization[0]); err != nil {
		return "", invalid
	}
	roots := x509.NewCertPool()
	roots.AddCert(issuer)
	if _, err = cert.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		return "", invalid
	}
	fingerprint := strings.ReplaceAll(fmt.Sprintf("% X", sha256.Sum256(i.Root)), " ", ":")
	return fmt.Sprintf("Gateway: %s\nDevice ID: %s\nCA SHA-256: %s", i.Address, device.String(), fingerprint), nil
}

func (i identity) client() (*http.Client, error) {
	root, err := x509.ParseCertificate(i.Root)
	if err != nil {
		return nil, err
	}
	if _, _, err := net.SplitHostPort(i.Address); err != nil || strings.ContainsAny(i.Address, "/@?#") {
		return nil, errors.New("invalid gateway")
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	cfg := &tls.Config{RootCAs: roots, ServerName: "device.solomast.internal", MinVersion: tls.VersionTLS13}
	if len(i.Certificate) > 0 {
		if len(i.Key) != ed25519.PrivateKeySize {
			return nil, errors.New("invalid device identity")
		}
		cfg.Certificates = []tls.Certificate{{Certificate: [][]byte{i.Certificate}, PrivateKey: i.Key}}
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg, TLSHandshakeTimeout: 6 * time.Second, ResponseHeaderTimeout: 8 * time.Second}, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

func invitation() (proto.Invitation, error) {
	var inv proto.Invitation
	raw, err := os.ReadFile(os.Getenv("SOLOMAST_DEVICE_PAIR")) //nolint:gosec // Paths are supplied by the local service unit, never by a remote client.
	if err != nil {
		return inv, err
	}
	if path := os.Getenv("SOLOMAST_LOCAL_ROOT"); path != "" {
		data, err := os.ReadFile(path) //nolint:gosec // Paths are supplied by the local service unit, never by a remote client.
		if err != nil {
			return inv, err
		}
		block, _ := pem.Decode(data)
		if block == nil {
			return inv, errors.New("invalid trust anchor")
		}
		return proto.Invitation{Address: "127.0.0.1:18443", Token: strings.TrimSpace(string(raw)), Root: block.Bytes}, nil
	}
	return decodeInvitation(string(raw))
}

func decodeInvitation(code string) (proto.Invitation, error) {
	var inv proto.Invitation
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(code))
	if err != nil {
		return inv, err
	}
	err = json.Unmarshal(data, &inv)
	return inv, err
}

func enroll(ctx context.Context, inv proto.Invitation) (identity, error) {
	i := identity{Address: inv.Address, Root: inv.Root}
	client, err := i.client()
	if err != nil {
		return i, err
	}
	defer client.CloseIdleConnections()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return i, err
	}
	b, err := json.Marshal(proto.Enrollment{Public: pub, Workspace: inv.Workspace, Token: inv.Token})
	if err != nil {
		return i, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+i.Address+"/pair", bytes.NewReader(b))
	if err != nil {
		return i, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return i, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return i, errors.New("pairing declined")
	}
	i.Certificate, err = io.ReadAll(io.LimitReader(resp.Body, 8192))
	if err != nil {
		return i, err
	}
	leaf, err := x509.ParseCertificate(i.Certificate)
	if err != nil || !pub.Equal(leaf.PublicKey) {
		return i, errors.New("invalid device certificate")
	}
	i.Key = key
	return i, nil
}

func (d *Daemon) load(ctx context.Context) (identity, error) {
	path := filepath.Join(d.state, "identity.json")
	var i identity
	raw, err := os.ReadFile(path) //nolint:gosec // Paths are supplied by the local service unit, never by a remote client.
	if err == nil {
		err = json.Unmarshal(raw, &i)
		return i, err
	}
	if !d.autoEnroll || !errors.Is(err, os.ErrNotExist) {
		return i, err
	}
	inv, err := invitation()
	if err != nil {
		return i, err
	}
	i, err = enroll(ctx, inv)
	if err != nil {
		return i, err
	}
	return i, saveIdentity(d.state, i)
}

func saveIdentity(dir string, i identity) error {
	f, err := os.CreateTemp(dir, ".identity-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	err = json.NewEncoder(f).Encode(i)
	if closeErr := f.Close(); closeErr != nil {
		return closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, "identity.json"))
}

// Run retries transport loss without resetting a revoked identity or replaying actions.
func (d *Daemon) Run(ctx context.Context) error {
	return d.run(ctx, "")
}

func (d *Daemon) run(ctx context.Context, panel string) error {
	if d.state == "" {
		return errors.New("STATE_DIRECTORY is required")
	}
	for {
		i, err := d.load(ctx)
		if err == nil && panel != "" && !matchesPanel(i.Address, panel) {
			err = errors.New("paired gateway does not match the configured panel")
		}
		if err == nil {
			err = d.connect(ctx, i)
		}

		if err != nil && ctx.Err() == nil {
			d.logger.Warn("device disconnected; verify pairing and gateway")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(5 * time.Second):
		}
	}
}

func (d *Daemon) connect(ctx context.Context, i identity) error {
	client, err := i.client()
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	//nolint:bodyclose // WebSocket Dial consumes and closes the handshake response.
	c, _, err := websocket.Dial(ctx, "wss://"+i.Address+"/connect", &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		return err
	}
	defer func() { _ = c.CloseNow() }()
	d.online.Store(true)
	defer d.online.Store(false)
	c.SetReadLimit(2 << 20)
	d.logger.Info("device connected")
	group, ctx := errgroup.WithContext(ctx)
	var consoles sync.Map
	closeAll := func() { consoles.Range(func(_, v any) bool { conn, _ := v.(net.Conn); _ = conn.Close(); return true }) }
	group.Go(func() error {
		var collector sampler
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			snap := collector.collect()
			policy := d.policies.Load()
			snap.HostingMode = string(HostingModeRestricted)
			if policy.HostingMode == HostingModeFull {
				snap.HostingMode = string(HostingModeFull)
			} else {
				snap.RestrictedRoot = policy.restrictedRoot
			}
			snap.RootAccess = policy.administrative()
			snap.Paused = snap.Paused || paused() || policy.RemotePaused
			snap.Apps = policy.AllowApps && snap.RootAccess && !snap.Paused
			if _, err := os.Stat("/usr/bin/docker"); err == nil {
				snap.Docker = true
			}
			snap.Terminal = policy.AllowTerminal && policy.terminalAvailable() && !snap.Paused
			if !snap.Terminal {
				closeAll()
			}
			if err := proto.Send(ctx, c, proto.Frame{Kind: "snapshot", Snapshot: &snap}); err != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
			}
		}
	})
	jobs := make(chan proto.Frame, 8)
	// Image pulls must not block ordinary device operations.
	apps := make(chan proto.Frame, 1)
	for _, queue := range []chan proto.Frame{jobs, apps} {
		group.Go(func() error {
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case f := <-queue:
					res := proto.Frame{ID: f.ID, Kind: "result"}
					policy := d.policies.Load()
					// A valid panel command cannot claim another host's local grant.
					mismatch := false
					if f.Action == "relay" {
						cert, err := x509.ParseCertificate(i.Certificate)
						mismatch = err != nil || len(cert.Subject.Organization) != 1 || cert.Subject.Organization[0] != f.Content || cert.Subject.CommonName != f.Payload
					}
					if mismatch || ctx.Err() != nil || paused() || policy.RemotePaused || perform(ctx, f, &res, policy) != nil {
						res = proto.Frame{ID: f.ID, Kind: "result", Error: "rejected"}
					}
					if err := proto.Send(ctx, c, res); err != nil {
						return err
					}
				}
			}
		})
	}
	group.Go(func() error {
		defer closeAll()
		for {
			var f proto.Frame
			if err := wsjson.Read(ctx, c, &f); err != nil {
				return err
			}
			if f.Kind == "action" {
				queue := jobs
				if f.Action == "application" || f.Action == "hosting" || f.Action == "drift" || f.Action == "relay" {
					queue = apps
				}
				select {
				case queue <- f:
				default:
					// A burst of directory reads must not terminate unrelated PTYs.
					if err := proto.Send(ctx, c, proto.Frame{Kind: "result", ID: f.ID, Error: "busy"}); err != nil {
						return err
					}
				}
				continue
			}
			if f.Kind == "open" {
				policy := d.policies.Load()
				if policy.administrative() != f.RootAccess || !policy.AllowTerminal || policy.RemotePaused || paused() || !policy.terminalAvailable() {
					if err := proto.Send(ctx, c, proto.Frame{ID: f.ID, Kind: "close"}); err != nil {
						return err
					}
					continue
				}
				conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", policy.terminalPath())
				if err != nil {
					_ = proto.Send(ctx, c, proto.Frame{ID: f.ID, Kind: "close"})
					continue
				}
				consoles.Store(f.ID, conn)
				group.Go(func() error {
					defer consoles.Delete(f.ID)
					defer func() { _ = conn.Close() }()
					buf := make([]byte, 8192)
					for {
						n, err := conn.Read(buf)
						if n > 0 {
							if err := proto.Send(ctx, c, proto.Frame{ID: f.ID, Kind: "output", Data: buf[:n]}); err != nil {
								return err
							}
						}
						if err != nil {
							return proto.Send(ctx, c, proto.Frame{ID: f.ID, Kind: "close"})
						}
					}
				})
				continue
			}
			if v, ok := consoles.Load(f.ID); ok {
				conn, _ := v.(net.Conn)
				policy := d.policies.Load()
				if f.Kind != "input" || paused() || policy.RemotePaused || !policy.AllowTerminal || len(f.Data) > 32768 {
					_ = conn.Close()
					continue
				}
				_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
				if err := json.NewEncoder(conn).Encode(f); err != nil {
					_ = conn.Close()
				}
			}
		}
	})
	return group.Wait()
}

func (p PolicySnapshot) terminalPath() string {
	if p.administrative() {
		return "/run/solomast-root-terminal.sock"
	}
	return "/run/solomast-terminal.sock"
}

func (p PolicySnapshot) terminalAvailable() bool {
	info, err := os.Stat(p.terminalPath())
	return err == nil && info.Mode()&os.ModeSocket != 0
}
func paused() bool {
	_, err := os.Stat("/etc/solomast-device/paused")
	return !errors.Is(err, os.ErrNotExist)
}
