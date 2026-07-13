package domain

import "time"

type Organization struct {
	ID        string
	Name      string
	Slug      string
	Plan      string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}
