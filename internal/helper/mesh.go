//go:build darwin || windows

package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/google/uuid"

	"solomast/internal/platform/meshspec"
)

type meshService struct {
	base   string
	owner  string
	mu     sync.Mutex
	active map[netip.Prefix]bool
}

func approvedFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 65536 || !privateFile(path, info) {
		return nil, ErrActionNotAllowed
	}
	return os.ReadFile(path) //nolint:gosec // G304: Both directory and UUID file names are controlled by the service.
}

func (s *meshService) approved(req meshspec.TunnelRequest) (meshspec.Grant, bool) {
	var g meshspec.Grant
	key, err := uuid.Parse(req.Instance)
	if err != nil || key == uuid.Nil || key.String() != req.Instance {
		return g, false
	}
	raw, err := approvedFile(filepath.Join(s.base, "private", "mesh-"+req.Instance+".json"))
	if err != nil {
		return g, false
	}
	return parseApproval(raw, req)
}

func parseApproval(raw []byte, req meshspec.TunnelRequest) (meshspec.Grant, bool) {
	var g meshspec.Grant
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&g) != nil || dec.Decode(new(any)) != io.EOF || g.Request(req.P2P) != req || !g.Valid() || !g.AllowTun || !time.Now().Before(g.ValidUntil) || req.P2P && len(g.STUNServers) == 0 {
		return g, false
	}
	_, ok := g.TunnelPrefix()
	return g, ok
}

func (s *meshService) serve(ctx context.Context, ln net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	var group sync.WaitGroup
	defer group.Wait()
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	defer func() { _ = ln.Close() }()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		group.Go(func() {
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
			if !s.verifyAgent(ctx, conn) {
				return
			}
			s.session(ctx, conn)
		})
	}
}

func (s *meshService) session(ctx context.Context, conn net.Conn) {
	var message struct {
		meshspec.TunnelRequest
		Check *meshspec.TunnelRequest
	}
	dec := json.NewDecoder(io.LimitReader(conn, 512))
	dec.DisallowUnknownFields()
	if dec.Decode(&message) != nil {
		return
	}
	req := message.TunnelRequest
	// Never let a check, including a rejected or mixed request, reach the lease path.
	if message.Check != nil {
		if req == (meshspec.TunnelRequest{}) {
			_ = json.NewEncoder(conn).Encode(s.checkTunnel(*message.Check))
		}
		return
	}
	g, ok := s.approved(req)
	if !ok {
		return
	}
	p, _ := g.TunnelPrefix()
	prefix := p.Masked()
	// Serialize reservations across all copies of the device agent, including a process restart.
	s.mu.Lock()
	if s.active[prefix] {
		s.mu.Unlock()
		return
	}
	if s.active == nil {
		s.active = map[netip.Prefix]bool{}
	}
	s.active[prefix] = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.active, prefix); s.mu.Unlock() }()
	_ = conn.SetDeadline(time.Time{})
	life, cancel := context.WithDeadline(ctx, g.ValidUntil)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		var stop [1]byte
		_, _ = conn.Read(stop[:])
		cancel()
	}()
	defer func() { cancel(); _ = conn.Close(); <-closed }()
	s.runCore(life, g, req, func(name string) bool {
		_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
		return json.NewEncoder(conn).Encode(name) == nil
	})
}

func (s *meshService) checkTunnel(req meshspec.TunnelRequest) meshspec.TunnelStatus {
	g, ok := s.approved(req)
	if !ok {
		return meshspec.TunnelNoApproval
	}
	p, _ := g.TunnelPrefix()
	s.mu.Lock()
	busy := s.active[p.Masked()]
	s.mu.Unlock()
	if busy {
		return meshspec.TunnelBusy
	}
	core, err := os.Lstat(filepath.Join(s.base, meshCoreName))
	if err != nil || !core.Mode().IsRegular() || runtime.GOOS != "windows" && core.Mode().Perm()&0111 == 0 {
		return meshspec.TunnelNoCore
	}
	if runtime.GOOS == "windows" {
		if dll, err := os.Lstat(filepath.Join(s.base, "wintun.dll")); err != nil || !dll.Mode().IsRegular() {
			return meshspec.TunnelNoDevice
		}
	}
	_, status := meshspec.InspectInterfaces(g)
	return status
}
