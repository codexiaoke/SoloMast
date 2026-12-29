// Package dns defines the unified DNS provider interface implemented by both
// built-in adapters (Cloudflare, Aliyun DNS) and out-of-process plugin proxies.
package dns

import "context"

// Record represents a normalized DNS record managed through a service connection.
type Record struct {
	ID    string
	Type  string
	Name  string
	Value string
	TTL   int
}

// Adapter abstracts vendor-specific DNS APIs behind a single domain contract.
type Adapter interface {
	ProviderID() string
	ListRecords(ctx context.Context, zone string) ([]Record, error)
	UpsertRecord(ctx context.Context, zone string, rec Record) (Record, error)
	DeleteRecord(ctx context.Context, zone, recordID string) error
}
