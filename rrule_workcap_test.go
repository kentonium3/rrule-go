package rrule

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"testing"
	"time"
)

// The private work cap and the per-year mask reuse.

// capRun drains a capped iterator of rule and flushes its remainder. It
// returns the number of values and the signal.
func capRun(t *testing.T, rule string, c *workCap) (int, *stopSignal) {
	t.Helper()
	next, sig := mustRule(t, rule).cappedIterator(c)
	n := 0
	for _, ok := next(); ok; _, ok = next() {
		n++
	}
	sig.flush()
	return n, sig
}

// largestCharge is the largest single charge a yearly rule makes: one year's
// dayset or one rebuild.
const largestCharge = 366

// unitsOf is the work one uncapped run of rule charges, read from a cap with no
// limit.
func unitsOf(t *testing.T, rule string) int {
	t.Helper()
	c := &workCap{}
	if _, sig := capRun(t, rule, c); sig.errValue() != nil {
		t.Fatalf("%s: uncapped run stopped: %v", rule, sig.errValue())
	}
	return c.used
}

const neverMatches = "DTSTART:00000101T000000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;UNTIL=99991231T235959Z"

// Case 1: a rule that never matches stops inside its first Next.
func TestWorkCapStopsInsideOneNext(t *testing.T) {
	const limit = 50000
	c := &workCap{limit: limit}
	next, sig := mustRule(t, neverMatches).cappedIterator(c)
	if _, ok := next(); ok {
		t.Fatal("a never-matching rule returned a value")
	}
	if err := sig.errValue(); !errors.Is(err, errWorkCap) {
		t.Fatalf("err = %v, want errWorkCap", err)
	}
	if c.used <= limit || c.used > limit+pollUnits+largestCharge {
		t.Fatalf("used = %d, want within one budget above %d", c.used, limit)
	}
	if _, ok := next(); ok {
		t.Fatal("a value after the cap stop")
	}
	if sig.flush() != true {
		t.Fatal("flush after a cap stop does not report the stop")
	}
	// Without a cap the same rule scans every year to 9999: far more work.
	if u := unitsOf(t, neverMatches); u < 100*limit {
		t.Fatalf("an uncapped scan charged only %d units", u)
	}
}

// Case 2: iterators share a zone cap, and zones share a parse cap.
func TestWorkCapGroupAccounting(t *testing.T) {
	const rule = "DTSTART:90000101T000000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30"
	units := unitsOf(t, rule)
	if units < 40*pollUnits {
		t.Fatalf("a scan of the default 292 years charged only %d units", units)
	}
	// stopsInNext drains a capped iterator and checks that the cap, not the
	// final flush, stopped it.
	stopsInNext := func(name string, c *workCap) {
		t.Helper()
		next, sig := mustRule(t, rule).cappedIterator(c)
		for _, ok := next(); ok; _, ok = next() {
		}
		if !errors.Is(sig.errValue(), errWorkCap) {
			t.Fatalf("%s: err = %v before the flush, want errWorkCap", name, sig.errValue())
		}
		sig.flush()
	}

	zone := &workCap{limit: units + units/2}
	if _, sig := capRun(t, rule, zone); sig.errValue() != nil {
		t.Fatalf("first iterator stopped: %v", sig.errValue())
	}
	if zone.used != units {
		t.Fatalf("zone used %d after one run, want %d", zone.used, units)
	}
	stopsInNext("second iterator", zone)
	if zone.used >= 2*units {
		t.Fatalf("zone used %d: the second iterator ran to its end", zone.used)
	}

	parse := &workCap{limit: units + units/2}
	zone1 := &workCap{limit: 10 * units, parent: parse}
	zone2 := &workCap{limit: 10 * units, parent: parse}
	if _, sig := capRun(t, rule, zone1); sig.errValue() != nil {
		t.Fatalf("zone 1 stopped: %v", sig.errValue())
	}
	stopsInNext("zone 2 under the parse cap", zone2)
	if zone2.used >= zone2.limit {
		t.Fatalf("zone 2 used %d of its own %d: the parse cap did not stop it", zone2.used, zone2.limit)
	}
	if parse.used != zone1.used+zone2.used {
		t.Fatalf("parse used %d, zones %d + %d", parse.used, zone1.used, zone2.used)
	}
}

