package rrule

import (
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Differential test for positioned queries (kentonium3/rrule-go#41).
//
// TestNearDifferential generates rules and sets from a fixed seed and a fixed
// case count, sequentially, so the corpus is the same on every run. For each
// query instant x it compares all eight public methods (RRule and Set ×
// Between, After, AfterN, Contains, in an inc mode chosen per query; Contains
// also at an occurrence), plus the positioned iterator itself, with the same
// helpers run over the full walk, Iterator(). Values must match by instant,
// Location() pointer, and zone name and offset.
//
// nearHooks.observe reports whether each query iterator was positioned. The
// test counts positioned and fallback queries per case class and fails when a
// class loses its coverage, so a generator or positioning change cannot
// silently turn the comparison into full walk against full walk.
//
// Environment:
//   - RRULE_NEAR_DIFF_SECONDS=n switches to a timed exploration run of n
//     seconds with longer spans (the 10-minute run recorded in the WP review);
//   - RRULE_NEAR_DIFF_SEED=n changes the seed, RRULE_NEAR_DIFF_CASES=n the
//     case count;
//   - RRULE_NEAR_DIFF_CASE=n runs the single case seed n, for a reproducer.
//
// RRULE_NEAR_RED (see nearInstall) applies to this test too.

const (
	nearDiffSeed  = 41
	nearDiffCases = 1100
	// nearDiffPerCase is the number of query instants per generated rule.
	nearDiffPerCase = 8
	// nearDiffRecordLimit bounds one reference walk. A case that needs more
	// values is skipped and counted.
	nearDiffRecordLimit = 400000
	// nearDiffMinQueries is the query floor for the fixed-seed run.
	nearDiffMinQueries = 10000
)

// nearDiffClassSpec names a case class whose coverage is asserted.
type nearDiffClassSpec struct {
	name string
	// zoned: every case in the class has a location other than UTC, so it is
	// positioned only from Go 1.19 (nearZoneBounds).
	zoned bool
	// fallbackOnly: the class must never be positioned (COUNT, S1).
	fallbackOnly bool
}

var nearDiffClassSpecs = []nearDiffClassSpec{
	{name: "freq YEARLY"}, {name: "freq MONTHLY"}, {name: "freq WEEKLY"}, {name: "freq DAILY"},
	{name: "freq HOURLY"}, {name: "freq MINUTELY"}, {name: "freq SECONDLY"},
	{name: "zone UTC"},
	{name: "zone fixed, |offset| <= 24h", zoned: true},
	{name: "zone fixed, |offset| > 24h", zoned: true},
	{name: "zone tzdata", zoned: true},
	{name: "DTSTART year negative"},
	{name: "DTSTART year 0 or 1"},
	{name: "INTERVAL > 1"},
	{name: "BYSETPOS"}, {name: "BYWEEKNO"}, {name: "BYYEARDAY"}, {name: "BYEASTER"},
	{name: "BYDAY with ordinal"}, {name: "sub-daily with BY clock lists"},
	{name: "UNTIL"},
	{name: "neither UNTIL nor COUNT"},
	{name: "COUNT", fallbackOnly: true},
	{name: "parsed text"},
	{name: "parsed DTSTART in a gap", zoned: true},
	{name: "span over Apia 2011 or Kwajalein 1993", zoned: true},
	{name: "x within 2 days of the skipped day", zoned: true},
	{name: "x within 2 days of a transition", zoned: true},
	{name: "x within 4 days of UNTIL"},
	{name: "x fractional second"},
	{name: "set built in code"},
	{name: "set parsed"},
	{name: "set with a tie RDATE"},
	{name: "set S1 fallback", fallbackOnly: true},
	{name: "set DATE EXDATE"},
	{name: "set DATE RDATE"},
	{name: "set PERIOD RDATE"},
}

type nearDiffClass struct{ positioned, fallback int }

// nearDiff collects one run's counts.
type nearDiff struct {
	fail    func(format string, args ...interface{})
	seen    *[]bool
	long    bool
	classes map[string]*nearDiffClass

	cases, rules, rejected, parsed, parseErrors, sets int
	tieCode, tieText, bounded                         int
	queries, calls, values, skipped, unsorted         int
	mismatches                                        int
	positioned, fallback                              int
	current                                           string // the case being checked, for slow-case logs
}

func newNearDiff(seen *[]bool, fail func(format string, args ...interface{})) *nearDiff {
	return &nearDiff{fail: fail, seen: seen, classes: map[string]*nearDiffClass{}}
}

func (d *nearDiff) mismatch(format string, args ...interface{}) {
	d.mismatches++
	d.fail(format, args...)
}

// nearSubject is an RRule or a Set seen through the eight public methods,
// its full walk and its positioned iterator.
type nearSubject struct {
	set      bool
	describe func() string
	full     func() Next
	near     func(x time.Time) Next
	between  func(after, before time.Time, inc bool) []time.Time
	after    func(dt time.Time, inc bool) time.Time
	afterN   func(dt time.Time, n int, inc bool) []time.Time
	contains func(dt time.Time) bool
}

func nearRuleSubject(r *RRule) *nearSubject {
	return &nearSubject{
		describe: func() string { return fmt.Sprintf("DTSTART %v RRULE:%s", r.GetDTStart(), r.String()) },
		full:     r.Iterator,
		near:     r.iteratorNear,
		between:  r.Between,
		after:    r.After,
		afterN:   r.AfterN,
		contains: r.Contains,
	}
}

func nearSetSubject(set *Set) *nearSubject {
	return &nearSubject{
		set: true,
		describe: func() string {
			return fmt.Sprintf("DTSTART %v RDATE %v EXDATE %v\n%s", set.GetDTStart(), set.GetRDate(), set.GetExDate(),
				strings.Join(set.Recurrence(), "\n"))
		},
		full:     func() Next { return set.Iterator() },
		near:     func(x time.Time) Next { return set.iteratorAt(nil, &x) },
		between:  set.Between,
		after:    set.After,
		afterN:   set.AfterN,
		contains: set.Contains,
	}
}

// nearQuery is one query instant and the classes it adds to its subject's.
type nearQuery struct {
	x, b    time.Time
	n       int
	inc     bool
	probe   int // picks a recorded value for a second Contains
	classes []string
}

// nearRecording is a prefix of a full walk, which stands in for Iterator()
// from any instant it covers: the query helpers skip every value before their
// instant, so dropping those values changes nothing.
type nearRecording struct {
	vals   []time.Time
	done   bool // the walk ended after vals
	sorted bool
}

// nearRecord walks next until it has a value after hi and n values after lo,
// or the walk ends. ok is false when it needs more than limit values.
func nearRecord(next Next, lo, hi time.Time, n, limit int) (rec nearRecording, ok bool) {
	rec.sorted = true
	afterLo := 0
	for {
		v, more := next()
		if !more {
			rec.done = true
			return rec, true
		}
		if k := len(rec.vals); k > 0 && !rec.vals[k-1].Before(v) {
			rec.sorted = false
		}
		rec.vals = append(rec.vals, v)
		if v.After(lo) {
			afterLo++
		}
		if afterLo >= n && v.After(hi) {
			return rec, true
		}
		if len(rec.vals) >= limit {
			return rec, false
		}
	}
}

func (rec *nearRecording) index(q time.Time) int {
	return sort.Search(len(rec.vals), func(i int) bool { return !rec.vals[i].Before(q) })
}

// from replays the walk from the first value at or after q.
func (rec *nearRecording) from(q time.Time) Next {
	i := rec.index(q)
	return func() (time.Time, bool) {
		if i < len(rec.vals) {
			i++
			return rec.vals[i-1], true
		}
		if !rec.done {
			panic("near differential: reference recording too short")
		}
		return time.Time{}, false
	}
}

// nearTake returns up to n values of next at or after x, and whether next ended
// first.
func nearTake(next Next, x time.Time, n int) ([]time.Time, bool) {
	var out []time.Time
	for len(out) < n {
		v, ok := next()
		if !ok {
			return out, true
		}
		if !v.Before(x) {
			out = append(out, v)
		}
	}
	return out, false
}

func (d *nearDiff) observe(classes []string) {
	got := *d.seen
	*d.seen = nil
	d.calls++
	for _, p := range got {
		if p {
			d.positioned++
		} else {
			d.fallback++
		}
		for _, name := range classes {
			c := d.classes[name]
			if c == nil {
				c = &nearDiffClass{}
				d.classes[name] = c
			}
			if p {
				c.positioned++
			} else {
				c.fallback++
			}
		}
	}
}

// check compares every query of qs on s with the full walk.
func (d *nearDiff) check(s *nearSubject, classes []string, qs []nearQuery) {
	lo, hi, n := qs[0].x, qs[0].b, 1
	for _, q := range qs {
		if q.x.After(lo) {
			lo = q.x
		}
		if q.b.After(hi) {
			hi = q.b
		}
		if q.x.After(hi) {
			hi = q.x
		}
		if q.n > n {
			n = q.n
		}
	}
	rec, ok := nearRecord(s.full(), lo, hi, n+1, nearDiffRecordLimit)
	if !ok {
		d.skipped += len(qs)
		return
	}
	if !rec.sorted {
		d.unsorted++
	}
	ref := func(at time.Time) Next {
		if !rec.sorted {
			return s.full()
		}
		return rec.from(at)
	}
	kind := "RRule"
	if s.set {
		kind = "Set"
	}
	for _, q := range qs {
		d.queries++
		all := append(append([]string(nil), classes...), q.classes...)
		*d.seen = nil
		report := func(method string, got, want interface{}) {
			d.mismatch("%s.%s mismatch at x=%s:\n%s\ngot  %v\nwant %v", kind, method, q.x.Format(time.RFC3339Nano), s.describe(), got, want)
		}
		x := q.x

		// The positioned iterator itself, as far as the queries read it.
		want, wantEnd := nearTake(ref(x), x, q.n)
		got, gotEnd := nearTake(s.near(x), x, q.n)
		d.observe(all)
		d.values += len(want)
		if !nearSameList(got, want) || gotEnd != wantEnd {
			report("iterator", fmt.Sprint(got, " end ", gotEnd), fmt.Sprint(want, " end ", wantEnd))
		}
		if g, w := s.contains(x), isOccurrence(ref(x), x); g != w {
			report("Contains", g, w)
		}
		d.observe(all)
		if i := rec.index(x) + q.probe; rec.sorted && i < len(rec.vals) {
			probe := rec.vals[i]
			if g, w := s.contains(probe), isOccurrence(ref(probe), probe); g != w {
				report(fmt.Sprintf("Contains(%s)", probe.Format(time.RFC3339Nano)), g, w)
			}
			// The probe is not x, so x's own classes don't apply.
			d.observe(classes)
		}
		inc := q.inc
		if g, w := s.after(x, inc), after(ref(x), x, inc); !nearSame(g, w) {
			report(fmt.Sprintf("After(inc=%v)", inc), g, w)
		}
		d.observe(all)
		if g, w := s.afterN(x, q.n, inc), afterN(ref(x), x, q.n, inc); !nearSameList(g, w) {
			report(fmt.Sprintf("AfterN(n=%d, inc=%v)", q.n, inc), g, w)
		}
		d.observe(all)
		// AfterN with n <= 0 returns nothing and builds no iterator.
		if nz := -(q.probe % 2); len(s.afterN(x, nz, inc)) != 0 {
			report(fmt.Sprintf("AfterN(n=%d, inc=%v)", nz, inc), s.afterN(x, nz, inc), nil)
		}
		g, w := s.between(x, q.b, inc), between(ref(x), x, q.b, inc)
		d.values += len(w)
		if !nearSameList(g, w) {
			report(fmt.Sprintf("Between(b=%s, inc=%v)", q.b.Format(time.RFC3339Nano), inc), g, w)
		}
		d.observe(all)
	}
}

// Generator.

var nearDiffZoneNames = []string{"America/New_York", "Europe/Berlin", "Australia/Lord_Howe",
	"America/Santiago", "Pacific/Apia", "Asia/Tehran", "Pacific/Kwajalein"}

// nearDiffEvents are the skipped days the corpus aims at.
var nearDiffEvents = []struct {
	zone string
	at   time.Time
}{
	{"Pacific/Apia", time.Date(2011, 12, 30, 10, 0, 0, 0, time.UTC)},
	{"Pacific/Kwajalein", time.Date(1993, 8, 21, 12, 0, 0, 0, time.UTC)},
}

var nearDiffYears = func() []int {
	years := []int{-4713, -400, -101, -4, -1, 0, 1, 1600, 1899, 1970, 1993, 1999, 2000, 2004, 2011}
	for y := 2019; y <= 2030; y++ {
		years = append(years, y)
	}
	return append(years, 2096, 2100, 2104, 9980)
}()

var nearDiffWeekdays = []Weekday{MO, TU, WE, TH, FR, SA, SU}

// nearDiffSpan is the stretch after DTSTART that queries fall in. The
// default run keeps the reference walks short; the exploration run uses the
// research spans.
func nearDiffSpan(freq Frequency, long bool) time.Duration {
	day := 24 * time.Hour
	if long {
		return []time.Duration{250 * 366 * day, 80 * 366 * day, 25 * 366 * day, 25 * 366 * day,
			2 * 366 * day, 25 * day, 4 * day}[freq]
	}
	return []time.Duration{40 * 366 * day, 25 * 366 * day, 8 * 366 * day, 5 * 366 * day,
		60 * day, day, 15 * time.Minute}[freq]
}

// nearDiffTransitions lists the instants in [from, to) where loc's offset
// changes, sampling every 12 hours (enough to find the transitions queries
// are aimed at; offsetFloor itself does not sample).
func nearDiffTransitions(loc *time.Location, from, to time.Time) []time.Time {
	if loc == time.UTC {
		return nil
	}
	var out []time.Time
	const step = 12 * time.Hour
	_, prev := from.In(loc).Zone()
	for t := from; t.Before(to); t = t.Add(step) {
		_, off := t.In(loc).Zone()
		if off == prev {
			continue
		}
		lo, hi := t.Add(-step), t
		for hi.Sub(lo) > time.Second {
			mid := lo.Add(hi.Sub(lo) / 2)
			if _, o := mid.In(loc).Zone(); o == prev {
				lo = mid
			} else {
				hi = mid
			}
		}
		out = append(out, hi)
		prev = off
	}
	return out
}

func nearDiffList(rng *rand.Rand, max int, pick func() int) []int {
	var out []int
	for k := 1 + rng.Intn(max); k > 0; k-- {
		out = append(out, pick())
	}
	return out
}

func nearDiffSigned(rng *rand.Rand, max int) int {
	v := 1 + rng.Intn(max)
	if rng.Intn(3) == 0 {
		v = -v
	}
	return v
}

// nearDiffCase is one generated rule, with what the classes need to know.
type nearDiffCase struct {
	opt     ROption
	span    time.Duration
	locName string // tzdata name, "UTC", or "" for a fixed zone
	classes []string
	event   *time.Time
}

func (d *nearDiff) zone(rng *rand.Rand, zones map[string]*time.Location) (*time.Location, string, string) {
	if rng.Intn(5) == 0 {
		offset := rng.Intn(2*200*3600+1) - 200*3600
		if rng.Intn(2) == 0 {
			offset = offset / 900 * 900
		}
		class := "zone fixed, |offset| <= 24h"
		if offset < -24*3600 || offset > 24*3600 {
			class = "zone fixed, |offset| > 24h"
		}
		return time.FixedZone(fmt.Sprintf("fixed%+d", offset), offset), "", class
	}
	if rng.Intn(4) == 0 {
		return time.UTC, "UTC", "zone UTC"
	}
	name := nearDiffZoneNames[rng.Intn(len(nearDiffZoneNames))]
	return zones[name], name, "zone tzdata"
}

func (d *nearDiff) generate(rng *rand.Rand, zones map[string]*time.Location) nearDiffCase {
	var c nearDiffCase
	freq := Frequency(rng.Intn(7))
	// Sparse SECONDLY rules (day filters, BYHOUR, BYSETPOS) dominate the
	// default run's time, as their search runs ahead of UNTIL second by
	// second, so the default run leaves those parts out of SECONDLY rules and
	// makes them rarer; the exploration run keeps the full mix.
	sparse := d.long || freq != SECONDLY
	if !sparse && rng.Intn(2) == 0 {
		freq, sparse = MINUTELY, true
	}
	days := sparse
	intervals := []int{1, 1, 1, 2, 2, 3, 4, 5, 7, 13, 24, 25, 60, 61, 100, 1000}
	opt := ROption{Freq: freq, Interval: intervals[rng.Intn(len(intervals))]}
	loc, name, zoneClass := d.zone(rng, zones)
	span := nearDiffSpan(freq, d.long)
	year := nearDiffYears[rng.Intn(len(nearDiffYears))]
	start := time.Date(year, time.Month(1+rng.Intn(12)), 1+rng.Intn(31), rng.Intn(24), rng.Intn(60), rng.Intn(60), 0, loc)
	if rng.Intn(4) == 0 {
		// DTSTART at or near a transition, possibly in a gap.
		ts := nearDiffTransitions(loc, time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(year+1, 1, 1, 0, 0, 0, 0, time.UTC))
		if len(ts) > 0 {
			at := ts[rng.Intn(len(ts))].In(loc).Add(time.Duration(rng.Intn(7200)-3600) * time.Second)
			start = time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), at.Second(), 0, loc)
		}
	}
	if rng.Intn(5) == 0 && (sparse || rng.Intn(4) == 0) {
		// Start before Apia's or Kwajalein's skipped day, so the span crosses it.
		// A SECONDLY walk across the skipped day is slow, so the default run
		// does this for a quarter of its SECONDLY rules.
		ev := nearDiffEvents[rng.Intn(len(nearDiffEvents))]
		loc, name, zoneClass = zones[ev.zone], ev.zone, "zone tzdata"
		at := ev.at
		c.event = &at
		civil := ev.at.Add(-time.Duration(rng.Int63n(int64(span)/5*4) + 1)).In(loc)
		start = time.Date(civil.Year(), civil.Month(), civil.Day(), civil.Hour(), civil.Minute(), civil.Second(), 0, loc)
		c.classes = append(c.classes, "span over Apia 2011 or Kwajalein 1993")
	}
	opt.Dtstart = start
	opt.Wkst = nearDiffWeekdays[rng.Intn(7)]
	c.classes = append(c.classes, "freq "+freq.String(), zoneClass)
	switch {
	case start.Year() < 0:
		c.classes = append(c.classes, "DTSTART year negative")
	case start.Year() <= 1:
		c.classes = append(c.classes, "DTSTART year 0 or 1")
	}
	if opt.Interval > 1 {
		c.classes = append(c.classes, "INTERVAL > 1")
	}

	if days && rng.Intn(3) == 0 {
		opt.Bymonth = nearDiffList(rng, 3, func() int { return 1 + rng.Intn(12) })
	}
	if days && rng.Intn(3) == 0 {
		opt.Bymonthday = nearDiffList(rng, 3, func() int { return nearDiffSigned(rng, 31) })
	}
	if days && rng.Intn(5) == 0 {
		opt.Byyearday = nearDiffList(rng, 3, func() int { return nearDiffSigned(rng, 366) })
		c.classes = append(c.classes, "BYYEARDAY")
	}
	if days && rng.Intn(5) == 0 && (freq == YEARLY || rng.Intn(3) == 0) {
		opt.Byweekno = nearDiffList(rng, 3, func() int { return nearDiffSigned(rng, 53) })
		c.classes = append(c.classes, "BYWEEKNO")
	}
	if days && rng.Intn(2) == 0 {
		nth := false
		for k := rng.Intn(4); k > 0; k-- {
			wd := nearDiffWeekdays[rng.Intn(7)]
			if (freq == MONTHLY || freq == YEARLY) && rng.Intn(2) == 0 && len(opt.Byweekno) == 0 {
				n := 1 + rng.Intn(5)
				if freq == YEARLY && rng.Intn(3) == 0 {
					n = 1 + rng.Intn(53)
				}
				if rng.Intn(3) == 0 {
					n = -n
				}
				wd = wd.Nth(n)
				nth = true
			}
			opt.Byweekday = append(opt.Byweekday, wd)
		}
		if nth {
			c.classes = append(c.classes, "BYDAY with ordinal")
		}
	}
	// BYEASTER is left out for years below 1 (#61).
	if days && rng.Intn(12) == 0 && start.Year() >= 1 {
		opt.Byeaster = nearDiffList(rng, 2, func() int { return rng.Intn(120) - 60 })
		c.classes = append(c.classes, "BYEASTER")
	}
	clock := false
	if sparse && rng.Intn(3) == 0 {
		opt.Byhour = nearDiffList(rng, 3, func() int { return rng.Intn(24) })
		clock = true
	}
	if rng.Intn(3) == 0 {
		opt.Byminute = nearDiffList(rng, 3, func() int { return rng.Intn(60) })
		clock = true
	}
	if rng.Intn(4) == 0 {
		opt.Bysecond = nearDiffList(rng, 3, func() int { return rng.Intn(60) })
		clock = true
	}
	sub := freq >= HOURLY
	if sub && clock {
		c.classes = append(c.classes, "sub-daily with BY clock lists")
	}
	if sparse && rng.Intn(4) == 0 && !(sub && rng.Intn(2) == 0) {
		opt.Bysetpos = nearDiffList(rng, 3, func() int {
			v := 1 + rng.Intn(10)
			if rng.Intn(2) == 0 {
				v = -v
			}
			return v
		})
		c.classes = append(c.classes, "BYSETPOS")
	}
	// COUNT rules always fall back, so every query on one is a full walk;
	// one rule in ten has COUNT.
	switch rng.Intn(10) {
	case 0:
		opt.Count = 1 + rng.Intn(200)
	case 1, 2, 3:
		opt.Until = start.Add(time.Duration(rng.Int63n(int64(span))))
	}
	if opt.Until.IsZero() && opt.Count == 0 && sub {
		// A sub-daily rule whose BY lists rarely match would scan for
		// centuries in the reference walk (a known limit, not this change).
		opt.Until = start.Add(span + time.Duration(rng.Int63n(int64(span))))
	}
	c.opt, c.span, c.locName = opt, span, name
	return c
}

