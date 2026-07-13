// Package resend implements email.Sender using the Resend HTTP API (official SDK).
package resend

import (
	"context"
	"fmt"
	"strings"

	resendapi "github.com/resend/resend-go/v3"

	"github.com/etkan/server/internal/shared/contracts/email"
)

// Sender sends email via Resend.
type Sender struct {
	client      *resendapi.Client
	defaultFrom string
}

// New constructs a Resend-backed Sender. defaultFrom is used when msg.From is empty.
func New(apiKey, defaultFrom string) *Sender {
	return &Sender{
		client:      resendapi.NewClient(strings.TrimSpace(apiKey)),
		defaultFrom: strings.TrimSpace(defaultFrom),
	}
}

var _ email.Sender = (*Sender)(nil)

// Send implements email.Sender.
func (s *Sender) Send(ctx context.Context, msg email.Message) (email.SendResult, error) {
	if len(msg.To) == 0 {
		return email.SendResult{}, fmt.Errorf("sending email via resend: at least one recipient is required")
	}
	if strings.TrimSpace(msg.Subject) == "" {
		return email.SendResult{}, fmt.Errorf("sending email via resend: subject is required")
	}
	if strings.TrimSpace(msg.HTML) == "" && strings.TrimSpace(msg.Text) == "" {
		return email.SendResult{}, fmt.Errorf("sending email via resend: html or text body is required")
	}

	from := strings.TrimSpace(msg.From)
	if from == "" {
		from = s.defaultFrom
	}
	if from == "" {
		return email.SendResult{}, fmt.Errorf("sending email via resend: from address is required (set message From or EMAIL_FROM_DEFAULT)")
	}

	req := &resendapi.SendEmailRequest{
		From:    from,
		To:      append([]string(nil), msg.To...),
		Subject: msg.Subject,
		Html:    msg.HTML,
		Text:    msg.Text,
	}
	if len(msg.ReplyTo) > 0 {
		req.ReplyTo = strings.Join(msg.ReplyTo, ", ")
	}
	if len(msg.Tags) > 0 {
		tags := make([]resendapi.Tag, 0, len(msg.Tags))
		for name, value := range msg.Tags {
			tags = append(tags, resendapi.Tag{Name: name, Value: value})
		}
		req.Tags = tags
	}

	sent, err := s.client.Emails.SendWithContext(ctx, req)
	if err != nil {
		return email.SendResult{}, fmt.Errorf("sending email via resend: %w", err)
	}
	if sent == nil {
		return email.SendResult{}, fmt.Errorf("sending email via resend: empty response")
	}
	return email.SendResult{ProviderID: sent.Id}, nil
}
