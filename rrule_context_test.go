package rrule

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"
)

// The rule iterator stays in the 704-byte allocation class on 64-bit
// platforms, so Iterator() allocates exactly as in v1.12.2 (696 bytes). Since
// Go 1.22 an object over 512 bytes with pointers carries an 8-byte header, so
// the struct may use at most 696 bytes of the class.
func TestRIteratorSizeClass(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("allocation classes checked on 64-bit platforms")
	}
	if size := unsafe.Sizeof(rIterator{}); size > 696 {
		t.Fatalf("rIterator is %d bytes; with the allocation header it leaves the 704-byte class", size)
	}
}

func mustRule(tb testing.TB, s string) *RRule {
	tb.Helper()
	r, err := StrToRRule(s)
	if err != nil {
		tb.Fatalf("%s: %v", s, err)
	}
	return r
}

// BenchmarkContextFeasibility measures an
// uncancelled IteratorContext against Iterator on the cheapest dense rule and
// on short calls that include construction.
func BenchmarkContextFeasibility(b *testing.B) {
	cases := []struct{ name, rule string }{
		{"secondly100k", "DTSTART:20260101T000000Z\nRRULE:FREQ=SECONDLY;COUNT=100000"},
		{"daily10", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=10"},
		{"hourly24NY", "DTSTART;TZID=America/New_York:20260308T000000\nRRULE:FREQ=HOURLY;COUNT=24"},
	}
	for _, c := range cases {
		r := mustRule(b, c.rule)
		b.Run(c.name+"/Iterator", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				next := r.Iterator()
				for _, ok := next(); ok; _, ok = next() {
				}
			}
		})
		b.Run(c.name+"/Context", func(b *testing.B) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				next, _ := r.IteratorContext(ctx)
				for _, ok := next(); ok; _, ok = next() {
				}
			}
		})
	}
}

