// Package clock defines an injectable time source so domain services and
// daemons can be tested deterministically without sleeping.
package clock

import "time"

// Clock provides the current wall-clock time in UTC.
type Clock interface {
	Now() time.Time
}

type realClock struct{}

// Real returns a Clock backed by time.Now().UTC().
func Real() Clock { return realClock{} }

func (realClock) Now() time.Time { return time.Now().UTC() }

// Fixed is a deterministic Clock for unit tests.
type Fixed struct {
	Current time.Time
}

// Now returns the configured UTC timestamp.
func (f Fixed) Now() time.Time { return f.Current.UTC() }
