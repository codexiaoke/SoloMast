package appstore

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/devices"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

// Actor scopes every read and attributes each change.
type Actor struct {
	Workspace id.WorkspaceID
	User      id.UserID
	Name      string
}

// Revision preserves the original template alongside the owner-edited document.
type Revision struct {
	Revision                            int
	Author, CreatedAt, Compose, Secrets string
	Release                             Release
	Params                              map[string]string
}

// Instance distinguishes the concurrency generation from the configuration revision.
type Instance struct {
	ID, Name, DeviceID, SourceID, SourceName, App, State string
	Generation                                           int
	Locked                                               bool
	Current                                              Revision
}

// Index is the workspace owner view.
type Index struct {
	Sources   []Source
	Instances []Instance
	Devices   []devices.Host
}

// Change carries a catalog or instance operation.
type Change struct {
	Action, ID, Name, URL, Token, Catalog, SourceID, DeviceID, App, Version, Compose, Proof, Key string
	Params                                                                                       map[string]string
	Generation                                                                                   int
}

// Result never includes credentials unless explicitly revealing one key.
type Result struct {
	ID, State, Preview, Proof, Secret string
	Services, Ports, Volumes          []string
	History                           []Revision
}

// Store reserves work before device I/O and records its outcome separately.
type Store interface {
	Sources(context.Context, Actor) ([]Source, error)
	Source(context.Context, Actor, string, Source) error
	Instances(context.Context, Actor) ([]Instance, error)
	History(context.Context, Actor, string) ([]Revision, error)
	Reserve(context.Context, Actor, string, Instance) error
	Finish(context.Context, Actor, Instance, bool) error
}

// Fleet is the authenticated device transport.
type Fleet interface {
	List(context.Context, string) ([]devices.Host, error)
	Operate(context.Context, devices.Key, proto.Frame) (proto.Frame, error)
}

// Service coordinates catalog, device and storage operations.
type Service struct {
	Store  Store
	Fleet  Fleet
	Cipher *crypto.EnvelopeCipher
}

func (s *Service) sources(ctx context.Context, a Actor) ([]Source, error) {
	first, err := official()
	if err != nil {
		return nil, err
	}
	sources, err := s.Store.Sources(ctx, a)
	return append([]Source{first}, sources...), err
}

// List includes inactive devices so the owner can identify unavailable installations.
func (s *Service) List(ctx context.Context, a Actor) (Index, error) {
	var v Index
	var err error
	if v.Sources, err = s.sources(ctx, a); err != nil {
		return v, err
	}
	if v.Instances, err = s.Store.Instances(ctx, a); err != nil {
		return v, err
	}
	v.Devices, err = s.Fleet.List(ctx, a.Workspace.String())
	return v, err
}

func fetch(ctx context.Context, address, token string) ([]Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(address) > 2048 || len(token) > 4096 || strings.ContainsAny(token, "\r\n") {
		return nil, invalid()
	}
	port := 443
	if u.Port() != "" {
		port, err = strconv.Atoi(u.Port())
		if err != nil {
			return nil, invalid()
		}
	}
	ips, err := delivery.ValidateOutboundHost(ctx, u.Hostname(), port, delivery.OutboundPolicy{}, nil)
	if err != nil {
		return nil, apperr.InvalidArgument("APP_SOURCE_ADDRESS", "Use a public HTTPS catalog address.")
	}
	// Pin the validated address without changing TLS identity or forwarding the bearer.
	transport := &http.Transport{DialContext: func(c context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(c, network, net.JoinHostPort(ips[0].String(), strconv.Itoa(port)))
	}, DisableKeepAlives: true}
	client := http.Client{Timeout: 12 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, invalid()
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	failure := apperr.Conflict("APP_SOURCE_FETCH", "Check the index URL and read token.")
	if err != nil {
		return nil, failure
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return nil, failure
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	if err != nil {
		return nil, failure
	}
	return readCatalog(data)
}

func (s *Service) source(ctx context.Context, a Actor, c Change) (Result, error) {
	src := Source{ID: id.NewAppSource(), Name: strings.TrimSpace(c.Name), URL: c.URL, Kind: "local"}
	var err error
	if c.Action == "sync" || c.Action == "forget" {
		sources, e := s.Store.Sources(ctx, a)
		if e != nil {
			return Result{}, e
		}
		for _, item := range sources {
			if item.ID == c.ID {
				src = item
				break
			}
		}
		if src.ID != c.ID || src.Revision != c.Generation {
			return Result{}, Conflict()
		}
	}
	if !validName(src.Name) || strings.EqualFold(src.Name, "SoloMast") {
		return Result{}, invalid()
	}
	aad := a.Workspace.String() + ":source:" + src.ID
	switch c.Action {
	case "template":
		src.URL = ""
		r := Release{App: "custom", Name: src.Name, Category: "自定义", Version: "1.0", Compose: c.Compose}
		err = r.prepare()
		src.Releases = []Release{r}
	case "import":
		src.URL = ""
		src.Releases, err = readCatalog([]byte(c.Catalog))
	case "add", "sync":
		if src.URL == "" {
			return Result{}, invalid()
		}
		if c.Action == "add" {
			src.Kind = "public"
			if c.Token != "" {
				src.Kind = "private"
				src.Credential, err = s.Cipher.Encrypt(c.Token, aad)
			}
		} else if src.Credential != "" {
			c.Token, err = s.Cipher.Decrypt(src.Credential, aad)
		} else {
			c.Token = ""
		}
		if err == nil {
			src.Releases, err = fetch(ctx, src.URL, c.Token)
		}
	case "forget":
	default:
		return Result{}, invalid()
	}
	if err != nil {
		return Result{}, err
	}
	return Result{ID: src.ID}, s.Store.Source(ctx, a, c.Action, src)
}

func (s *Service) credentials(a Actor, i Instance) (map[string]string, error) {
	values := map[string]string{}
	if i.Current.Secrets != "" {
		plain, err := s.Cipher.Decrypt(i.Current.Secrets, a.Workspace.String()+":app:"+i.ID)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(plain), &values); err != nil {
			return nil, err
		}
	}
	return values, nil
}

// HasWebPort checks a published TCP port without decrypting application secrets.
func (s *Service) HasWebPort(ctx context.Context, a Actor, device, key, port string) (bool, error) {
	instances, err := s.Store.Instances(ctx, a)
	if err != nil {
		return false, err
	}
	for _, i := range instances {
		if i.ID != key || i.DeviceID != device || i.State != "running" {
			continue
		}
		plan, _, e := render(i.Current.Release, i.Current.Compose, i.Current.Params, nil)
		if e != nil {
			return false, e
		}
		for _, p := range plan.Ports {
			_, n, protoName := publishedPort(p)
			if n == port && protoName == "tcp" {
				return true, nil
			}
		}
	}
	return false, nil
}