func drain(next Next, limit int) []time.Time {
	var out []time.Time
	for v, ok := next(); ok; v, ok = next() {
		out = append(out, v)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func equalTimes(a, b []time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Equal(b[i]) || a[i].Location().String() != b[i].Location().String() {
			return false
		}
	}
	return true
}

// an uncancelled IteratorContext yields exactly what Iterator yields.
func TestIteratorContextEqualsIterator(t *testing.T) {
	rules := []string{
		"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=5",
		"DTSTART;TZID=America/New_York:20260301T013000\nRRULE:FREQ=HOURLY;COUNT=40",
		"DTSTART;TZID=Pacific/Apia:20111229T000000\nRRULE:FREQ=HOURLY;BYMINUTE=0,30;COUNT=120",
		"DTSTART:20260101T000000Z\nRRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1;COUNT=12",
		"DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYEASTER=-2,0,1;COUNT=9",
	}
	for _, rule := range rules {
		r := mustRule(t, rule)
		want := drain(r.Iterator(), 1000)
		withCancel, cancel := context.WithCancel(context.Background())
		withDeadline, cancelDeadline := context.WithTimeout(context.Background(), time.Hour)
		for name, ctx := range map[string]context.Context{
			"background": context.Background(),
			"cancel":     withCancel,
			"deadline":   withDeadline,
		} {
			next, errFn := r.IteratorContext(ctx)
			got := drain(next, 1000)
			if !equalTimes(got, want) {
				t.Errorf("%s %q: got %d values, want %d", name, rule, len(got), len(want))
			}
			if err := errFn(); err != nil {
				t.Errorf("%s %q: err %v", name, rule, err)
			}
		}
		cancel()
		cancelDeadline()
	}
}

// The outcome rules: which of a stop and a natural end is reported.
func TestIteratorContextOutcome(t *testing.T) {
	daily := mustRule(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3")
	once := mustRule(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1")
	hours := mustRule(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;BYHOUR=9,10,11;COUNT=9")
	never := mustRule(t, "DTSTART:20260101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;COUNT=1")

	t.Run("count 1 then cancel: ended wins", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		next, errFn := once.IteratorContext(ctx)
		if _, ok := next(); !ok {
			t.Fatal("no first value")
		}
		cancel()
		if _, ok := next(); ok {
			t.Fatal("value after COUNT")
		}
		if err := errFn(); err != nil {
			t.Fatalf("err = %v, want nil: the rule had ended", err)
		}
	})
	t.Run("drained then cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		next, errFn := daily.IteratorContext(ctx)
		if n := len(drain(next, 10)); n != 3 {
			t.Fatalf("got %d values", n)
		}
		cancel()
		if _, ok := next(); ok || errFn() != nil {
			t.Fatalf("after the end: ok=%v err=%v", ok, errFn())
		}
	})
	t.Run("cancel with a value buffered", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		next, errFn := hours.IteratorContext(ctx)
		if _, ok := next(); !ok {
			t.Fatal("no first value")
		}
		cancel()
		for i := 0; i < 3; i++ {
			if _, ok := next(); ok {
				t.Fatal("value after cancellation")
			}
		}
		if err := errFn(); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want Canceled", err)
		}
	})
	t.Run("already cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		next, errFn := daily.IteratorContext(ctx)
		if _, ok := next(); ok || !errors.Is(errFn(), context.Canceled) {
			t.Fatalf("ok=%v err=%v", ok, errFn())
		}
	})
	t.Run("deadline passed", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		next, errFn := daily.IteratorContext(ctx)
		if _, ok := next(); ok || !errors.Is(errFn(), context.DeadlineExceeded) {
			t.Fatalf("ok=%v err=%v", ok, errFn())
		}
	})
	t.Run("empty rule, done at construction", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		next, errFn := never.IteratorContext(ctx)
		if _, ok := next(); ok || !errors.Is(errFn(), context.Canceled) {
			t.Fatalf("ok=%v err=%v: construction precedence gives the context error", ok, errFn())
		}
	})
	t.Run("empty rule drained, then cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		next, errFn := never.IteratorContext(ctx)
		if _, ok := next(); ok {
			t.Fatal("value from a never-matching rule")
		}
		cancel()
		if _, ok := next(); ok || errFn() != nil {
			t.Fatalf("ok=%v err=%v", ok, errFn())
		}
	})
	t.Run("leap second only", func(t *testing.T) {
		r := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=MINUTELY;BYSECOND=60;COUNT=1")
		next, errFn := r.IteratorContext(context.Background())
		if _, ok := next(); ok || errFn() != nil {
			t.Fatal("BYSECOND=60 has no occurrence")
		}
	})
	t.Run("nil context panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Fatal("no panic")
			}
		}()
		//lint:ignore SA1012 the nil context is the case under test
		daily.IteratorContext(nil) //nolint:staticcheck
	})
}

// several goroutines each run IteratorContext on one rule.
func TestIteratorContextConcurrent(t *testing.T) {
	r := mustRule(t, "DTSTART;TZID=America/New_York:20260301T000000\nRRULE:FREQ=HOURLY;COUNT=200")
	want := r.All()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			next, errFn := r.IteratorContext(ctx)
			if g%2 == 1 {
				if got := drain(next, 50); !equalTimes(got, want[:50]) {
					t.Errorf("goroutine %d: first 50 values differ", g)
				}
				cancel()
				if got := drain(next, 10); len(got) != 0 || !errors.Is(errFn(), context.Canceled) {
					t.Errorf("goroutine %d: %d values after the cancellation, err %v", g, len(got), errFn())
				}
				return
			}
			if got := drain(next, 1000); !equalTimes(got, want) || errFn() != nil {
				t.Errorf("goroutine %d: %d values, err %v", g, len(got), errFn())
			}
		}(g)
	}
	wg.Wait()
}

