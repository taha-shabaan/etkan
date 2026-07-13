package domain

import "time"

type Session struct {
	ID          string
	UserID      string
	OrgID       string
	RefreshHash string
	ExpiresAt   time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
	LastUsedAt  *time.Time
}
