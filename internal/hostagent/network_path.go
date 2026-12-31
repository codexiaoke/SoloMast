package hostagent

import (
	"context"
	"encoding/json"
	"io"
	"net/netip"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// NetworkPath describes a route to a single virtual destination, not application health.
type NetworkPath struct {
	State     string    `json:"state"`
	Hops      int       `json:"hops,omitempty"`
	Relay     string    `json:"relay,omitempty"`
	NextHopMS float64   `json:"nextHopMs,omitempty"`
	SampledAt time.Time `json:"sampledAt"`
	ChangedAt time.Time `json:"changedAt"`
}

type coreRoute struct {
	IPv4     string  `json:"ipv4"`
	Hostname string  `json:"hostname"`
	Hops     *int    `json:"path_len"`
	Next     string  `json:"next_hop_hostname"`
	Latency  float64 `json:"next_hop_lat"`
}

// EasyTier caps hostnames at 32 bytes. Preserve all UUID bits in a compact form.
func (g meshGrant) hostname() string { return strings.ReplaceAll(g.InstanceID, "-", "") }

func (g meshGrant) route(rows []coreRoute) NetworkPath {
	unknown := NetworkPath{State: "unknown"}
	dst, err := netip.ParseAddrPort(g.Destination)
	if err != nil {
		return unknown
	}
	self := false
	var target *coreRoute
	for k, r := range rows {
		if r.Hops == nil || *r.Hops < 0 {
			return unknown
		}
		if *r.Hops == 0 {
			if self || r.Hostname != g.hostname() || r.IPv4 != g.Address {
				return unknown
			}
			self = true
		}
		if r.IPv4 == "" {
			continue
		}
		p, e := netip.ParsePrefix(r.IPv4)
		if e != nil {
			return unknown
		}
		if p.Addr() == dst.Addr() {
			if target != nil {
				return unknown
			}
			target = &rows[k]
		}
	}
	if !self {
		return unknown
	}
	if target == nil {
		return NetworkPath{State: "unreachable"}
	}
	hops := *target.Hops
	if hops < 1 || hops > 255 || target.Next == "" || (hops == 1) != (target.Next == "DIRECT") {
		return unknown
	}
	path := NetworkPath{Hops: hops, State: "direct"}
	// The core uses zero for missing samples; path_latency is a routing cost.
	if target.Latency > 0 {
		path.NextHopMS = target.Latency
	}
	if hops > 1 {
		path.State = "relay"
		for _, name := range g.RelayIDs {
			if target.Next == "sm-"+name {
				path.Relay = name
				break
			}
		}
	}
	return path
}

func (g meshGrant) readPath(ctx context.Context, cli, rpc, dir string) NetworkPath {
	unknown := NetworkPath{State: "unknown"}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, "-p", rpc, "-i", g.InstanceID, "-o", "json", "--no-trunc", "route") //nolint:gosec // G204: The sibling CLI and loopback RPC are fixed by the daemon.
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir}
	stdout, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return unknown
	}
	const maxRoutes = 512 << 10
	data, err := io.ReadAll(io.LimitReader(stdout, maxRoutes+1))
	if err != nil || len(data) > maxRoutes {
		cancel()
	}
	var rows []coreRoute
	if cmd.Wait() != nil || err != nil || len(data) > maxRoutes || json.Unmarshal(data, &rows) != nil {
		return unknown
	}
	return g.route(rows)
}

func (p NetworkPath) observed(last *NetworkPath, now time.Time) *NetworkPath {
	p.SampledAt = now
	p.ChangedAt = now
	if last != nil && last.State == p.State && last.Hops == p.Hops && last.Relay == p.Relay {
		p.ChangedAt = last.ChangedAt
	}
	return &p
}

// Shutdown holds the share registry lock while waiting, so sampling publishes immutable snapshots without that lock.
func (s *LocalControlServer) watchPath(ctx context.Context, g meshGrant, rpc, dir string, done <-chan struct{}, sample *atomic.Pointer[NetworkPath]) {
	cli := filepath.Join(filepath.Dir(s.meshPath), "easytier-cli")
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		path := g.readPath(ctx, cli, rpc, dir)
		sample.Store(path.observed(sample.Load(), time.Now().UTC()))
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
		}
	}
}