// Case 3: units below one budget are charged by flush.
func TestWorkCapFlush(t *testing.T) {
	const rule = "DTSTART:20000101T000000Z\nRRULE:FREQ=YEARLY;COUNT=1"
	one := unitsOf(t, rule)
	if one == 0 || one >= pollUnits {
		t.Fatalf("one iterator charged %d units; want 0 < n < %d", one, pollUnits)
	}
	c := &workCap{}
	for i := 0; i < 100; i++ {
		next, sig := mustRule(t, rule).cappedIterator(c)
		for _, ok := next(); ok; _, ok = next() {
		}
		if c.used != i*one {
			t.Fatalf("iterator %d charged before its flush: used %d", i, c.used)
		}
		if sig.flush() {
			t.Fatalf("iterator %d: flush reported a stop", i)
		}
		if sig.flush() || c.used != (i+1)*one {
			t.Fatalf("iterator %d: a second flush charged again (used %d)", i, c.used)
		}
	}
	if c.used < 100*one {
		t.Fatalf("used %d, want at least %d", c.used, 100*one)
	}
	// A flush that passes the limit stops the signal.
	small := &workCap{limit: one - 1}
	next, sig := mustRule(t, rule).cappedIterator(small)
	for _, ok := next(); ok; _, ok = next() {
	}
	if sig.errValue() != nil {
		t.Fatalf("stopped before the flush: %v", sig.errValue())
	}
	if !sig.flush() || !errors.Is(sig.errValue(), errWorkCap) {
		t.Fatalf("flush over the limit: err = %v", sig.errValue())
	}
}

// A capped signal has no context: poll, deliver and latch must cope.
func TestWorkCapNilContext(t *testing.T) {
	sig := &stopSignal{budget: pollUnits, cap: &workCap{}}
	if sig.poll("test", false) || sig.deliver() {
		t.Fatal("a capped signal with no context reported a stop")
	}
	sig.latch()
	if !sig.stopped || sig.errValue() != nil {
		t.Fatalf("latch with no context: stopped %v, err %v", sig.stopped, sig.errValue())
	}
}

// signalCreated observes IteratorContext only; capped iterators skip it.
func TestWorkCapSkipsSignalCreated(t *testing.T) {
	created := 0
	signalCreated = func(*stopSignal) { created++ }
	defer func() { signalCreated = nil }()
	mustRule(t, "DTSTART:20000101T000000Z\nRRULE:FREQ=YEARLY;COUNT=1").cappedIterator(&workCap{})
	if created != 0 {
		t.Fatalf("signalCreated called %d times for a capped iterator", created)
	}
}

