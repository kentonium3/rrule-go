package rrule

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The cancellation benchmark set (kentonium3/rrule-go#38).
// This file uses only methods v1.12.2 has, and reaches IteratorContext and
// BetweenContext through an interface, so the same file runs against a v1.12.2
// tree: there the context variants are skipped and the iterator, between and
// all variants give the baseline.
//
//	go test -run '^$' -bench BenchmarkCancellation -benchmem -count=10 .

type contextQueries interface {
	IteratorContext(ctx context.Context) (Next, func() error)
	BetweenContext(ctx context.Context, after, before time.Time, inc bool) ([]time.Time, error)
}

type benchSchedule interface {
	Iterator() Next
	All() []time.Time
	Between(after, before time.Time, inc bool) []time.Time
}

// setSchedule adapts Set, whose Iterator has the same shape as RRule's.
type setSchedule struct{ *Set }

func (s setSchedule) Iterator() Next { return s.Set.Iterator() }

func benchList(lo, hi int) string {
	var v []string
	for i := lo; i <= hi; i++ {
		v = append(v, strconv.Itoa(i))
	}
	return strings.Join(v, ",")
}

type benchCase struct {
	name  string
	s     benchSchedule
	ctx   contextQueries
	limit int // values drained; 0 for all
	// window, if set, makes the case a Between query instead of a drain.
	after, before time.Time
	short         bool // a short call: construction and about 30 values or fewer
}

func benchCases(b *testing.B) []benchCase {
	rule := func(s string) *RRule {
		r, err := StrToRRule(s)
		if err != nil {
			b.Fatal(err)
		}
		return r
	}
	var cases []benchCase
	addRule := func(name, text string, limit int, short bool) {
		r := rule(text)
		c, _ := interface{}(r).(contextQueries)
		cases = append(cases, benchCase{name: name, s: r, ctx: c, limit: limit, short: short})
	}
	addRule("short-daily-utc", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=10", 0, true)
	addRule("short-weekly-utc", "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;COUNT=30", 0, true)
	addRule("hourly-ny", "DTSTART;TZID=America/New_York:20260308T000000\nRRULE:FREQ=HOURLY;COUNT=24", 0, true)
	addRule("sparse-minutely-ny", "DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=MINUTELY;INTERVAL=7;BYHOUR=3;BYMINUTE=5;COUNT=20", 0, false)
	addRule("ny-daily-bysetpos", "DTSTART;TZID=America/New_York:20260301T000000\nRRULE:FREQ=DAILY;BYHOUR=1,2,3;BYMINUTE=0,30;BYSETPOS=-1,2;COUNT=200", 0, false)
	addRule("advisory-dense", "DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYMONTH="+benchList(1, 12)+";BYMONTHDAY="+benchList(1, 31)+";BYHOUR="+benchList(0, 23)+";BYMINUTE="+benchList(0, 59)+";BYSECOND="+benchList(0, 59), 100000, false)
	addRule("secondly-100k", "DTSTART:20260101T000000Z\nRRULE:FREQ=SECONDLY", 100000, false)
	addRule("submitter-secondly", "DTSTART:20260101T090000Z\nRRULE:FREQ=SECONDLY;INTERVAL=2;BYSECOND=1", 0, false)
	addRule("submitter-feb30", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30", 0, false)

	dense := rule("DTSTART:20260101T000000Z\nRRULE:FREQ=HOURLY;BYMINUTE=0,15,30,45")
	dc, _ := interface{}(dense).(contextQueries)
	cases = append(cases, benchCase{name: "far-between-dense", s: dense, ctx: dc,
		after: time.Date(2028, 6, 1, 0, 0, 0, 0, time.UTC), before: time.Date(2028, 6, 2, 0, 0, 0, 0, time.UTC)})

	set := &Set{}
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	var rdates []time.Time
	for i := 0; i < 20; i++ {
		rdates = append(rdates, start.Add(time.Duration(19-i)*24*time.Hour))
	}
	set.SetRDates(rdates)
	sc, _ := interface{}(set).(contextQueries)
	cases = append(cases, benchCase{name: "set-rdates", s: setSchedule{set}, ctx: sc, short: true})
	return cases
}

func drainN(next Next, limit int) int {
	n := 0
	for limit == 0 || n < limit {
		if _, ok := next(); !ok {
			break
		}
		n++
	}
	return n
}

var benchSink int

func BenchmarkCancellation(b *testing.B) {
	for _, c := range benchCases(b) {
		c := c
		if !c.after.IsZero() {
			b.Run(c.name+"/between", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					benchSink += len(c.s.Between(c.after, c.before, true))
				}
			})
			b.Run(c.name+"/betweencontext", func(b *testing.B) {
				if c.ctx == nil {
					b.Skip("no BetweenContext in this tree")
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					got, _ := c.ctx.BetweenContext(ctx, c.after, c.before, true)
					benchSink += len(got)
				}
			})
			continue
		}
		b.Run(c.name+"/iterator", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				benchSink += drainN(c.s.Iterator(), c.limit)
			}
		})
		b.Run(c.name+"/context", func(b *testing.B) {
			if c.ctx == nil {
				b.Skip("no IteratorContext in this tree")
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				next, _ := c.ctx.IteratorContext(ctx)
				benchSink += drainN(next, c.limit)
			}
		})
		if c.short {
			b.Run(c.name+"/all", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					benchSink += len(c.s.All())
				}
			})
		}
	}
}

