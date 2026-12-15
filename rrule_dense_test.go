package rrule

import (
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// denseList writes lo..hi as a BY rule-part value.
func denseList(lo, hi int) string {
	parts := make([]string, 0, hi-lo+1)
	for v := lo; v <= hi; v++ {
		parts = append(parts, strconv.Itoa(v))
	}
	return strings.Join(parts, ",")
}

// denseRule selects every second of every selected day in each period.
func denseRule(t *testing.T, freqParts string) *RRule {
	t.Helper()
	text := "DTSTART:20260101T000000Z\nRRULE:" + freqParts +
		";BYHOUR=" + denseList(0, 23) + ";BYMINUTE=" + denseList(0, 59) + ";BYSECOND=" + denseList(0, 59)
	r, err := StrToRRule(text)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// One Next call must not buffer the rest of its period: a dense rule without
// BYSETPOS used to expand a whole month or year into remain before returning
// its first occurrence (2.6 million instants for one month).
func TestDensePeriodNextIsIncremental(t *testing.T) {
	// COUNT keeps the unfixed run cheap: it stops buffering at 5,000.
	cases := []struct{ name, freq string }{
		{"daily", "FREQ=DAILY"},
		{"monthly", "FREQ=MONTHLY;BYMONTHDAY=" + denseList(1, 31)},
		{"yearly", "FREQ=YEARLY;COUNT=5000;BYMONTH=" + denseList(1, 12) + ";BYMONTHDAY=" + denseList(1, 31)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			it := denseRule(t, c.freq).newIterator()
			want := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			for i := 0; i < 1000; i++ {
				got, ok := it.next()
				if !ok || !got.Equal(want) {
					t.Fatalf("next %d = %v, %v; want %v", i, got, ok, want)
				}
				if n := it.remain.Len(); n > 1 {
					t.Fatalf("after next %d, %d occurrences buffered", i, n)
				}
				want = want.Add(time.Second)
			}
		})
	}
}

// The first Next of a dense month allocates a small constant, not the month.
func TestDensePeriodFirstNextAllocation(t *testing.T) {
	r := denseRule(t, "FREQ=MONTHLY;BYMONTHDAY="+denseList(1, 31))
	next := r.Iterator()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	if _, ok := next(); !ok {
		t.Fatal("no occurrence")
	}
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > 1<<20 {
		t.Fatalf("first Next allocated %d bytes, want at most 1 MiB", got)
	}
}

// Pausing an expansion after each occurrence and resuming it must give the
// same instants as the independent oracle, across DST gaps and folds, COUNT,
// UNTIL, INTERVAL and a DTSTART in the middle of its first period.
func TestDensePeriodResumeMatchesOracle(t *testing.T) {
	minutes := ";BYMINUTE=" + denseList(0, 59) + ";BYSECOND=0,30"
	for _, rule := range []string{
		"DTSTART;TZID=America/New_York:20260308T000000\nRRULE:FREQ=DAILY;COUNT=400" + minutes + ";BYHOUR=1,2,3",
		"DTSTART;TZID=America/New_York:20261101T000000\nRRULE:FREQ=DAILY;COUNT=500" + minutes + ";BYHOUR=0,1,2",
		"DTSTART;TZID=Europe/London:20260301T013000\nRRULE:FREQ=MONTHLY;BYMONTHDAY=28,29,30,31;UNTIL=20260430T000000Z" + minutes + ";BYHOUR=0,1,2",
		"DTSTART;TZID=Australia/Lord_Howe:20261004T013000\nRRULE:FREQ=WEEKLY;BYDAY=SU,MO;COUNT=700" + minutes + ";BYHOUR=1,2,3",
		"DTSTART;TZID=America/New_York:20260307T020000\nRRULE:FREQ=YEARLY;BYMONTH=3,11;BYMONTHDAY=1,7,8;INTERVAL=2;COUNT=900" + minutes + ";BYHOUR=1,2",
		"DTSTART:20260115T120000Z\nRRULE:FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=1,15,31;COUNT=1000" + minutes + ";BYHOUR=11,12,23",
		"DTSTART;TZID=America/New_York:20260308T013000\nRRULE:FREQ=HOURLY;COUNT=300" + minutes,
	} {
		dstAgree(t, rule)
	}
}

// maxGapInstants bounds the distinct shifted instants of one DST gap: in
// every IANA zone a gap is at most one civil day (Samoa skipped 2011-12-30),
// and pending holds each instant once. A caller-built location whose offset
// jumps by more than a day is outside this bound.
const maxGapInstants = 86400

// In a zone with a DST gap, shifted instants wait in pending until a later
// candidate passes them, and a nominal offer can release them all into remain
// at once. What one iterator holds is then bounded by one occurrence, plus one
// gap, plus one per BYSETPOS value; never by the period. remain's buffer grows
// geometrically, so its capacity is allowed twice that.
func TestDensePeriodGapBound(t *testing.T) {
	clocks := ";BYHOUR=" + denseList(0, 23) + ";BYMINUTE=" + denseList(0, 59) + ";BYSECOND=" + denseList(0, 59)
	for _, c := range []struct {
		rule string
		gap  bool // the run must reach a gap
	}{
		{"DTSTART;TZID=Pacific/Apia:20111229T000000\nRRULE:FREQ=MONTHLY;COUNT=300000;BYMONTHDAY=" + denseList(1, 31) + clocks, true},
		{"DTSTART;TZID=Pacific/Apia:20111201T000000\nRRULE:FREQ=YEARLY;COUNT=3000000;BYMONTH=12;BYMONTHDAY=" + denseList(1, 31) + clocks, true},
		// The skipped day's shifted instants drain into remain in one Next.
		{"DTSTART;TZID=Pacific/Apia:20111228T000000\nRRULE:FREQ=DAILY;INTERVAL=2;COUNT=200000" + clocks, true},
		{"DTSTART;TZID=America/New_York:20260301T000000\nRRULE:FREQ=MONTHLY;COUNT=1000000;BYMONTHDAY=" + denseList(1, 31) + clocks, true},
		{"DTSTART;TZID=Pacific/Apia:20111229T000000\nRRULE:FREQ=MONTHLY;COUNT=300;BYSETPOS=1,-1,300,-300;BYMONTHDAY=" + denseList(1, 31) + clocks, false},
		{"DTSTART:20260101T000000Z\nRRULE:FREQ=MONTHLY;COUNT=4000;BYSETPOS=" + denseList(1, 31) + ";BYMONTHDAY=" + denseList(1, 31), false},
		{"DTSTART;TZID=America/New_York:20260308T015959\nRRULE:FREQ=SECONDLY;COUNT=10000", true},
		{"DTSTART;TZID=America/New_York:20260308T015900\nRRULE:FREQ=MINUTELY;COUNT=2000;BYSECOND=" + denseList(0, 59), true},
		{"DTSTART;TZID=America/New_York:20260308T010000\nRRULE:FREQ=MINUTELY;COUNT=200;BYSECOND=0;BYSETPOS=1", true},
		{"DTSTART;TZID=Pacific/Apia:20111229T230000\nRRULE:FREQ=MINUTELY;COUNT=10000;BYSECOND=" + denseList(0, 59), true},
	} {
		r, err := StrToRRule(c.rule)
		if err != nil {
			t.Fatal(err)
		}
		it := r.newIterator()
		limit := 1 + maxGapInstants + len(r.bysetpos)
		n := 0
		for {
			if _, ok := it.next(); !ok {
				break
			}
			n++
			if held := it.remain.Len() + len(it.pending); held > limit {
				t.Fatalf("%.60s: after %d results %d instants held, bound %d", c.rule, n, held, limit)
			}
		}
		if n == 0 {
			t.Fatalf("%.60s: no results", c.rule)
		}
		if c.gap && it.peakPending == 0 {
			t.Fatalf("%.60s: never reached a gap", c.rule)
		}
		if it.peakPending > maxGapInstants || cap(it.remain.backup) > 2*limit {
			t.Fatalf("%.60s: peak pending %d, remain capacity %d, bound %d", c.rule, it.peakPending, cap(it.remain.backup), limit)
		}
	}
}

// A Set query over a dense rule, with RDATE and EXDATE, also returns its
// first occurrence without building the month.
func TestDensePeriodSetFirstNext(t *testing.T) {
	s := Set{}
	s.RRule(denseRule(t, "FREQ=MONTHLY;BYMONTHDAY="+denseList(1, 31)))
	s.ExDate(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	s.RDate(time.Date(2025, 12, 31, 23, 0, 0, 0, time.UTC))
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	next := s.Iterator() // reads each source's first occurrence
	for _, want := range []time.Time{
		time.Date(2025, 12, 31, 23, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 1, 0, 0, 1, 0, time.UTC),
	} {
		if got, ok := next(); !ok || !got.Equal(want) {
			t.Fatalf("got %v, %v; want %v", got, ok, want)
		}
	}
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > 1<<20 {
		t.Fatalf("first Set results allocated %d bytes, want at most 1 MiB", got)
	}
}

// Outside a gap, a zoned dense rule also holds at most one occurrence.
func TestDensePeriodZonedIncremental(t *testing.T) {
	r, err := StrToRRule("DTSTART;TZID=Europe/London:20260601T000000\nRRULE:FREQ=MONTHLY;BYMONTHDAY=" + denseList(1, 31) +
		";BYHOUR=" + denseList(0, 23) + ";BYMINUTE=" + denseList(0, 59) + ";BYSECOND=" + denseList(0, 59))
	if err != nil {
		t.Fatal(err)
	}
	it := r.newIterator()
	for i := 0; i < 1000; i++ {
		if _, ok := it.next(); !ok || it.remain.Len() > 1 {
			t.Fatalf("next %d: ok %v, %d buffered", i, ok, it.remain.Len())
		}
	}
}

// COUNT ending in the middle of a paused expansion ends iteration for good.
func TestDensePeriodCountMidExpansion(t *testing.T) {
	it := denseRule(t, "FREQ=MONTHLY;COUNT=5;BYMONTHDAY="+denseList(1, 31)).newIterator()
	for i := 0; i < 5; i++ {
		if _, ok := it.next(); !ok {
			t.Fatalf("result %d missing", i)
		}
	}
	for i := 0; i < 2; i++ {
		if got, ok := it.next(); ok {
			t.Fatalf("finished iterator returned %v", got)
		}
	}
	if it.expanding || !it.finished {
		t.Fatalf("expanding %v, finished %v after COUNT", it.expanding, it.finished)
	}
}

// Small timesets force pauses at the last clock of a day, the last selected
// day of a period and the period boundary. Each case is checked against the
// independent oracle, or against hand-written instants where the oracle does
// not apply.
func TestDensePeriodResumeBoundaries(t *testing.T) {
	for _, rule := range []string{
		// Last clock and last day of each period, COUNT ending mid-period.
		"DTSTART:20261230T000000Z\nRRULE:FREQ=WEEKLY;BYDAY=TU,WE,TH,SU;BYHOUR=0,23;BYMINUTE=59;BYSECOND=59;COUNT=37",
		"DTSTART:20260131T235959Z\nRRULE:FREQ=MONTHLY;BYMONTHDAY=30,31;BYHOUR=0,23;BYMINUTE=0,59;BYSECOND=59;COUNT=41",
		// COUNT ending on the last candidate of a period.
		"DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;BYHOUR=1,2;BYMINUTE=0;BYSECOND=0;COUNT=6",
		// UNTIL equal to a candidate, inside a period and at its end.
		"DTSTART:20260101T000000Z\nRRULE:FREQ=MONTHLY;BYMONTHDAY=1,2,3;BYHOUR=1,2;BYMINUTE=0;BYSECOND=0;UNTIL=20260302T010000Z",
		"DTSTART:20260101T000000Z\nRRULE:FREQ=MONTHLY;BYMONTHDAY=1,2,3;BYHOUR=1,2;BYMINUTE=0;BYSECOND=0;UNTIL=20260303T020000Z",
		// DTSTART late in its first period: earlier candidates do not pause.
		"DTSTART:20261231T235958Z\nRRULE:FREQ=YEARLY;BYMONTH=1,12;BYMONTHDAY=1,31;BYHOUR=0,23;BYMINUTE=0,59;BYSECOND=0,58,59;COUNT=8",
		// Filtered sub-daily periods: most days fail BYDAY or BYMONTHDAY.
		"DTSTART:20260101T000000Z\nRRULE:FREQ=HOURLY;INTERVAL=5;BYDAY=SU;BYMINUTE=0,30;BYSECOND=0,1;COUNT=60",
		"DTSTART:20260101T000000Z\nRRULE:FREQ=MINUTELY;INTERVAL=7;BYMONTHDAY=1,15;BYHOUR=3,4;BYSECOND=0,30;COUNT=80",
		"DTSTART:20260101T000000Z\nRRULE:FREQ=SECONDLY;INTERVAL=13;BYMONTHDAY=1,2;BYHOUR=0;BYMINUTE=0,1;COUNT=15",
		// Spring-forward and fall-back days in a dense hour.
		"DTSTART;TZID=America/New_York:20260308T015900\nRRULE:FREQ=DAILY;BYHOUR=1,2,3;BYMINUTE=58,59,0;BYSECOND=0,59;COUNT=40",
		"DTSTART;TZID=America/New_York:20261101T005900\nRRULE:FREQ=DAILY;BYHOUR=0,1,2;BYMINUTE=59,0;BYSECOND=0,59;COUNT=40",
	} {
		dstAgree(t, rule)
	}
}

// A sub-daily DTSTART that its own BY lists reject starts with no timeset;
// the first period offers nothing and the cursor moves on.
func TestDensePeriodEmptyFirstTimeset(t *testing.T) {
	rule := "DTSTART:20260101T001000Z\nRRULE:FREQ=HOURLY;BYHOUR=3,4;BYMINUTE=5,6;BYSECOND=0,1;COUNT=10"
	r, err := StrToRRule(rule)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(r.newIterator().timeset); n != 0 {
		t.Fatalf("first timeset has %d clocks, want none", n)
	}
	dstAgree(t, rule)
}

// At the calendar horizon the pending gap instants are drained, and a
// finished iterator stays finished.
func TestDensePeriodExhaust(t *testing.T) {
	r, err := StrToRRule("DTSTART:99991231T235957Z\nRRULE:FREQ=YEARLY;BYMONTH=12;BYMONTHDAY=31;BYHOUR=23;BYMINUTE=59;BYSECOND=57,58,59")
	if err != nil {
		t.Fatal(err)
	}
	next := r.Iterator()
	for i := 0; i < 3; i++ {
		if _, ok := next(); !ok {
			t.Fatalf("result %d missing", i)
		}
	}
	for i := 0; i < 3; i++ {
		if got, ok := next(); ok {
			t.Fatalf("exhausted iterator returned %v", got)
		}
	}
}
