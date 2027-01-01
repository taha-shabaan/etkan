// Package pagination provides cursor and offset-based pagination support.
package pagination

// Pagination limits.
const (
	DefaultLimit = 20
	MaxLimit     = 100
)

func effectiveLimit(limit int) int {
	if limit <= 0 || limit > MaxLimit {
		return DefaultLimit
	}
	return limit
}

// CursorRequest represents a cursor-based pagination request.
type CursorRequest struct {
	Cursor string
	Limit  int
}

// EffectiveLimit returns the sanitized limit value.
func (r CursorRequest) EffectiveLimit() int {
	return effectiveLimit(r.Limit)
}

// OffsetRequest represents an offset-based pagination request.
type OffsetRequest struct {
	Page  int
	Limit int
}

// EffectiveLimit returns the sanitized limit value.
func (r OffsetRequest) EffectiveLimit() int {
	return effectiveLimit(r.Limit)
}

// Offset calculates the database offset for the current page.
func (r OffsetRequest) Offset() int {
	page := r.Page
	if page < 1 {
		page = 1
	}
	return (page - 1) * r.EffectiveLimit()
}

// Response carries pagination metadata alongside query results.
type Response struct {
	Total      int64  `json:"total"`
	HasMore    bool   `json:"has_more"`
	NextCursor string `json:"next_cursor,omitempty"`
}