// nearDiffText formats t as an RDATE, EXDATE or DTSTART value in loc.
func nearDiffText(t time.Time, locName string) (params, value string) {
	if locName == "UTC" {
		return "", t.UTC().Format("20060102T150405Z")
	}
	loc, _ := time.LoadLocation(locName)
	return ";TZID=" + locName, t.In(loc).Format("20060102T150405")
}

// nearDiffGap returns a civil time, read as UTC, inside a spring-forward gap
// of loc between from and to, if there is one.
func nearDiffGap(rng *rand.Rand, loc *time.Location, from, to time.Time) (time.Time, bool) {
	for _, tr := range nearDiffTransitions(loc, from, to) {
		_, before := tr.Add(-time.Second).In(loc).Zone()
		_, after := tr.In(loc).Zone()
		if after > before && rng.Intn(2) == 0 {
			return time.Unix(tr.Unix()+int64(before)+int64(rng.Intn(after-before)), 0).UTC(), true
		}
	}
	return time.Time{}, false
}

// nearDiffBound returns opt bounded by UNTIL two spans after DTSTART, and
// true, when opt has no UNTIL and no occurrence in those two spans. Such a
// rule may never match, and its walks would then run to year 9999, or to a
// COUNT never reached.
func nearDiffBound(opt ROption, span time.Duration) (ROption, bool) {
	if !opt.Until.IsZero() {
		return opt, false
	}
	probe := opt
	probe.Count, probe.Until = 0, opt.Dtstart.Add(span).Add(span)
	pr, err := NewRRule(probe)
	if err != nil {
		return opt, false
	}
	if v, _ := nearTake(pr.Iterator(), opt.Dtstart, 1); len(v) != 0 {
		return opt, false
	}
	return probe, true
}

