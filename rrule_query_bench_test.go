package rrule

import (
	"testing"
	"time"
)

// Benchmarks for AfterN, Count and Contains (kentonium3/rrule-go#42, #43, #44). Each method is
// measured beside the composition it replaces, on the same schedule:
//
//	AfterN50 against MatchedWalk50 (one walk collecting 50) and AfterChain50 (50 After calls);
//	Contains against After (After(t, true));
//	Count against Drain (iterating without keeping) and AllLen (len(All())), at 100 and 10,000.
func BenchmarkQueries(b *testing.B) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		b.Fatal(err)
	}
	start := time.Date(2027, 1, 4, 9, 0, 0, 0, ny)
	rule := func(count int) *RRule {
		r, err := NewRRule(ROption{Freq: DAILY, Dtstart: start, Count: count})
		if err != nil {
			b.Fatal(err)
		}
		return r
	}
	set := func(r *RRule) *Set {
		s := &Set{}
		s.RRule(r)
		for k := 0; k < 20; k++ {
			s.RDate(start.AddDate(0, 0, 37*k+3).Add(3 * time.Hour))
			s.ExDate(start.AddDate(0, 0, 41*k+5))
		}
		return s
	}
	type schedule struct {
		name     string
		iterator func() Next
		all      func() []time.Time
		after    func(time.Time, bool) time.Time
		afterN   func(time.Time, int, bool) []time.Time
		contains func(time.Time) bool
		count    func() (int, error)
	}
	forRule := func(name string, r *RRule) schedule {
		return schedule{name, r.Iterator, r.All, r.After, r.AfterN, r.Contains, r.Count}
	}
	forSet := func(name string, s *Set) schedule {
		return schedule{name, func() Next { return s.Iterator() }, s.All, s.After, s.AfterN, s.Contains, s.Count}
	}
	long, short := rule(10000), rule(100)
	for _, s := range []struct {
		big, small schedule
	}{
		{forRule("rule", long), forRule("rule", short)},
		{forSet("set", set(long)), forSet("set", set(short))},
	} {
		s := s
		t := s.big.all()[500]
		b.Run(s.big.name+"/AfterN50", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if len(s.big.afterN(t, 50, false)) != 50 {
					b.Fatal("short")
				}
			}
		})
		b.Run(s.big.name+"/MatchedWalk50", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				next := s.big.iterator()
				result := make([]time.Time, 0, 50)
				for len(result) < 50 {
					v, ok := next()
					if !ok {
						break
					}
					if len(result) == 0 && !v.After(t) {
						continue
					}
					result = append(result, v)
				}
				if len(result) != 50 {
					b.Fatal("short")
				}
			}
		})
		b.Run(s.big.name+"/AfterChain50", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				v := t
				for k := 0; k < 50; k++ {
					v = s.big.after(v, false)
				}
			}
		})
		b.Run(s.big.name+"/Contains", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if !s.big.contains(t) {
					b.Fatal("not contained")
				}
			}
		})
		b.Run(s.big.name+"/After", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if !s.big.after(t, true).Equal(t) {
					b.Fatal("not found")
				}
			}
		})
		for _, sized := range []struct {
			n string
			s schedule
		}{{"100", s.small}, {"10000", s.big}} {
			sized := sized
			b.Run(s.big.name+"/Count"+sized.n, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, err := sized.s.count(); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run(s.big.name+"/Drain"+sized.n, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					next := sized.s.iterator()
					for {
						if _, ok := next(); !ok {
							break
						}
					}
				}
			})
			b.Run(s.big.name+"/AllLen"+sized.n, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					_ = len(sized.s.all())
				}
			})
		}
	}
}
