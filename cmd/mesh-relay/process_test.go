package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"solomast/internal/mesh"
)

func TestRelayPrivateConfigAndPortOwnership(t *testing.T) {
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	key := filepath.Join(t.TempDir(), "relay.key")
	p := relayProcess{ctx: t.Context(), secretFile: key, issuer: mesh.Issuer{Peer: "tcp://127.0.0.1:11001", Network: "home"}, slot: mesh.Relay{ID: "east", Listen: l.Addr().String()}}
	if err := os.WriteFile(key, []byte("test-network-key-material\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(key, 0640); err != nil {
		t.Fatal(err)
	}
	if _, err := p.config(); err == nil {
		t.Fatal("accepted a group-readable network secret")
	}
	if err := os.Chmod(key, 0600); err != nil {
		t.Fatal(err)
	}
	data, err := p.config()
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Flags     map[string]any      `toml:"flags"`
		Peers     []map[string]string `toml:"peer"`
		Listeners []string            `toml:"listeners"`
	}
	if toml.Unmarshal(data, &cfg) != nil || cfg.Flags["private_mode"] != true || cfg.Flags["relay_network_whitelist"] != "" || cfg.Flags["disable_upnp"] != true || cfg.Flags["no_tun"] != true || len(cfg.Listeners) != 1 || cfg.Listeners[0] != "tcp://"+p.slot.Listen || len(cfg.Peers) != 1 || cfg.Peers[0]["uri"] != p.issuer.Peer {
		t.Fatal("unexpected relay scope")
	}
	if p.apply(true) != "failed" || p.dir != "" || p.cmd != nil || p.apply(false) != "stopped" {
		t.Fatal("external listener counted as a running core")
	}
}
