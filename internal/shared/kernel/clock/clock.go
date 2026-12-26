package clock

import "time"

var nowFn = func() time.Time { return time.Now() }

// NowMillis returns the current Unix time in milliseconds.
func NowMillis() int64 { return nowFn().UnixMilli() }

// SetForTest allows tests to inject a fixed clock.
func SetForTest(fn func() time.Time) { nowFn = fn }
