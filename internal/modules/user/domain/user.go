package domain

import "time"

type User struct {
	ID           string
	OrgID        string
	Email        string
	PasswordHash string
	FirstName    string
	LastName     string
	Status       string
	Role         string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
