package clock

import "time"

// Clock abstracts time access for testability.
type Clock interface {
	Now() time.Time
}
