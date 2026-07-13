// Package ses is a placeholder for future AWS SES integration.
package ses

import (
	"context"
	"errors"

	"github.com/etkan/server/internal/shared/contracts/email"
)

// Sender is not implemented yet; use provider "resend" or "noop".
type Sender struct{}

// New returns the SES blueprint sender.
func New() *Sender {
	return &Sender{}
}

var _ email.Sender = (*Sender)(nil)

// Send implements email.Sender.
func (*Sender) Send(_ context.Context, _ email.Message) (email.SendResult, error) {
	return email.SendResult{}, errors.New("ses email provider not implemented")
}