// stopAtSite runs rule under IteratorContext with a budget of one unit, so
// every charge polls, and cancels at the first poll from site. It fails if the
// site never polls, or if next returns a value after the stop.
func stopAtSite(t *testing.T, rule, site string, skip int) {
	t.Helper()
	r := mustRule(t, rule)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	next, errFn, sig := r.iteratorContext(ctx)
	if sig == nil {
		t.Fatal("no stop signal")
	}
	sig.budget = 1
	seen, stopped := 0, false
	sig.hook = func(s string, forced bool) {
		if !forced && s == site && !stopped {
			if seen == skip {
				stopped = true
				cancel()
			}
			seen++
		}
	}
	for i := 0; i < 100000; i++ {
		if _, ok := next(); !ok {
			break
		}
		if stopped {
			t.Fatalf("%s: a value was returned after the stop at %q", rule, site)
		}
	}
	if !stopped {
		t.Fatalf("%s: site %q never polled (%d polls seen)", rule, site, seen)
	}
	if err := errFn(); !errors.Is(err, context.Canceled) {
		t.Fatalf("%s: err = %v, want Canceled", rule, err)
	}
	if _, ok := next(); ok {
		t.Fatalf("%s: value after the stop", rule)
	}
}

// each internal workload class polls from its own site, and a stop
// there ends iteration.
func TestIteratorContextStopsAtEachSite(t *testing.T) {
	hours := make([]string, 24)
	for i := range hours {
		hours[i] = fmt.Sprint(i)
	}
	minutes := make([]string, 60)
	for i := range minutes {
		minutes[i] = fmt.Sprint(i)
	}
	cases := []struct{ name, rule, site string }{
		{"sparse period loop", "DTSTART:20260101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;COUNT=1", "dayset"},
		{"yearly rebuild", "DTSTART:20260101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;COUNT=1", "rebuild"},
		{"dense expansion", "DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYHOUR=" + strings.Join(hours, ",") + ";BYMINUTE=" + strings.Join(minutes, ","), "expand"},
		{"sub-daily attempts", "DTSTART:20260101T000000Z\nRRULE:FREQ=MINUTELY;INTERVAL=7;BYHOUR=3;BYMINUTE=5", "advance"},
		{"timeset rebuild", "DTSTART:20260101T000000Z\nRRULE:FREQ=HOURLY;BYMINUTE=" + strings.Join(minutes, ",") + ";BYSECOND=" + strings.Join(minutes, ",") + ";BYMONTH=12", "timeset"},
		{"pending release", "DTSTART;TZID=Pacific/Apia:20111229T000000\nRRULE:FREQ=DAILY;BYHOUR=1,2,3;BYMINUTE=0,30", "release"},
		{"BYSETPOS ranking", "DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=YEARLY;BYHOUR=" + strings.Join(hours, ",") + ";BYSETPOS=-1", "rank"},
		{"month normalization rebuild", "DTSTART:20260130T000000Z\nRRULE:FREQ=DAILY;INTERVAL=3;BYMONTH=6", "rebuild"},
		{"huge-interval normalization", "DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;INTERVAL=2900000;COUNT=2", "normalize"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stopAtSite(t, c.rule, c.site, 0)
			stopAtSite(t, c.rule, c.site, 3)
		})
	}
}

// Polling at every unit changes no value: charges only observe.
func TestIteratorContextBudgetOneKeepsValues(t *testing.T) {
	for _, rule := range []string{
		"DTSTART;TZID=Pacific/Apia:20111229T000000\nRRULE:FREQ=YEARLY;BYMONTH=12;BYMONTHDAY=29,30;BYHOUR=1,2,3,4;UNTIL=20121231T000000Z",
		"DTSTART;TZID=Pacific/Apia:20111229T000000\nRRULE:FREQ=WEEKLY;BYDAY=TH,FR;BYHOUR=1,2,3;UNTIL=20111230T230000Z",
		"DTSTART;TZID=America/New_York:20260308T000000\nRRULE:FREQ=MINUTELY;INTERVAL=13;BYHOUR=1,2,3;COUNT=60",
		"DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=MONTHLY;BYDAY=MO,TU;BYHOUR=2,9;BYSETPOS=2,-2;COUNT=24",
	} {
		r := mustRule(t, rule)
		ctx, cancel := context.WithCancel(context.Background())
		next, errFn, sig := r.iteratorContext(ctx)
		sig.budget = 1
		got := drain(next, 100000)
		cancel()
		if errFn() != nil || !equalTimes(got, r.All()) {
			t.Errorf("%q: %d values, want %d; err %v", rule, len(got), len(r.All()), errFn())
		}
	}
}

