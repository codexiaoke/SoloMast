// Package notify defines the unified notification delivery contract implemented
// by built-in channels (Feishu, SMTP/Resend, Webhook) and external plugin proxies.
package notify

import "context"

// Message represents a redacted notification payload routed to a subscribed channel.
type Message struct {
	Title   string
	Body    string
	Level   string
	LinkURL string
}

// Adapter delivers notifications to an external channel.
type Adapter interface {
	ProviderID() string
	Send(ctx context.Context, msg Message) error
}
