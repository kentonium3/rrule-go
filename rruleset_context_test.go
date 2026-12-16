package rrule

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func mustSet(tb testing.TB, s string) *Set {
	tb.Helper()
	set, err := StrToRRuleSet(s)
	if err != nil {
		tb.Fatalf("%s: %v", s, err)
	}
	return set
}

func ny(tb testing.TB) *time.Location {
	tb.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		tb.Fatal(err)
	}
	return loc
}

// an uncancelled IteratorContext yields exactly what
// Iterator yields, through RDATEs, EXDATEs and DATE EXDATEs.
func TestSetIteratorContextEqualsIterator(t *testing.T) {
	sets := []string{
		"DTSTART;TZID=America/New_York:20260301T090000\nRRULE:FREQ=DAILY;COUNT=5\nRDATE;TZID=America/New_York:20260302T120000,20260303T090000\nEXDATE;TZID=America/New_York:20260304T090000\nEXDATE;VALUE=DATE:20260305",
		"DTSTART:20260101T000000Z\nRDATE:20260103T000000Z,20260101T000000Z,20260102T000000Z",
		"DTSTART;TZID=Pacific/Apia:20111229T000000\nRRULE:FREQ=HOURLY;BYMINUTE=0,30;COUNT=80\nEXDATE;TZID=Pacific/Apia:20111229T010000",
	}
	for _, text := range sets {
		set := mustSet(t, text)
		want := drain(set.Iterator(), 1000)
		withCancel, cancel := context.WithCancel(context.Background())
		withDeadline, cancelDeadline := context.WithTimeout(context.Background(), time.Hour)
		for name, ctx := range map[string]context.Context{"background": context.Background(), "cancel": withCancel, "deadline": withDeadline} {
			next, errFn := set.IteratorContext(ctx)
			if got := drain(next, 1000); !equalTimes(got, want) || errFn() != nil {
				t.Errorf("%s %q: got %d values, want %d; err %v", name, text, len(got), len(want), errFn())
			}
		}
		cancel()
		cancelDeadline()
	}
}