// exhaust stops inside a final drain of pending gap instants and discards
// them; no natural rule ends with a long drain, so this drives it directly.
func TestExhaustStops(t *testing.T) {
	r := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;COUNT=100")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sig := newStopSignal(ctx)
	sig.budget = 1
	iterator := r.newIteratorSignal(sig)
	for i := 0; i < 50; i++ {
		iterator.pending = append(iterator.pending, r.dtstart.Add(time.Duration(i)*time.Minute))
	}
	polls := 0
	sig.hook = func(s string, forced bool) {
		if s == "exhaust" {
			polls++
			if polls == 5 {
				cancel()
			}
		}
	}
	iterator.exhaust()
	if !sig.stopped || !iterator.finished || iterator.pending != nil || iterator.remain.Len() != 0 {
		t.Fatalf("stopped=%v finished=%v pending=%d remain=%d", sig.stopped, iterator.finished, len(iterator.pending), iterator.remain.Len())
	}
	if v, ok := iterator.nextContext(); ok {
		t.Fatalf("value %v after the stop", v)
	}
}

// With the default budget, the work between two polls stays within one
// budget plus the largest single charge.
func TestIteratorContextWorkBetweenPolls(t *testing.T) {
	minutes := make([]string, 60)
	for i := range minutes {
		minutes[i] = fmt.Sprint(i)
	}
	rules := []string{
		"DTSTART:20260101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;COUNT=1",
		"DTSTART:20260101T000000Z\nRRULE:FREQ=HOURLY;BYMINUTE=" + strings.Join(minutes, ",") + ";BYSECOND=" + strings.Join(minutes, ",") + ";BYMONTH=12;COUNT=10",
		"DTSTART:20260101T000000Z\nRRULE:FREQ=MINUTELY;INTERVAL=7;BYHOUR=3;BYMINUTE=5;COUNT=50",
	}
	for _, rule := range rules {
		r := mustRule(t, rule)
		next, _, sig := r.iteratorContext(context.Background())
		if sig != nil {
			t.Fatal("Background takes the no-signal path")
		}
		ctx, cancel := context.WithCancel(context.Background())
		next, _, sig = r.iteratorContext(ctx)
		peak, largest, polls := 0, 0, 0
		sig.unitHook = func(units, n int) {
			if n > largest {
				largest = n
			}
			if units > peak {
				peak = units
			}
		}
		sig.hook = func(string, bool) { polls++ }
		drain(next, 100)
		cancel()
		if peak > pollUnits+largest {
			t.Errorf("%q: %d units between polls, budget %d, largest charge %d", rule, peak, pollUnits, largest)
		}
		t.Logf("%q: %d polls, peak %d units, largest charge %d", rule, polls, peak, largest)
	}

	// The sparse rule emits nothing, so only a budget poll can see a
	// cancellation: there must be one, and it must stop the walk.
	r := mustRule(t, rules[0])
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	next, errFn, sig := r.iteratorContext(ctx)
	budgetPolls := 0
	sig.hook = func(site string, forced bool) {
		if !forced {
			budgetPolls++
			cancel()
		}
	}
	if v, ok := next(); ok || budgetPolls == 0 || !errors.Is(errFn(), context.Canceled) {
		t.Fatalf("value %v %v, %d budget polls, err %v; want a budget poll to stop the walk", v, ok, budgetPolls, errFn())
	}
}

