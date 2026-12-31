// Package deviceproto defines the bounded messages shared by the panel and host binaries.
package deviceproto

import (
	"context"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Invitation pins the private endpoint before a device sends any credential.
type Invitation struct {
	Address   string `json:"address"`
	Workspace string `json:"workspace"`
	Token     string `json:"token"`
	Root      []byte `json:"root"`
}

// Enrollment contains only the public half of a locally generated key.
type Enrollment struct {
	Workspace string `json:"workspace"`
	Token     string `json:"token"`
	Public    []byte `json:"public"`
}

// Sample keeps network deltas and resource utilization on the same clock.
type Sample struct {
	At     int64   `json:"at"`
	CPU    float64 `json:"cpu"`
	Memory float64 `json:"memory"`
	Rx     int64   `json:"rx"`
	Tx     int64   `json:"tx"`
}

// Snapshot excludes device identity, which always comes from the authenticated connection.
type Snapshot struct {
	Host           string      `json:"host"`
	System         string      `json:"system"`
	Arch           string      `json:"arch"`
	Cores          int         `json:"cores"`
	Uptime         int         `json:"uptime"`
	CPU            float64     `json:"cpu"`
	Memory         int64       `json:"memory"`
	Available      int64       `json:"available"`
	Swap           int64       `json:"swap,omitempty"`
	SwapFree       int64       `json:"swapFree,omitempty"`
	Load           *[3]float64 `json:"load,omitempty"`
	IO             *[2]int64   `json:"io,omitempty"`
	Disk           int64       `json:"disk"`
	Free           int64       `json:"free"`
	Rx             int64       `json:"rx"`
	Tx             int64       `json:"tx"`
	Addresses      []string    `json:"addresses"`
	Paused         bool        `json:"paused"`
	RelayInstall   bool        `json:"relayInstall,omitempty"`
	Apps           bool        `json:"apps,omitempty"`
	Docker         bool        `json:"docker,omitempty"`
	RootAccess     bool        `json:"rootAccess,omitempty"`
	HostingMode    string      `json:"hostingMode,omitempty"`
	RestrictedRoot string      `json:"restrictedRoot,omitempty"`
	Terminal       bool        `json:"terminal"`
	Samples        []Sample    `json:"samples"`
}

// Row carries one tabular item and its device-side action capability.
type Row struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Detail      string `json:"detail"`
	Extra       string `json:"extra"`
	Permissions string `json:"permissions,omitempty"`
	ReadOnly    bool   `json:"readOnly,omitempty"`
	Allowed     bool   `json:"allowed"`
}

// Frame multiplexes heartbeats, finite operations and interactive terminal streams.
type Frame struct {
	Kind        string    `json:"kind"`
	ID          string    `json:"id,omitempty"`
	Snapshot    *Snapshot `json:"snapshot,omitempty"`
	RootAccess  bool      `json:"rootAccess,omitempty"`
	Action      string    `json:"action,omitempty"`
	Target      string    `json:"target,omitempty"`
	Destination string    `json:"destination,omitempty"`
	Writable    *bool     `json:"writable,omitempty"`
	Payload     string    `json:"payload,omitempty"`
	Revision    string    `json:"revision,omitempty"`
	Content     string    `json:"content,omitempty"`
	Rows        []Row     `json:"rows,omitempty"`
	Error       string    `json:"error,omitempty"`
	Data        []byte    `json:"data,omitempty"`
	Cols        uint16    `json:"cols,omitempty"`
	Lines       uint16    `json:"lines,omitempty"`
}

// Send limits blocked writes so a disconnected peer cannot retain local resources.
func Send(ctx context.Context, c *websocket.Conn, f Frame) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return wsjson.Write(ctx, c, f)
}
