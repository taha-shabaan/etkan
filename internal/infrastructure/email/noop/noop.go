// Package noop implements email.Sender for development and tests (log only, no network).
package noop

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/etkan/server/internal/shared/contracts/email"
)

// Sender logs outbound messages and returns a synthetic provider id.
type Sender struct {
	logger *slog.Logger
}

// New returns a noop email sender.
func New(logger *slog.Logger) *Sender {
	return &Sender{logger: logger.With("component", "email.noop")}
}

var _ email.Sender = (*Sender)(nil)

// Send implements email.Sender.
func (s *Sender) Send(ctx context.Context, msg email.Message) (email.SendResult, error) {
	// Do not log addresses or subject text (PII); counts/flags only.
	s.logger.InfoContext(ctx, "email (noop): would send",
		"recipient_count", len(msg.To),
		"subject_len", len(msg.Subject),
		"has_from", msg.From != "",
		"has_html", msg.HTML != "",
		"has_text", msg.Text != "",
		"reply_to_count", len(msg.ReplyTo),
		"tag_count", len(msg.Tags),
	)
	return email.SendResult{ProviderID: "noop-" + uuid.NewString()}, nil
}