func digestTimes(ts []time.Time) string {
	h := sha256.New()
	for _, v := range ts {
		fmt.Fprintln(h, v.Format(time.RFC3339Nano))
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

const pollRule = "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=DAILY;BYHOUR=9,17;COUNT=20000"

// Case 4: without a cap, IteratorContext and Iterator are unchanged. The
// digests were recorded from the code before the cap existed.
func TestWorkCapAbsentUnchanged(t *testing.T) {
	const (
		wantValues = 20000
		wantDigest = "95f7e756a646c1db"
		wantPolls  = 20037
		wantSites  = "fae503415ede2160"
	)
	r := mustRule(t, pollRule)
	var sites []string
	signalCreated = func(sig *stopSignal) {
		sig.hook = func(site string, forced bool) { sites = append(sites, fmt.Sprintf("%s/%v", site, forced)) }
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	next, errFn := r.IteratorContext(ctx)
	signalCreated = nil
	var got []time.Time
	for v, ok := next(); ok; v, ok = next() {
		got = append(got, v)
	}
	if errFn() != nil {
		t.Fatalf("err = %v", errFn())
	}
	h := sha256.New()
	for _, s := range sites {
		fmt.Fprintln(h, s)
	}
	sitesDigest := hex.EncodeToString(h.Sum(nil))[:16]
	if len(got) != wantValues || digestTimes(got) != wantDigest {
		t.Errorf("IteratorContext: %d values, digest %s; want %d, %s", len(got), digestTimes(got), wantValues, wantDigest)
	}
	if len(sites) != wantPolls || sitesDigest != wantSites {
		t.Errorf("IteratorContext polls: %d, digest %s; want %d, %s", len(sites), sitesDigest, wantPolls, wantSites)
	}
	var plain []time.Time
	it := r.Iterator()
	for v, ok := it(); ok; v, ok = it() {
		plain = append(plain, v)
	}
	if digestTimes(plain) != wantDigest {
		t.Errorf("Iterator: digest %s, want %s", digestTimes(plain), wantDigest)
	}
	// A cap with no limit yields what Iterator yields.
	c := &workCap{}
	capped, sig := r.cappedIterator(c)
	var cv []time.Time
	for v, ok := capped(); ok; v, ok = capped() {
		cv = append(cv, v)
	}
	if digestTimes(cv) != wantDigest || sig.errValue() != nil {
		t.Errorf("capped, no limit: digest %s, err %v", digestTimes(cv), sig.errValue())
	}
}

// maskRules exercise nwdaymask (ordinal BYDAY) and wnomask (BYWEEKNO) across
// leap and common years, and years with 52 and 53 weeks. want holds the count
// and digest recorded from the code before mask reuse.
var maskRules = []struct {
	rule  string
	count int
	want  string
}{
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=2SU;UNTIL=20311231T235959Z", 33, "df66089489164c12"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYDAY=-1SU;UNTIL=20311231T235959Z", 33, "62f5e8c899b358e3"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYDAY=1MO,-1FR;UNTIL=20311231T235959Z", 66, "74313b9cc5c57411"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=2,3,11;BYDAY=1MO,-1FR,2SU;UNTIL=20311231T235959Z", 297, "5037a925978e2a1f"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=MONTHLY;BYDAY=2SU,-1FR;UNTIL=20281231T235959Z", 720, "11bf6a5205ec7fce"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=MONTHLY;BYDAY=5TH,-5MO;UNTIL=20281231T235959Z", 250, "7e03c78747829cc5"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=1;BYDAY=MO;UNTIL=20311231T235959Z", 34, "86976f800c38661e"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=53;UNTIL=20311231T235959Z", 42, "cede4c4c56d00288"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=-1;UNTIL=20311231T235959Z", 234, "d74934b58ce1b1a8"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=1,52,53;WKST=SU;UNTIL=20311231T235959Z", 503, "839287c33b637f98"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=1,-1;WKST=TH;UNTIL=20311231T235959Z", 461, "854d1e26dd294e39"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=53;WKST=SA;UNTIL=20311231T235959Z", 46, "22ec9625cd4a7c34"},
	{"DTSTART:19990101T090000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=1;BYDAY=MO,SU;WKST=SU;UNTIL=20311231T235959Z", 66, "c9bcb3245f23a054"},
}

func maskAll(t *testing.T, rule string) []time.Time {
	t.Helper()
	return mustRule(t, rule).All()
}

// Case 5: mask reuse gives the recorded results, and each period equals what an
// iterator starting fresh in that period (whose masks are new) gives.
func TestMaskReuseResults(t *testing.T) {
	for _, c := range maskRules {
		got := maskAll(t, c.rule)
		if len(got) != c.count || digestTimes(got) != c.want {
			t.Errorf("%q: %d values, digest %s; want %d, %s", c.rule, len(got), digestTimes(got), c.count, c.want)
		}
		r := mustRule(t, c.rule)
		monthly := r.OrigOptions.Freq == MONTHLY
		byPeriod := map[string][]time.Time{}
		key := func(v time.Time) string {
			if monthly {
				return v.Format("2006-01")
			}
			return v.Format("2006")
		}
		for _, v := range got {
			byPeriod[key(v)] = append(byPeriod[key(v)], v)
		}
		for start := time.Date(1999, 1, 1, 9, 0, 0, 0, time.UTC); start.Before(r.OrigOptions.Until); {
			end := start.AddDate(1, 0, 0)
			if monthly {
				end = start.AddDate(0, 1, 0)
			}
			opt := r.OrigOptions
			opt.Dtstart = start
			opt.Until = end.Add(-time.Second)
			fresh, err := NewRRule(opt)
			if err != nil {
				t.Fatal(err)
			}
			want := fresh.All()
			if digestTimes(byPeriod[key(start)]) != digestTimes(want) {
				t.Errorf("%q: period %s: reused masks give %v, fresh masks %v", c.rule, key(start), byPeriod[key(start)], want)
			}
			start = end
		}
	}
}

// allocPerYear is the bytes one year of rule allocates, over a run of years.
func allocPerYear(t *testing.T, rule string, years int) float64 {
	t.Helper()
	r := mustRule(t, rule)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	next := r.Iterator()
	for _, ok := next(); ok; _, ok = next() {
	}
	runtime.ReadMemStats(&after)
	return float64(after.TotalAlloc-before.TotalAlloc) / float64(years)
}

// Case 6: the per-year masks are no longer allocated each year. One mask is
// at least 365 ints; what is left per year is far below that.
func TestMaskReuseAllocations(t *testing.T) {
	const maskBytes = 365 * 8
	cases := []struct{ rule string }{
		{"DTSTART:10000101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=2SU;UNTIL=19991231T235959Z"},
		{"DTSTART:00000101T090000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=1;BYDAY=MO;UNTIL=09991231T235959Z"},
	}
	for _, c := range cases {
		perYear := allocPerYear(t, c.rule, 1000)
		t.Logf("%q: %.0f bytes per year", c.rule, perYear)
		if perYear >= maskBytes/2 {
			t.Errorf("%q: %.0f bytes per year; a per-year mask is %d", c.rule, perYear, maskBytes)
		}
	}
}

// Case 7: clones iterate concurrently; masks are per iterator.
func TestMaskReuseClonesConcurrent(t *testing.T) {
	r := mustRule(t, maskRules[3].rule)
	want := digestTimes(r.All())
	var wg sync.WaitGroup
	errs := make(chan string, 4)
	for g := 0; g < 4; g++ {
		c := r
		if g%2 == 1 {
			c = r.Clone()
		}
		wg.Add(1)
		go func(c *RRule) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if got := digestTimes(c.All()); got != want {
					errs <- got
					return
				}
			}
		}(c)
	}
	wg.Wait()
	close(errs)
	for got := range errs {
		t.Errorf("concurrent iteration digest %s, want %s", got, want)
	}
}