// Outcome rules for sets: a rule's natural end must not end the set.
func TestSetIteratorContextOutcome(t *testing.T) {
	t.Run("rule ends, later RDATE still returned", func(t *testing.T) {
		set := mustSet(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\nRDATE:20260102T090000Z")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		next, errFn := set.IteratorContext(ctx)
		got := drain(next, 10)
		if len(got) != 2 || errFn() != nil {
			t.Fatalf("got %v, err %v; want both values", got, errFn())
		}
	})
	t.Run("cancel with values pending", func(t *testing.T) {
		set := mustSet(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=5\nRDATE:20260101T120000Z")
		ctx, cancel := context.WithCancel(context.Background())
		next, errFn := set.IteratorContext(ctx)
		next()
		cancel()
		for i := 0; i < 3; i++ {
			if v, ok := next(); ok {
				t.Fatalf("value %v after cancellation", v)
			}
		}
		if !errors.Is(errFn(), context.Canceled) {
			t.Fatalf("err = %v", errFn())
		}
	})
	t.Run("already done builds nothing", func(t *testing.T) {
		set := mustSet(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=5\nRDATE:20260110T090000Z\nEXDATE:20260102T090000Z")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var sites []string
		signalCreated = func(sig *stopSignal) {
			sig.hook = func(site string, forced bool) { sites = append(sites, site) }
		}
		defer func() { signalCreated = nil }()
		next, errFn := set.IteratorContext(ctx)
		if _, ok := next(); ok || !errors.Is(errFn(), context.Canceled) {
			t.Fatalf("ok=%v err=%v", ok, errFn())
		}
		// Only the construction check ran: no setup poll, no rule iterator.
		if len(sites) != 1 || sites[0] != "start" {
			t.Fatalf("polls %v, want only the construction check", sites)
		}
	})
	t.Run("drained then cancelled", func(t *testing.T) {
		set := mustSet(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2\nRDATE:20260110T090000Z")
		ctx, cancel := context.WithCancel(context.Background())
		next, errFn := set.IteratorContext(ctx)
		if n := len(drain(next, 10)); n != 3 {
			t.Fatalf("%d values", n)
		}
		cancel()
		if _, ok := next(); ok || errFn() != nil {
			t.Fatalf("ok=%v err=%v", ok, errFn())
		}
	})
	t.Run("rule stopped mid-search is not exhaustion", func(t *testing.T) {
		set := mustSet(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29;COUNT=3\nRDATE:20260101T090000Z")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		sig := newStopSignal(ctx)
		next := set.iterator(sig)
		if v, ok := next(); !ok || !v.Equal(time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)) {
			t.Fatalf("first value %v %v", v, ok)
		}
		sig.budget = 1
		stopped, deliveredAfter := false, false
		sig.hook = func(site string, forced bool) {
			switch {
			case site == "dayset":
				cancel()
				stopped = true
			case stopped && site == "deliver":
				deliveredAfter = true
			}
		}
		if v, ok := next(); ok {
			t.Fatalf("value %v after the rule's stop", v)
		}
		// The merge stops with the rule; it does not go on to offer a value.
		if deliveredAfter {
			t.Fatal("the set attempted a delivery after its rule stopped")
		}
		if !errors.Is(sig.errValue(), context.Canceled) {
			t.Fatalf("err = %v, want Canceled, not exhaustion", sig.errValue())
		}
	})
	t.Run("background and nil", func(t *testing.T) {
		set := mustSet(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3")
		next, errFn := set.IteratorContext(context.Background())
		if !equalTimes(drain(next, 10), set.All()) || errFn() != nil {
			t.Fatal("Background differs from Iterator")
		}
		defer func() {
			if recover() == nil {
				t.Fatal("nil context did not panic")
			}
		}()
		//lint:ignore SA1012 the nil context is the case under test
		set.IteratorContext(nil) //nolint:staticcheck
	})
}

// stopSetAtSite drives set.iterator with a one-unit budget and cancels at the
// first poll from site, which must be reached; nothing may follow the stop.
func stopSetAtSite(t *testing.T, set *Set, site string, cancelAt int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sig := newStopSignal(ctx)
	sig.budget = 1
	seen, stopped := 0, false
	sig.hook = func(s string, forced bool) {
		if s == site && !stopped {
			if seen == cancelAt {
				stopped = true
				cancel()
			}
			seen++
		}
	}
	next := set.iterator(sig)
	for i := 0; i < 1000000; i++ {
		if _, ok := next(); !ok {
			break
		}
		if stopped {
			t.Fatalf("value returned after the stop at %q", site)
		}
	}
	if !stopped {
		t.Fatalf("site %q never polled", site)
	}
	if !errors.Is(sig.errValue(), context.Canceled) {
		t.Fatalf("err = %v", sig.errValue())
	}
	if _, ok := next(); ok {
		t.Fatal("value after the stop")
	}
}

// the merge loop, the EXDATE loop and finding the rule's
// first occurrence (priming) each poll and stop.
func TestSetIteratorContextStopsAtEachSite(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	many := &Set{}
	many.DTStart(start)
	var rdates []time.Time
	for i := 0; i < 20000; i++ {
		rdates = append(rdates, start.Add(time.Duration(i)*time.Minute))
	}
	many.SetRDates(rdates)
	r := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;COUNT=3")
	many.RRule(r)
	stopSetAtSite(t, many, "merge", 5)

	ex := &Set{}
	ex.DTStart(start)
	ex.RRule(mustRule(t, "DTSTART:20300101T000000Z\nRRULE:FREQ=DAILY;COUNT=3"))
	var exdates []time.Time
	for i := 0; i < 20000; i++ {
		exdates = append(exdates, start.Add(time.Duration(i)*time.Minute))
	}
	ex.SetExDates(exdates)
	stopSetAtSite(t, ex, "exdate", 5)

	priming := &Set{}
	priming.RRule(mustRule(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;COUNT=1"))
	stopSetAtSite(t, priming, "dayset", 2)
	stopSetAtSite(t, priming, "setup", 0)
}

// BetweenContext equals Between when not stopped, and returns a
// prefix with the context's error when stopped.
func TestBetweenContext(t *testing.T) {
	r := mustRule(t, "DTSTART;TZID=America/New_York:20260301T090000\nRRULE:FREQ=DAILY;COUNT=30")
	set := mustSet(t, "DTSTART;TZID=America/New_York:20260301T090000\nRRULE:FREQ=DAILY;COUNT=30\nRDATE;TZID=America/New_York:20260305T120000\nEXDATE;TZID=America/New_York:20260306T090000")
	loc := ny(t)
	windows := [][2]time.Time{
		{time.Date(2026, 2, 1, 0, 0, 0, 0, loc), time.Date(2026, 2, 20, 0, 0, 0, 0, loc)},
		{time.Date(2026, 3, 3, 9, 0, 0, 0, loc), time.Date(2026, 3, 10, 9, 0, 0, 0, loc)},
		{time.Date(2026, 3, 25, 0, 0, 0, 0, loc), time.Date(2026, 5, 1, 0, 0, 0, 0, loc)},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, w := range windows {
		for _, inc := range []bool{true, false} {
			got, err := r.BetweenContext(ctx, w[0], w[1], inc)
			if err != nil || !equalTimes(got, r.Between(w[0], w[1], inc)) {
				t.Errorf("rule %v inc=%v: %v, %v", w, inc, got, err)
			}
			got, err = set.BetweenContext(ctx, w[0], w[1], inc)
			if err != nil || !equalTimes(got, set.Between(w[0], w[1], inc)) {
				t.Errorf("set %v inc=%v: %v, %v", w, inc, got, err)
			}
		}
	}
	done, stop := context.WithCancel(context.Background())
	stop()
	for name, f := range map[string]func() ([]time.Time, error){
		"rule": func() ([]time.Time, error) { return r.BetweenContext(done, windows[1][0], windows[1][1], true) },
		"set":  func() ([]time.Time, error) { return set.BetweenContext(done, windows[1][0], windows[1][1], true) },
	} {
		got, err := f()
		if got == nil || len(got) != 0 || !errors.Is(err, context.Canceled) {
			t.Errorf("%s already done: %v, %v", name, got, err)
		}
	}
	past, cancelPast := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelPast()
	if _, err := set.BetweenContext(past, windows[1][0], windows[1][1], true); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("deadline: %v", err)
	}
}

// BetweenContext stopped mid-window returns a prefix of Between's answer.
func TestBetweenContextPrefix(t *testing.T) {
	r := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=HOURLY;COUNT=500")
	after, before := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC)
	full := r.Between(after, before, true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	next, errFn, sig := r.iteratorContext(ctx)
	delivered := 0
	sig.hook = func(site string, forced bool) {
		if site == "deliver" {
			delivered++
			if delivered == 60 {
				cancel()
			}
		}
	}
	got := between(next, after, before, true)
	if !errors.Is(errFn(), context.Canceled) || len(got) == 0 || len(got) >= len(full) || !equalTimes(got, full[:len(got)]) {
		t.Fatalf("got %d values of %d, err %v", len(got), len(full), errFn())
	}
}

// concurrent IteratorContext and BetweenContext on one shared Set.
func TestSetContextConcurrent(t *testing.T) {
	set := mustSet(t, "DTSTART;TZID=America/New_York:20260301T000000\nRRULE:FREQ=HOURLY;COUNT=300\nRDATE;TZID=America/New_York:20260301T003000\nEXDATE;TZID=America/New_York:20260301T020000")
	want := set.All()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if g%2 == 0 {
				next, errFn := set.IteratorContext(ctx)
				if got := drain(next, 1000); !equalTimes(got, want) || errFn() != nil {
					t.Errorf("goroutine %d: %d values", g, len(got))
				}
				return
			}
			got, err := set.BetweenContext(ctx, want[10], want[200], true)
			if err != nil || len(got) != 191 {
				t.Errorf("goroutine %d: %d values, %v", g, len(got), err)
			}
		}(g)
	}
	wg.Wait()
}

// Both public BetweenContext methods return the
// prefix collected before a stop mid-window, with the context's error.
func TestBetweenContextPublicPrefix(t *testing.T) {
	rule := "DTSTART:20260101T000000Z\nRRULE:FREQ=HOURLY;COUNT=500"
	r := mustRule(t, rule)
	set := mustSet(t, rule+"\nRDATE:20260102T003000Z")
	after, before := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		all   []time.Time
		query func(context.Context) ([]time.Time, error)
	}{
		"rule": {r.All(), func(ctx context.Context) ([]time.Time, error) { return r.BetweenContext(ctx, after, before, true) }},
		"set":  {set.All(), func(ctx context.Context) ([]time.Time, error) { return set.BetweenContext(ctx, after, before, true) }},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		delivered := 0
		signalCreated = func(sig *stopSignal) {
			sig.hook = func(site string, forced bool) {
				if site == "deliver" {
					delivered++
					if delivered == 60 {
						cancel()
					}
				}
			}
		}
		got, err := c.query(ctx)
		signalCreated = nil
		cancel()
		// Every value offered before the stop is delivered, inside the window
		// or not; the 60th is refused. The query keeps those in the window.
		var want []time.Time
		for _, v := range c.all[:59] {
			if !v.Before(after) && !v.After(before) {
				want = append(want, v)
			}
		}
		if !errors.Is(err, context.Canceled) || !equalTimes(got, want) {
			t.Errorf("%s: got %d values %v, want %d %v; err %v", name, len(got), got, len(want), want, err)
		}
	}
}

// TestSetIteratorContextEndFoundAfterCancel pins the rule (no entry
// poll): a call that finds the schedule has run out, within one budget,
// reports a natural end even if ctx was cancelled before it. The caller has
// every value, so the nil error is accurate.
func TestSetIteratorContextEndFoundAfterCancel(t *testing.T) {
	at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	excluded := &Set{}
	excluded.RDate(at)
	excluded.ExDate(at)
	ctx, cancel := context.WithCancel(context.Background())
	next, errFn := excluded.IteratorContext(ctx)
	cancel()
	if v, ok := next(); ok {
		t.Fatalf("got %v from a set whose only RDATE is excluded", v)
	}
	if err := errFn(); err != nil {
		t.Fatalf("err = %v, want nil: the set ran out", err)
	}

	tail := &Set{}
	tail.RDate(at)
	tail.RDate(at.Add(time.Hour))
	tail.ExDate(at.Add(time.Hour))
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	next, errFn = tail.IteratorContext(ctx)
	if v, ok := next(); !ok || !v.Equal(at) {
		t.Fatalf("first = %v, %v; want %v", v, ok, at)
	}
	cancel()
	if v, ok := next(); ok {
		t.Fatalf("got %v after the only remaining value was excluded", v)
	}
	if err := errFn(); err != nil {
		t.Fatalf("err = %v, want nil: every value was returned", err)
	}
}
