// Package pluginrpc implements the versioned local IPC transport (Unix domain
// socket / Windows named pipe) between the panel host and restricted external
// plugin subprocesses.
package pluginrpc

import "context"

// Client invokes versioned RPC methods exposed by a single restricted plugin process.
type Client interface {
	PluginID() string
	Ping(ctx context.Context) error
	Close() error
}
