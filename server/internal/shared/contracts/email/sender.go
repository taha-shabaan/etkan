// Package email defines the outbound email sending contract for modules and platform.
package email

import "context"

// Sender sends transactional email messages through a configured provider.
type Sender interface {
	Send(ctx context.Context, msg Message) (SendResult, error)
}

// Message is a minimal outbound email payload.
// From is optional when the implementation applies a configured default.
type Message struct {
	From    string
	To      []string
	Subject string
	HTML    string
	Text    string
	ReplyTo []string
	Tags    map[string]string
}

// SendResult is returned after a successful send attempt.
type SendResult struct {
	ProviderID string
}
