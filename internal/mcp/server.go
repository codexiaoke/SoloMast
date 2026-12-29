// Package mcp hosts the panel remote Streamable HTTP MCP gateway.
// Only explicitly authorized tools are registered; management endpoints are
// never auto-exposed as MCP tools.
package mcp

import (
	"encoding/json"
	"net/http"
)

// Gateway serves explicitly registered remote MCP tools over Streamable HTTP.
type Gateway struct{}

// NewGateway constructs a remote MCP gateway with zero tools registered by default.
func NewGateway() *Gateway { return &Gateway{} }

// ServeHTTP responds with gateway capability metadata until M2 tool registration lands.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotImplemented)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code":    "MCP_NOT_CONFIGURED",
		"message": "Remote MCP tools are scheduled for M2.",
	})
}