// runCase generates and checks one case from its seed.
func (d *nearDiff) runCase(seed int64, zones map[string]*time.Location) {
	d.cases++
	rng := rand.New(rand.NewSource(seed))
	c := d.generate(rng, zones)
	opt := c.opt
	r, err := NewRRule(opt)
	if err != nil {
		d.rejected++
		return
	}
	span := c.span
	if bounded, ok := nearDiffBound(opt, span); ok {
		opt = bounded
		d.bounded++
		if r, err = NewRRule(opt); err != nil {
			d.rejected++
			return
		}
	}
	switch {
	case opt.Count != 0:
		c.classes = append(c.classes, "COUNT")
	case !opt.Until.IsZero():
		c.classes = append(c.classes, "UNTIL")
	default:
		c.classes = append(c.classes, "neither UNTIL nor COUNT")
	}
	d.current = fmt.Sprintf("DTSTART %v RRULE:%s", opt.Dtstart, opt.RRuleString())
	loc := opt.Dtstart.Location()
	random := func() time.Time { return opt.Dtstart.Add(time.Duration(rng.Int63n(int64(span)))) }
	// Occurrences near DTSTART and from a random later point, for ties.
	occ, _ := nearTake(r.Iterator(), opt.Dtstart, 2000)
	later, _ := nearTake(r.Iterator(), random(), 20)
	occ = append(occ, later...)
	pick := func() time.Time { return occ[rng.Intn(len(occ))] }

	wantSet := rng.Intn(3) == 0
	var set *Set
	var setClasses []string
	var ties []time.Time
	end := opt.Dtstart.Add(span)
	textable := c.locName != "" && opt.Dtstart.Year() >= 1 && end.Year() <= 9999 && (opt.Until.IsZero() || opt.Until.Year() <= 9999)
	if textable && rng.Intn(3) == 0 {
		params, value := nearDiffText(opt.Dtstart, c.locName)
		gap := false
		if g, ok := nearDiffGap(rng, loc, opt.Dtstart, opt.Dtstart.Add(span/2)); ok && loc != time.UTC && rng.Intn(2) == 0 {
			value, gap = g.Format("20060102T150405"), true
		}
		lines := []string{"DTSTART" + params + ":" + value, "RRULE:" + opt.RRuleString()}
		var textClasses []string
		if wantSet {
			for k := rng.Intn(3); k > 0; k-- {
				p, v := nearDiffText(random(), c.locName)
				lines = append(lines, "RDATE"+p+":"+v)
			}
			if len(occ) > 0 {
				for k := rng.Intn(3); k > 0; k-- {
					// An RDATE equal to an occurrence, in UTC or in the TZID.
					o := pick()
					ties = append(ties, o)
					if rng.Intn(2) == 0 {
						lines = append(lines, "RDATE:"+o.UTC().Format("20060102T150405Z"))
					} else {
						p, v := nearDiffText(o, c.locName)
						lines = append(lines, "RDATE"+p+":"+v)
					}
					d.tieText++
					textClasses = append(textClasses, "set with a tie RDATE")
				}
				for k := rng.Intn(3); k > 0; k-- {
					o := pick()
					switch rng.Intn(3) {
					case 0:
						lines = append(lines, "EXDATE;VALUE=DATE:"+o.In(loc).Format("20060102"))
						textClasses = append(textClasses, "set DATE EXDATE")
					case 1:
						lines = append(lines, "EXDATE:"+o.UTC().Format("20060102T150405Z"))
					default:
						p, v := nearDiffText(o, c.locName)
						lines = append(lines, "EXDATE"+p+":"+v)
					}
				}
			}
			if rng.Intn(2) == 0 {
				lines = append(lines, "RDATE;VALUE=DATE:"+random().In(loc).Format("20060102"))
				textClasses = append(textClasses, "set DATE RDATE")
			}
			if rng.Intn(2) == 0 {
				p, v := nearDiffText(random().Truncate(time.Minute), c.locName)
				lines = append(lines, "RDATE"+p+";VALUE=PERIOD:"+v+"/PT1H")
				textClasses = append(textClasses, "set PERIOD RDATE")
			}
		}
		text := strings.Join(lines, "\n")
		var perr error
		if wantSet {
			var ps *Set
			if ps, perr = (Parser{Lenient: true}).RRuleSet(text); perr == nil && ps.GetRRule() != nil {
				set, r = ps, ps.GetRRule()
				setClasses = append(setClasses, textClasses...)
				setClasses = append(setClasses, "set parsed")
			}
		} else {
			var pr *RRule
			if pr, perr = (Parser{Lenient: true}).RRule(text); perr == nil {
				r = pr
			}
		}
		if perr != nil {
			d.parseErrors++
			if d.parseErrors <= 3 {
				d.fail("parse error: %v\n%s", perr, text)
			}
		} else {
			d.parsed++
			c.classes = append(c.classes, "parsed text")
			if gap {
				c.classes = append(c.classes, "parsed DTSTART in a gap")
			}
		}
	}
	if wantSet && set == nil {
		set = &Set{}
		set.RRule(r)
		for k := rng.Intn(6); k > 0; k-- {
			set.RDate(random().Truncate(time.Minute))
		}
		for k := rng.Intn(3); k > 0 && len(occ) > 0; k-- {
			// An RDATE equal to an occurrence, in the rule's location or another.
			o := pick()
			ties = append(ties, o)
			switch rng.Intn(3) {
			case 0:
				o = o.In(time.UTC)
			case 1:
				o = o.In(zones[nearDiffZoneNames[rng.Intn(len(nearDiffZoneNames))]])
			}
			set.RDate(o)
			d.tieCode++
			setClasses = append(setClasses, "set with a tie RDATE")
		}
		for k := rng.Intn(6); k > 0 && len(occ) > 0; k-- {
			set.ExDate(pick())
		}
		for k := rng.Intn(3); k > 0; k-- {
			set.ExDate(random())
		}
		setClasses = append(setClasses, "set built in code")
	}
	d.rules++

	// Query instants.
	loc = r.GetDTStart().Location()
	wfrom := opt.Dtstart.Add(time.Duration(rng.Int63n(int64(span)/2 + 1)))
	window := 3 * 366 * 24 * time.Hour
	if window > span {
		window = span
	}
	ts := nearDiffTransitions(loc, wfrom, wfrom.Add(window))
	var sorted []time.Time
	if set != nil {
		sorted = append(sorted, set.GetRDate()...)
		sort.Sort(timeSlice(sorted))
	}
	qs := make([]nearQuery, 0, nearDiffPerCase)
	sqs := make([]nearQuery, 0, nearDiffPerCase)
	for q := 0; q < nearDiffPerCase; q++ {
		var x time.Time
		switch rng.Intn(6) {
		case 5:
			if len(ties) > 0 {
				// Up to 3 days before an RDATE that ties with the rule.
				x = ties[rng.Intn(len(ties))].Add(-time.Duration(rng.Intn(3*86400)) * time.Second)
				break
			}
			fallthrough
		case 4:
			if c.event != nil {
				x = c.event.Add(time.Duration(rng.Intn(4*86400)-2*86400) * time.Second)
				break
			}
			fallthrough
		case 0:
			if len(ts) > 0 {
				x = ts[rng.Intn(len(ts))].Add(time.Duration(rng.Intn(4*86400)-2*86400) * time.Second)
				break
			}
			fallthrough
		case 1:
			if !opt.Until.IsZero() {
				x = opt.Until.Add(time.Duration(rng.Intn(8*86400)-4*86400) * time.Second)
				break
			}
			fallthrough
		default:
			x = opt.Dtstart.Add(time.Duration(rng.Int63n(int64(span))) - span/20)
		}
		x = x.Truncate(time.Second)
		var classes []string
		if rng.Intn(3) == 0 {
			x = x.Add(time.Duration(1 + rng.Intn(999999999)))
			classes = append(classes, "x fractional second")
		}
		if rng.Intn(2) == 0 {
			x = x.In(loc)
		}
		within := func(at time.Time, d time.Duration) bool { s := x.Sub(at); return s > -d && s < d }
		for _, tr := range ts {
			if within(tr, 48*time.Hour) {
				classes = append(classes, "x within 2 days of a transition")
				break
			}
		}
		if c.event != nil && within(*c.event, 48*time.Hour) {
			classes = append(classes, "x within 2 days of the skipped day")
		}
		if !opt.Until.IsZero() && within(opt.Until, 96*time.Hour) {
			classes = append(classes, "x within 4 days of UNTIL")
		}
		b := x.Add(time.Duration(rng.Int63n(int64(span)/20 + 1)))
		n := 1 + rng.Intn(20)
		query := nearQuery{x: x, b: b, n: n, inc: rng.Intn(2) == 0, probe: rng.Intn(n), classes: classes}
		qs = append(qs, query)
		if set != nil {
			if !r.empty && r.initIteratorAt(&rIterator{}, &x) && !nearRDatesShareLocation(sorted, x, loc) {
				query.classes = append(append([]string(nil), classes...), "set S1 fallback")
			}
			sqs = append(sqs, query)
		}
	}
	d.check(nearRuleSubject(r), c.classes, qs)
	if set != nil {
		d.sets++
		d.check(nearSetSubject(set), append(append([]string(nil), c.classes...), setClasses...), sqs)
	}
}

