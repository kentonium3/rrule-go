package rrule

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// A rule built with NewRRule(r.OrigOptions) shares r's option slices, so a
// write into one changes the other: both its String() and its occurrences,
// as in v1.12.2. Removing repeated BY values must not break that.
func TestSharedListWritesReachEvaluation(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		opt   ROption
		write func(o *ROption)
	}{
		{"bymonth", ROption{Freq: MONTHLY, Count: 2, Bymonth: []int{1, 1}}, func(o *ROption) { o.Bymonth[0] = 2 }},
		{"byyearday", ROption{Freq: YEARLY, Count: 2, Byyearday: []int{1, 1}}, func(o *ROption) { o.Byyearday[0] = 2 }},
		{"byweekno", ROption{Freq: YEARLY, Count: 2, Byweekno: []int{1, 1}, Byweekday: []Weekday{MO}}, func(o *ROption) { o.Byweekno[0] = 2 }},
		{"byeaster", ROption{Freq: YEARLY, Count: 2, Byeaster: []int{0, 0}}, func(o *ROption) { o.Byeaster[0] = 1 }},
		{"bysetpos", ROption{Freq: MONTHLY, Count: 2, Byweekday: []Weekday{MO, TU}, Bysetpos: []int{1, 1}}, func(o *ROption) { o.Bysetpos[0] = 2 }},
		{"byeaster-out-of-reach", ROption{Freq: YEARLY, Count: 2, Byeaster: []int{1000000, 1000000}}, func(o *ROption) { o.Byeaster[0] = 0 }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.opt.Dtstart = start
			r, err := NewRRule(c.opt)
			if err != nil {
				t.Fatal(err)
			}
			shared, err := NewRRule(r.OrigOptions)
			if err != nil {
				t.Fatal(err)
			}
			c.write(&shared.OrigOptions)
			fresh, err := StrToRRule(shared.String())
			if err != nil {
				t.Fatal(err)
			}
			for _, rule := range []*RRule{r, shared} {
				if !equalTimes(rule.All(), fresh.All()) {
					t.Fatalf("%s evaluates %v; its text %q gives %v", c.name, rule.All(), rule.String(), fresh.All())
				}
			}
		})
	}
}

// Removing repeats from a long list happens when an iterator is built; under a
// context it is charged, so a cancellation stops it.
func TestRepeatedListSetupIsCharged(t *testing.T) {
	many := strings.TrimSuffix(strings.Repeat("366,", 200000), ",")
	r := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYYEARDAY="+many+";COUNT=3")
	ctx, cancel := context.WithCancel(context.Background())
	sig := newStopSignal(ctx)
	polls := 0
	sig.hook = func(site string, forced bool) {
		if site == "dedupe" {
			polls++
			if polls == 2 {
				cancel()
			}
		}
	}
	next := r.newIteratorSignal(sig).nextContext
	if v, ok := next(); ok {
		t.Fatalf("got %v after a cancellation during setup", v)
	}
	if polls < 2 || !errors.Is(sig.errValue(), context.Canceled) {
		t.Fatalf("polls at dedupe = %d, err = %v; want the setup scan to poll and stop", polls, sig.errValue())
	}
	cancel()
}

// countOccurrences reports overflow instead of wrapping; exactly the limit is
// still a count.
func TestCountStopsAtLimit(t *testing.T) {
	stub := func(n int) Next {
		return func() (time.Time, bool) {
			if n == 0 {
				return time.Time{}, false
			}
			n--
			return time.Time{}, true
		}
	}
	for _, c := range []struct {
		values, limit, want int
		overflow            bool
	}{{4, 5, 4, false}, {5, 5, 5, false}, {6, 5, 0, true}} {
		got, err := countUpTo(stub(c.values), c.limit)
		if got != c.want || (err != nil) != c.overflow {
			t.Errorf("%d values, limit %d: got %d, %v", c.values, c.limit, got, err)
		}
		if c.overflow && !errors.Is(err, errCountOverflow) {
			t.Errorf("err = %v, want errCountOverflow", err)
		}
	}
}
