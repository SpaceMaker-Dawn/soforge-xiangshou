package id

import "time"

// now is kept separate so tests can override time via clock injection if needed.
func now() time.Time { return time.Now() }
