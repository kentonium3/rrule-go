package rrule

import (
	"fmt"
	"testing"
	"time"
)

// Benchmarks for positioned queries (kentonium3/rrule-go#41). They use only
// the public API, so this file also runs unchanged in a v1.13.0 tree, and
// benchstat compares the two.
//
// BenchmarkNear holds the target shapes: a query with a one-month window, 1, 5
// and 20 years after DTSTART, in UTC and in New York. BenchmarkNearFallback
// times the queries that keep the full walk, which must cost no more than
// v1.13.0's plus 10%.

func nearBenchLocations(b *testing.B) []*time.Location {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		b.Skipf("tzdata zone America/New_York not available: %v", err)
	}
	return []*time.Location{time.UTC, ny}
}

func nearBenchName(loc *time.Location) string {
	if loc == time.UTC {
		return "UTC"
	}
	return "NewYork"
}

func nearBenchRule(b *testing.B, opt ROption) *RRule {
	r, err := NewRRule(opt)
	if err != nil {
		b.Fatal(err)
	}
	return r
}

func BenchmarkNear(b *testing.B) {
	shapes := []struct {
		name  string
		freq  Frequency
		set   bool
		after bool
	}{
		{"DAILY-Between", DAILY, false, false},
		{"HOURLY-Between", HOURLY, false, false},
		{"MINUTELY-Between", MINUTELY, false, false},
		{"Set-DAILY-Between", DAILY, true, false},
		{"Set-HOURLY-Between", HOURLY, true, false},
		{"DAILY-After", DAILY, false, true},
	}
	for _, shape := range shapes {
		for _, loc := range nearBenchLocations(b) {
			for _, years := range []int{1, 5, 20} {
				shape, loc, years := shape, loc, years
				b.Run(fmt.Sprintf("%s/%s/%dy", shape.name, nearBenchName(loc), years), func(b *testing.B) {
					r := nearBenchRule(b, ROption{Freq: shape.freq, Dtstart: time.Date(2006, 1, 1, 9, 0, 0, 0, loc)})
					from := time.Date(2006+years, 6, 1, 0, 0, 0, 0, loc)
					to := from.AddDate(0, 1, 0)
					var set *Set
					if shape.set {
						// An RDATE and an EXDATE in the rule's location.
						set = &Set{}
						set.RRule(r)
						set.RDate(from.AddDate(0, 0, 10).Add(3 * time.Hour))
						set.ExDate(from.AddDate(0, 0, 5).Add(9 * time.Hour))
					}
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						switch {
						case shape.set:
							set.Between(from, to, true)
						case shape.after:
							r.After(from, false)
						default:
							r.Between(from, to, true)
						}
					}
				})
			}
		}
	}
}

// BenchmarkNearFallback times Set queries that keep the full walk:
//   - S1: an otherwise eligible DAILY UTC rule, a one-month window 20 years
//     out, and an RDATE in the window in another location;
//   - EarlyExit: the same with a COUNT rule, which is not eligible, so the
//     query falls back at the eligibility check;
//   - Sparse: a never-matching DAILY rule (February 30) with UNTIL in 9999
//     and eight RDATEs in another location, so the walk scans to UNTIL.
func BenchmarkNearFallback(b *testing.B) {
	ny := nearBenchLocations(b)[1]
	start := time.Date(2006, 1, 1, 9, 0, 0, 0, time.UTC)
	from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, 0)
	b.Run("S1", func(b *testing.B) {
		set := &Set{}
		set.RRule(nearBenchRule(b, ROption{Freq: DAILY, Dtstart: start}))
		set.RDate(time.Date(2026, 6, 10, 12, 0, 0, 0, ny))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			set.Between(from, to, true)
		}
	})
	b.Run("EarlyExit", func(b *testing.B) {
		set := &Set{}
		set.RRule(nearBenchRule(b, ROption{Freq: DAILY, Dtstart: start, Count: 10000}))
		for m := 1; m <= 8; m++ {
			set.RDate(time.Date(2026, time.Month(m), 10, 12, 0, 0, 0, ny))
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			set.Between(from, to, true)
		}
	})
	b.Run("Sparse", func(b *testing.B) {
		set := &Set{}
		set.RRule(nearBenchRule(b, ROption{Freq: DAILY, Bymonth: []int{2}, Bymonthday: []int{30},
			Dtstart: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC),
			Until:   time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)}))
		other := time.FixedZone("plus3", 3*3600)
		for m := 1; m <= 8; m++ {
			set.RDate(time.Date(2002, time.Month(m), 10, 12, 0, 0, 0, other))
		}
		x := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			set.After(x, false)
		}
	})
}