// repeated BY values cost what one value costs and change nothing.
func TestDuplicateByValuesCostOneValue(t *testing.T) {
	many := strings.TrimSuffix(strings.Repeat("366,", 100000), ",")
	dup := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYYEARDAY="+many+";COUNT=3")
	one := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYYEARDAY=366;COUNT=3")
	if !equalTimes(dup.All(), one.All()) {
		t.Fatalf("duplicates changed occurrences: %v vs %v", dup.All(), one.All())
	}
	if eval, _ := dup.evaluationRule(&rIterator{}); len(eval.byyearday) != 1 || len(dup.byyearday) != 100000 {
		t.Fatalf("evaluation list has %d values, want 1; the rule's list has %d, want 100000", len(eval.byyearday), len(dup.byyearday))
	}
	if len(dup.OrigOptions.Byyearday) != 100000 || strings.Count(dup.String(), "366") != 100000 {
		t.Fatal("OrigOptions or String() lost the repeated values")
	}

	pairs := [][2]string{
		{"FREQ=MONTHLY;BYDAY=MO,MO,-1FR,-1FR;BYSETPOS=1,1,-1,-1;COUNT=8", "FREQ=MONTHLY;BYDAY=MO,-1FR;BYSETPOS=1,-1;COUNT=8"},
		{"FREQ=YEARLY;BYWEEKNO=20,20,-1;BYDAY=TU,TU;COUNT=6", "FREQ=YEARLY;BYWEEKNO=20,-1;BYDAY=TU;COUNT=6"},
		{"FREQ=MONTHLY;BYMONTHDAY=1,-1,1,-1,15;BYMONTH=2,2,3;COUNT=9", "FREQ=MONTHLY;BYMONTHDAY=1,-1,15;BYMONTH=2,3;COUNT=9"},
		{"FREQ=YEARLY;BYEASTER=0,0,-2,-2;COUNT=6", "FREQ=YEARLY;BYEASTER=0,-2;COUNT=6"},
	}
	for _, p := range pairs {
		a := mustRule(t, "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:"+p[0])
		b := mustRule(t, "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:"+p[1])
		if !equalTimes(a.All(), b.All()) {
			t.Errorf("%s: %v\nwant %v", p[0], a.All(), b.All())
		}
	}
}

// BYEASTER offsets that can never apply cost nothing, and a list made
// only of them still matches no day.
func TestByeasterOutOfReach(t *testing.T) {
	var offsets []string
	for i := 0; i < 200000; i++ {
		offsets = append(offsets, fmt.Sprint(1000000+i))
	}
	r := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYEASTER="+strings.Join(offsets, ",")+";COUNT=1")
	if eval, _ := r.evaluationRule(&rIterator{}); len(eval.byeaster) != 1 || len(r.byeaster) != 200000 {
		t.Fatalf("evaluation list has %d offsets, want the single sentinel; the rule's list has %d, want 200000", len(eval.byeaster), len(r.byeaster))
	}
	start := time.Now()
	if got := r.All(); len(got) != 0 {
		t.Fatalf("got %v, want no occurrence", got)
	}
	t.Logf("never-applying BYEASTER walked in %v", time.Since(start))
	mixed := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYEASTER=1000000,0,-400,373;COUNT=3")
	plain := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYEASTER=0;COUNT=3")
	if !equalTimes(mixed.All(), plain.All()) {
		t.Fatalf("mixed offsets: %v, want %v", mixed.All(), plain.All())
	}
}

// Lists without repeats are kept as given: no allocation on the common path.
func TestDistinctIntsKeepsListsWithoutRepeats(t *testing.T) {
	for _, list := range [][]int{{1, 2, 3}, {1, -1, 15, 31, -31, 2, 3, 4, 5, 6}, {0}} {
		if got := distinctInts(list); &got[0] != &list[0] {
			t.Errorf("%v was copied", list)
		}
	}
	if got := distinctInts([]int{3, 1, 3, 2, 1}); fmt.Sprint(got) != "[3 1 2]" {
		t.Errorf("got %v, want first-seen order [3 1 2]", got)
	}
	if allocs := testing.AllocsPerRun(100, func() { distinctInts([]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}) }); allocs > 1 {
		t.Errorf("%v allocations", allocs)
	}
}

