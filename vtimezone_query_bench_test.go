package rrule

import (
	"testing"
	"time"
)

// BenchmarkVTimezoneQueries times Between, After and All on a rule in a zone
// compiled from a VTIMEZONE (the Outlook shape of US Eastern time) and on the
// same rule in America/New_York (the target: at most 15% slower). Compare the
// two with
//
//	go test -run=^$ -bench=BenchmarkVTimezoneQueries -count=10 . > out.txt
//	benchstat -col /zone out.txt
func BenchmarkVTimezoneQueries(b *testing.B) {
	iana, err := time.LoadLocation("America/New_York")
	if err != nil {
		b.Skip(err)
	}
	compiled, err := ParseVTimezone(outlookEastern)
	if err != nil {
		b.Fatal(err)
	}
	for _, z := range []struct {
		name string
		loc  *time.Location
	}{{"compiled", compiled}, {"iana", iana}} {
		start := time.Date(2025, 3, 7, 9, 0, 0, 0, z.loc)
		open, err := NewRRule(ROption{Freq: DAILY, Dtstart: start, Byhour: []int{9, 17}})
		if err != nil {
			b.Fatal(err)
		}
		counted, err := NewRRule(ROption{Freq: DAILY, Dtstart: start, Count: 730})
		if err != nil {
			b.Fatal(err)
		}
		near := time.Date(2025, 10, 1, 0, 0, 0, 0, z.loc)
		far := time.Date(2045, 10, 1, 0, 0, 0, 0, z.loc)
		b.Run("Between-near/zone="+z.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = open.Between(near, near.AddDate(0, 3, 0), true)
			}
		})
		b.Run("Between-far/zone="+z.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = open.Between(far, far.AddDate(0, 3, 0), true)
			}
		})
		b.Run("After-near/zone="+z.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = open.After(near, false)
			}
		})
		b.Run("After-far/zone="+z.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = open.After(far, false)
			}
		})
		b.Run("All-730/zone="+z.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = counted.All()
			}
		})
	}
}
