package pgstore

import (
	"testing"
	"time"
)

func TestUTCPeriodEnd(t *testing.T) {
	for _, tc := range []struct{ day, period, want string }{
		{"2028-02-28", "day", "2028-02-29"},
		{"2028-02-28", "month", "2028-03-01"},
		{"2026-12-31", "month", "2027-01-01"},
		{"2026-12-31", "day", "2027-01-01"},
	} {
		day, err := time.Parse(time.DateOnly, tc.day)
		if err != nil {
			t.Fatal(err)
		}
		if got := periodEnd(day.In(time.FixedZone("west", -8*3600)), tc.period); got.Format(time.DateOnly) != tc.want || got.Location() != time.UTC {
			t.Fatalf("%s %s: got %v", tc.day, tc.period, got)
		}
	}
}