// TestMeasureWorkBounds records how much work runs between polls (opt-in: RRULE_MEASURE=1).
// It reports the time per charged unit on the slowest forms, so pollUnits keeps
// a budget under 1 ms, and the two steps measured rather than charged.
func TestMeasureWorkBounds(t *testing.T) {
	if os.Getenv("RRULE_MEASURE") == "" {
		t.Skip("set RRULE_MEASURE=1 to measure")
	}
	list := func(lo, hi int) string {
		var v []string
		for i := lo; i <= hi; i++ {
			v = append(v, fmt.Sprint(i))
		}
		return strings.Join(v, ",")
	}
	perUnit := []string{
		"DTSTART:20260101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;COUNT=1",
		"DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=HOURLY;BYMINUTE=" + list(0, 59) + ";BYSECOND=" + list(0, 59) + ";BYMONTH=12;COUNT=1",
		"DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=MINUTELY;INTERVAL=7;BYHOUR=3;BYMINUTE=5;COUNT=200",
		"DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=YEARLY;BYHOUR=" + list(0, 23) + ";BYMINUTE=" + list(0, 59) + ";COUNT=200000",
		"DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=YEARLY;BYHOUR=" + list(0, 23) + ";BYSETPOS=-1;COUNT=20",
	}
	for _, rule := range perUnit {
		r := mustRule(t, rule)
		best := time.Duration(1 << 62)
		units := 0
		for run := 0; run < 5; run++ {
			ctx, cancel := context.WithCancel(context.Background())
			next, _, sig := r.iteratorContext(ctx)
			u := 0
			sig.unitHook = func(units, n int) { u += units }
			start := time.Now()
			drain(next, 1<<30)
			u += sig.units
			if d := time.Since(start); d < best {
				best, units = d, u
			}
			cancel()
		}
		ns := float64(best.Nanoseconds()) / float64(units)
		t.Logf("%.80q: %d units in %v, %.1f ns/unit, budget %d = %.0f µs", rule, units, best, ns, pollUnits, ns*pollUnits/1000)
	}

	var positions []string
	for i := 1; i <= 366; i++ {
		positions = append(positions, fmt.Sprint(i), fmt.Sprint(-i))
	}
	for _, zone := range []string{"America/New_York", "Pacific/Apia"} {
		rule := "DTSTART;TZID=" + zone + ":20110101T000000\nRRULE:FREQ=YEARLY;BYHOUR=" + list(0, 23) + ";BYMINUTE=" + list(0, 59) + ";BYSETPOS=" + strings.Join(positions, ",") + ";COUNT=1"
		r := mustRule(t, rule)
		best := time.Duration(1 << 62)
		for run := 0; run < 5; run++ {
			start := time.Now()
			r.Iterator()()
			if d := time.Since(start); d < best {
				best = d
			}
		}
		t.Logf("BYSETPOS selection, 732 positions, 1440 clocks a day, %s: first value in %v", zone, best)
	}
	r := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;INTERVAL=2900000;COUNT=2")
	best := time.Duration(1 << 62)
	for run := 0; run < 5; run++ {
		next := r.Iterator()
		next()
		start := time.Now()
		next()
		if d := time.Since(start); d < best {
			best = d
		}
	}
	t.Logf("cursor normalization, DAILY INTERVAL=2900000 from 2026: second value in %v (%v)", best, r.All())
}

// Construction charges its setup too: the first timeset of a sub-daily rule
// and the first year's masks.
func TestConstructionCharges(t *testing.T) {
	minutes := make([]string, 60)
	for i := range minutes {
		minutes[i] = fmt.Sprint(i)
	}
	r := mustRule(t, "DTSTART:20260101T000000Z\nRRULE:FREQ=HOURLY;BYMINUTE="+strings.Join(minutes, ",")+";BYSECOND="+strings.Join(minutes, ",")+";COUNT=1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sig := newStopSignal(ctx)
	sig.budget = 1
	sites := map[string]int{}
	charged := 0
	sig.unitHook = func(units, n int) { charged += units }
	sig.hook = func(s string, forced bool) {
		sites[s]++
		if s == "timeset" {
			cancel()
		}
	}
	iterator := r.newIteratorSignal(sig)
	if sites["rebuild"] == 0 || sites["timeset"] == 0 || charged < 3600+366 {
		t.Fatalf("construction polls %v, %d units charged", sites, charged)
	}
	if !sig.stopped || !iterator.finished {
		t.Fatal("a stop during construction did not end the iterator")
	}
}