// latencyWorkloads are long evaluations that a cancellation must interrupt:
// the benchmark rules without their caps, and the poll-coverage workloads.
// Each calls ready when its evaluation starts, so construction is timed too.
// The two Sets with 2 million entries call ready once their iterator is built:
// building it sorts the RDATE and EXDATE lists before the first check, a
// documented exclusion. Set priming (finding the rule's first occurrence) is
// timed by set-priming.
func latencyWorkloads(t *testing.T) map[string]func(ctx context.Context, ready func()) error {
	rule := func(s string) contextQueries {
		r, err := StrToRRule(s)
		if err != nil {
			t.Fatal(err)
		}
		c, ok := interface{}(r).(contextQueries)
		if !ok {
			t.Skip("no IteratorContext in this tree")
		}
		return c
	}
	drainAll := func(c contextQueries) func(ctx context.Context, ready func()) error {
		return func(ctx context.Context, ready func()) error {
			ready()
			next, errFn := c.IteratorContext(ctx)
			drainN(next, 0)
			return errFn()
		}
	}
	afterSort := func(c contextQueries) func(ctx context.Context, ready func()) error {
		return func(ctx context.Context, ready func()) error {
			next, errFn := c.IteratorContext(ctx)
			ready()
			drainN(next, 0)
			return errFn()
		}
	}
	// The #38 submitter's two rules end in a few milliseconds without any
	// cancellation, so they are benchmarks only.
	w := map[string]func(ctx context.Context, ready func()) error{
		"secondly":           drainAll(rule("DTSTART:20260101T000000Z\nRRULE:FREQ=SECONDLY")),
		"rare-secondly-ny":   drainAll(rule("DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=SECONDLY;INTERVAL=7;BYMONTH=2;BYMONTHDAY=29;BYHOUR=3;BYMINUTE=5;BYSECOND=1")),
		"timeset-rebuild":    drainAll(rule("DTSTART:20260101T000000Z\nRRULE:FREQ=HOURLY;BYMONTH=12;BYMINUTE=" + benchList(0, 59) + ";BYSECOND=" + benchList(0, 59))),
		"apia-pending":       drainAll(rule("DTSTART;TZID=Pacific/Apia:20111229T000000\nRRULE:FREQ=DAILY;BYHOUR=1,2,3;BYMINUTE=0,30")),
		"normalize":          drainAll(rule("DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;INTERVAL=2900000;BYMONTH=2;BYMONTHDAY=30")),
		"sparse-minutely-ny": drainAll(rule("DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=MINUTELY;INTERVAL=7;BYHOUR=3;BYMINUTE=5")),
		"ny-daily-bysetpos":  drainAll(rule("DTSTART;TZID=America/New_York:20260301T000000\nRRULE:FREQ=DAILY;BYHOUR=1,2,3;BYMINUTE=0,30;BYSETPOS=-1,2")),
		"advisory-dense":     drainAll(rule("DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYMONTH=" + benchList(1, 12) + ";BYMONTHDAY=" + benchList(1, 31) + ";BYHOUR=" + benchList(0, 23) + ";BYMINUTE=" + benchList(0, 59) + ";BYSECOND=" + benchList(0, 59))),
		"dense-yearly-ny":    drainAll(rule("DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=YEARLY;BYYEARDAY=" + benchList(1, 366) + ";BYHOUR=" + benchList(0, 23) + ";BYMINUTE=" + benchList(0, 59))),
		"bysetpos-732":       drainAll(rule("DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=YEARLY;BYYEARDAY=" + benchList(1, 366) + ";BYHOUR=1,2;BYSETPOS=" + benchList(1, 366) + "," + benchList(-366, -1))),
	}
	far := rule("DTSTART:20260101T000000Z\nRRULE:FREQ=HOURLY;BYMINUTE=0,15,30,45")
	w["far-between-dense"] = func(ctx context.Context, ready func()) error {
		ready()
		_, err := far.BetweenContext(ctx, time.Date(2400, 6, 1, 0, 0, 0, 0, time.UTC), time.Date(2400, 6, 2, 0, 0, 0, 0, time.UTC), true)
		return err
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var many []time.Time
	for i := 0; i < 2000000; i++ {
		many = append(many, start.Add(time.Duration(i)*time.Second))
	}
	merge := &Set{}
	merge.SetRDates(many)
	w["set-merge-2m-rdates"] = afterSort(interface{}(merge).(contextQueries))
	exdates := &Set{}
	r, _ := StrToRRule("DTSTART:21000101T000000Z\nRRULE:FREQ=DAILY;COUNT=3")
	exdates.RRule(r)
	exdates.SetExDates(many)
	w["set-exdate-2m"] = afterSort(interface{}(exdates).(contextQueries))
	priming := &Set{}
	sparse, _ := StrToRRule("DTSTART;TZID=America/New_York:20260301T000000\nRRULE:FREQ=SECONDLY;INTERVAL=7;BYMONTH=2;BYMONTHDAY=29;BYHOUR=3;BYMINUTE=5;BYSECOND=1")
	priming.RRule(sparse)
	priming.SetExDates(many[:10])
	w["set-priming"] = drainAll(interface{}(priming).(contextQueries))
	return w
}

// TestContextStopLatency measures how long a drain takes to return after its
// context is cancelled (at most 10 ms). It is opt-in, for an idle
// machine: RRULE_LATENCY=1 go test -run TestContextStopLatency -v .
func TestContextStopLatency(t *testing.T) {
	if os.Getenv("RRULE_LATENCY") != "1" {
		t.Skip("set RRULE_LATENCY=1 to measure")
	}
	if runtime.GOMAXPROCS(0) < 2 {
		t.Skip("needs GOMAXPROCS >= 2")
	}
	rng := rand.New(rand.NewSource(17))
	workloads := latencyWorkloads(t)
	var names []string
	for name := range workloads {
		names = append(names, name)
	}
	sort.Strings(names)
	// Each workload needs 20 interrupted runs. One that keeps finishing before
	// its cancellation passes only if a whole uncancelled evaluation takes at
	// most 10 ms, which bounds any stop latency too.
	t.Logf("%-22s %5s %8s %8s %s", "workload", "runs", "p95", "max", "finished before cancel")
	for _, name := range names {
		run := workloads[name]
		var lat []time.Duration
		early := 0
		var longest time.Duration
		for i := 0; len(lat) < 20 && i < 200; i++ {
			ctx, cancel := context.WithCancel(context.Background())
			type end struct {
				at  time.Time
				err error
			}
			done := make(chan end, 1)
			built := make(chan time.Time, 1)
			go func() {
				err := run(ctx, func() { built <- time.Now() })
				done <- end{time.Now(), err}
			}()
			began := <-built
			finished := func(e end) {
				early++
				if d := e.at.Sub(began); d > longest {
					longest = d
				}
			}
			select {
			case e := <-done:
				if e.err != nil {
					t.Errorf("%s: error %v without a cancellation", name, e.err)
				}
				finished(e)
			case <-time.After(time.Duration(1+rng.Intn(50)) * time.Millisecond):
				at := time.Now()
				cancel()
				// Only a run that reports the cancellation was interrupted;
				// one that ended on its own just before is a natural finish.
				switch e := <-done; {
				case errors.Is(e.err, context.Canceled):
					lat = append(lat, e.at.Sub(at))
				case e.err == nil:
					finished(e)
				default:
					t.Errorf("%s: unexpected error %v", name, e.err)
				}
			}
			cancel()
		}
		sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
		if len(lat) < 20 {
			t.Logf("%-22s %5d interrupted; %d finished on their own, the longest in %s", name, len(lat), early, longest.Round(time.Microsecond))
			if longest > 10*time.Millisecond || len(lat) == 0 && early == 0 {
				t.Errorf("%s: only %d interrupted runs and an uncancelled run took %s", name, len(lat), longest)
			}
			if len(lat) == 0 {
				continue
			}
		}
		p95, max := lat[(len(lat)*95+99)/100-1], lat[len(lat)-1]
		t.Logf("%-22s %5d %8s %8s %d", name, len(lat), p95.Round(time.Microsecond), max.Round(time.Microsecond), early)
		if max > 10*time.Millisecond {
			t.Errorf("%s: max latency %s > 10ms", name, max)
		}
	}
}
