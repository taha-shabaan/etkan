package migrations

import "embed"

// FS embeds all SQL migration files so etkan-api can optionally auto-migrate at boot.
//
//go:embed *.sql
var FS embed.FS