func nearDiffZones(t *testing.T) map[string]*time.Location {
	zones := map[string]*time.Location{"UTC": time.UTC}
	for _, name := range nearDiffZoneNames {
		zones[name] = nearLoad(t, name)
	}
	return zones
}

func nearDiffEnvInt(t *testing.T, name string, def int64) int64 {
	s := os.Getenv(name)
	if s == "" {
		return def
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return v
}

func TestNearDifferential(t *testing.T) {
	seen := nearInstall(t)
	zones := nearDiffZones(t)
	shown := 0
	d := newNearDiff(seen, func(format string, args ...interface{}) {
		if shown++; shown <= 10 {
			t.Errorf(format, args...)
		}
	})
	seed := nearDiffEnvInt(t, "RRULE_NEAR_DIFF_SEED", nearDiffSeed)
	seconds := nearDiffEnvInt(t, "RRULE_NEAR_DIFF_SECONDS", 0)
	d.long = seconds > 0
	caseSeed := func(i int) int64 { return seed*1000003 + int64(i) }
	run := func(s int64) {
		defer func() {
			if p := recover(); p != nil {
				d.mismatch("case seed %d panicked: %v", s, p)
			}
		}()
		before, began := d.mismatches, time.Now()
		d.runCase(s, zones)
		if took := time.Since(began); took > 2*time.Second {
			t.Logf("case seed %d took %v: %s", s, took.Round(time.Millisecond), d.current)
		}
		if d.mismatches > before && d.mismatches-before <= 10 {
			// The case's generation depends on the mode as well as the seed.
			rerun := fmt.Sprintf("RRULE_NEAR_DIFF_CASE=%d", s)
			if d.long {
				rerun = "RRULE_NEAR_DIFF_SECONDS=1 " + rerun
			}
			t.Logf("case seed %d: %d mismatches (rerun with %s)", s, d.mismatches-before, rerun)
		}
	}
	start := time.Now()
	if one := nearDiffEnvInt(t, "RRULE_NEAR_DIFF_CASE", 0); one != 0 {
		run(one)
		t.Logf("case %d: %d queries, %d mismatches", one, d.queries, d.mismatches)
		return
	}
	if seconds > 0 {
		deadline := start.Add(time.Duration(seconds) * time.Second)
		for i := 0; time.Now().Before(deadline); i++ {
			run(caseSeed(i))
		}
	}
	cases := int(nearDiffEnvInt(t, "RRULE_NEAR_DIFF_CASES", nearDiffCases))
	if seconds == 0 {
		for i := 0; i < cases; i++ {
			run(caseSeed(i))
		}
	}
	d.report(t, time.Since(start))
	if d.mismatches != 0 {
		t.Fatalf("%d mismatches", d.mismatches)
	}
	// The query floor and class coverage are calibrated for the default case
	// count and for timed runs; a smaller RRULE_NEAR_DIFF_CASES run checks
	// mismatches only.
	if seconds == 0 && cases < nearDiffCases {
		return
	}
	if seconds == 0 && d.queries < nearDiffMinQueries {
		t.Errorf("%d queries compared, want at least %d", d.queries, nearDiffMinQueries)
	}
	d.assertCoverage(t)
}

func (d *nearDiff) report(t *testing.T, elapsed time.Duration) {
	t.Logf("%v, seed %d: cases %d, rules %d (rejected %d; bounded by UNTIL, no occurrence in two spans: %d), parsed from text %d (parse errors %d), sets %d",
		elapsed.Round(time.Millisecond), nearDiffEnvIntQuiet("RRULE_NEAR_DIFF_SEED", nearDiffSeed), d.cases, d.rules, d.rejected, d.bounded, d.parsed, d.parseErrors, d.sets)
	t.Logf("query instants %d (skipped, reference too long: %d; unsorted references: %d), method calls %d, values compared %d, mismatches %d",
		d.queries, d.skipped, d.unsorted, d.calls, d.values, d.mismatches)
	t.Logf("query iterators positioned %d, fallback %d; tie RDATEs generated: code %d, text %d",
		d.positioned, d.fallback, d.tieCode, d.tieText)
	var names []string
	for name := range d.classes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		c := d.classes[name]
		t.Logf("  %-44s positioned %8d  fallback %8d", name, c.positioned, c.fallback)
	}
}

func nearDiffEnvIntQuiet(name string, def int64) int64 {
	if v, err := strconv.ParseInt(os.Getenv(name), 10, 64); err == nil {
		return v
	}
	return def
}

// assertCoverage fails when a class lost its positioned or fallback queries,
// or when a fallback-only class was positioned. Before Go 1.19 only UTC rules
// are positioned, so zoned classes must then have no positioned query.
func (d *nearDiff) assertCoverage(t *testing.T) {
	t.Helper()
	for _, spec := range nearDiffClassSpecs {
		c := d.classes[spec.name]
		if c == nil {
			c = &nearDiffClass{}
		}
		switch {
		case spec.fallbackOnly:
			if c.positioned != 0 {
				t.Errorf("class %q: %d queries positioned, want none", spec.name, c.positioned)
			}
		case spec.zoned && !nearZoneBounds:
			if c.positioned != 0 {
				t.Errorf("class %q: %d queries positioned before Go 1.19, want none", spec.name, c.positioned)
			}
		default:
			if c.positioned == 0 {
				t.Errorf("class %q: no positioned query", spec.name)
			}
		}
		if c.fallback == 0 {
			t.Errorf("class %q: no fallback query", spec.name)
		}
	}
}
