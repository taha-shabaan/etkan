// Package email wires outbound email providers (Resend, noop, future SES).
package email

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/etkan/server/internal/infrastructure/email/noop"
	"github.com/etkan/server/internal/infrastructure/email/resend"
	"github.com/etkan/server/internal/infrastructure/email/ses"
	"github.com/etkan/server/internal/platform/app/config"
	mail "github.com/etkan/server/internal/shared/contracts/email"
)

// NewSender builds a mail.Sender from application configuration.
func NewSender(cfg *config.EmailConfig, logger *slog.Logger) (mail.Sender, error) {
	if cfg == nil {
		return nil, fmt.Errorf("email config is nil")
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	switch provider {
	case "", "noop":
		return noop.New(logger), nil
	case "resend":
		key := strings.TrimSpace(cfg.Resend.APIKey)
		if key == "" {
			return nil, fmt.Errorf("email provider resend: RESEND_API_KEY is required")
		}
		return resend.New(key, cfg.FromDefault), nil
	case "ses":
		return ses.New(), nil
	default:
		return nil, fmt.Errorf("unknown email provider %q", cfg.Provider)
	}
}
