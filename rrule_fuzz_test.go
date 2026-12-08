//go:build go1.18
// +build go1.18

package rrule

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The decoder bounds work inside a single Next, independently of COUNT/UNTIL.
// Calendar frequencies start in January 9999: at most 365 daily periods, 53
// weekly periods, 12 months or one year remain, even for impossible selections.
// Subdaily frequencies start in the final minute of 9999, omit calendar filters
// and omit time filters at/above their frequency (the known unreachable-BY-list
// hang). Thus at most 60 seconds, one minute or one hour can be advanced. Only
// lower-order time expansions and reachable BYSETPOS +/-1 are used there.
// Each list has at most two entries: calendar timesets have at most 2^3 = 8
// entries, and the largest dayset has 366 entries. COUNT limits returned output,
// not search; the finite civil horizon and omitted filters bound search.
func fuzzIterateOption(freq, interval uint8, data []byte) ROption {
	maxInt := int(^uint(0) >> 1)
	intervals := []int{-1, 0, 1, 2, 7, 12, 24, 60, 366, maxInt - 1, maxInt, -maxInt - 1, 2147483647}
	option := ROption{
		Freq:     Frequency(freq % 7),
		Interval: intervals[int(interval)%len(intervals)],
		Dtstart:  time.Date(9999, 1, 1, 10, 0, 0, 0, time.UTC),
		Until:    time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC),
		Count:    3,
	}
	index := 0
	read := func() byte {
		index++
		if index > len(data) {
			return 0
		}
		return data[index-1]
	}
	// Always consume three bytes per field. A missing/zero length means no
	// selection. Boundary selectors also include invalid values; remaining
	// selectors explore signed byte values, without allocating from input size.
	list := func(boundaries []int) []int {
		n, a, b := int(read()%3), read(), read()
		var result []int
		for _, selector := range []byte{a, b}[:n] {
			value := int(int8(selector))
			if int(selector) < len(boundaries) {
				value = boundaries[int(selector)]
			}
			result = append(result, value)
		}
		return result
	}
	option.Bysetpos = list([]int{-367, -366, -2, -1, 0, 1, 2, 366, 367})
	option.Bymonth = list([]int{-1, 0, 1, 12, 13})
	option.Bymonthday = list([]int{-32, -31, -1, 0, 1, 31, 32})
	option.Byyearday = list([]int{-367, -366, -1, 0, 1, 366, 367})
	option.Byweekno = list([]int{-54, -53, -1, 0, 1, 53, 54})
	for i, ordinal := range list([]int{-54, -53, -8, -6, -5, -1, 0, 1, 5, 6, 8, 53, 54}) {
		weekday := []Weekday{MO, TU, WE, TH, FR, SA, SU}[(int(freq)+i)%7]
		option.Byweekday = append(option.Byweekday, weekday.Nth(ordinal))
	}
	option.Byhour = list([]int{-1, 0, 1, 10, 23, 24})
	option.Byminute = list([]int{-1, 0, 1, 30, 59, 60})
	option.Bysecond = list([]int{-1, 0, 1, 30, 59, 60})
	option.Byeaster = list([]int{-maxInt - 1, maxInt, -100, -81, -80, -1, 0, 1, 257, 258, 300})
	if option.Freq >= HOURLY {
		option.Dtstart = time.Date(9999, 12, 31, 23, 59, 0, 0, time.UTC)
		option.Bymonth, option.Bymonthday, option.Byyearday = nil, nil, nil
		option.Byweekno, option.Byweekday, option.Byeaster = nil, nil, nil
		option.Byhour = nil
		if option.Freq >= MINUTELY {
			option.Byminute = nil
		}
		if option.Freq == SECONDLY {
			option.Bysecond = nil
		}
		if len(option.Bysetpos) > 0 {
			option.Bysetpos = []int{1}
			if option.Interval%2 == 0 {
				option.Bysetpos[0] = -1
			}
		}
	}
	return option
}

// Keep both public paths as named subtests, so each deterministic seed can be
// replayed independently against unfixed production without recovering a panic.
func fuzzIteratePaths(t *testing.T, option ROption, requireFirst bool) {
	t.Helper()
	for _, path := range []string{"options", "text"} {
		t.Run(path, func(t *testing.T) {
			var rule *RRule
			var err error
			if path == "options" {
				rule, err = NewRRule(option)
			} else {
				// Code-built options may be a form RFC 5545 forbids; parse as
				// v1.10.0 did and check the default against it.
				rule, err = parseBothModes(t, option.String())
			}
			if err != nil {
				if requireFirst {
					t.Fatal(err)
				}
				return // Invalid boundaries are expected constructor refusals.
			}
			next := rule.Iterator()
			previous := option.Dtstart
			for i := 0; i <= option.Count; i++ {
				got, ok := next()
				if i == 0 && requireFirst && (!ok || !got.Equal(option.Dtstart)) {
					t.Fatalf("positive control: got %v, %v; want %v", got, ok, option.Dtstart)
				}
				if !ok {
					return
				}
				if i == option.Count || got.Before(previous) || got.Year() > MAXYEAR || got.After(option.Until) {
					t.Fatalf("invalid occurrence %d: %v (previous %v), rule %s", i, got, previous, option.String())
				}
				previous = got
			}
		})
	}
}

func TestFuzzIterateControls(t *testing.T) {
	// Same decoder, horizon and constructor/iterator harness as fuzzing. These
	// exact nonempty controls prevent rejection or an idle iterator passing.
	for freq := uint8(0); freq < 7; freq++ {
		option := fuzzIterateOption(freq, 2, nil)
		t.Run(option.Freq.String(), func(t *testing.T) {
			fuzzIteratePaths(t, option, true)
		})
	}
}

func FuzzIterate(f *testing.F) {
	seed := func(field, selector byte) []byte {
		data := make([]byte, 30)
		data[int(field)*3], data[int(field)*3+1] = 1, selector
		return data
	}
	// Each original panic family is isolated, without another filter hiding it.
	f.Add(uint8(MONTHLY), uint8(2), seed(5, 3)) // BYDAY=-6, January 9999.
	f.Add(uint8(YEARLY), uint8(2), seed(9, 10)) // BYEASTER=300, mask overflow.
	f.Add(uint8(MONTHLY), uint8(10), []byte{})  // Native MaxInt interval.
	for freq := uint8(0); freq < 7; freq++ {
		f.Add(freq, uint8(2), []byte{}) // Nonempty ordinary control.
		for interval := uint8(0); interval < 13; interval++ {
			f.Add(freq, interval, []byte{})
		}
	}
	// Commit every explicit field boundary, not only randomly discovered cases.
	for field, boundaries := range []int{9, 5, 7, 7, 7, 13, 6, 6, 6, 11} {
		for selector := 0; selector < boundaries; selector++ {
			f.Add(uint8(MONTHLY), uint8(2), seed(byte(field), byte(selector)))
		}
	}
	f.Fuzz(func(t *testing.T, freq, interval uint8, data []byte) {
		fuzzIteratePaths(t, fuzzIterateOption(freq, interval, data), false)
	})
}

// fuzzGapZones are zones with a spring-forward gap. Recurring rules continue
// into 9999, so starting near the 9999 gap bounds search by the civil horizon,
// as FuzzIterate does. Apia's skipped day exists only in 2011, so Apia uses
// shapes that produce an instance in every period (see fuzzZonedRule).
var fuzzGapZones = []string{"America/New_York", "Australia/Sydney", "Australia/Lord_Howe", "America/Santiago", "Asia/Beirut", "America/Nuuk", "Pacific/Apia"}

// fuzzFirstGap returns the local wall time just before the first offset
// increase at or after from, scanning in 15-minute steps.
func fuzzFirstGap(t *testing.T, zone string, from time.Time) time.Time {
	t.Helper()
	loc := dstLocation(t, zone)
	_, prev := from.In(loc).Zone()
	for u := from; u.Before(from.AddDate(1, 0, 0)); u = u.Add(15 * time.Minute) {
		_, off := u.In(loc).Zone()
		if off > prev {
			return u.Add(-time.Second).In(loc)
		}
		prev = off
	}
	t.Fatalf("%s: no gap within a year of %s", zone, from)
	return time.Time{}
}

// fuzzZonedRule builds a bounded zoned rule near a gap from fuzz bytes.
func fuzzZonedRule(t *testing.T, data []byte) string {
	t.Helper()
	index := 0
	read := func() int {
		index++
		if index > len(data) {
			return 0
		}
		return int(data[index-1])
	}
	zone := fuzzGapZones[read()%len(fuzzGapZones)]
	from := time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
	if zone == "Pacific/Apia" {
		from = time.Date(2011, 12, 1, 0, 0, 0, 0, time.UTC)
	}
	gap := fuzzFirstGap(t, zone, from) // last second before the gap, local
	freq := Frequency(read() % 7)
	interval := []int{1, 2, 3, 5, 7, 11, 13, 20, 30}[read()%9]
	pick := func(choices []int) string {
		var out []string
		mask := read()
		for i, c := range choices {
			if mask&(1<<uint(i)) != 0 {
				out = append(out, fmt.Sprint(c))
			}
		}
		return strings.Join(out, ",")
	}
	gapHour, gapDay := gap.Hour()+1, gap.Day()
	if gapHour == 24 {
		gapHour = 0
	}
	start := gap.Add(time.Second)
	var parts []string
	if freq <= DAILY {
		start = time.Date(gap.Year(), gap.Month(), gapDay-read()%4, read()%24, []int{0, 15, 20, 30, 45}[read()%5], 0, 0, time.UTC)
		calendar := zone != "Pacific/Apia" && read()%2 == 0
		if calendar {
			if s := pick([]int{int(gap.Month()), int(gap.Month())%12 + 1}); s != "" {
				parts = append(parts, "BYMONTH="+s)
			}
			if s := pick([]int{gapDay - 1, gapDay, gapDay + 1, 30, 31}); s != "" {
				parts = append(parts, "BYMONTHDAY="+s)
			}
			days := []string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}
			var byday []string
			mask := read()
			for i := -1; i <= 1; i++ {
				if mask&(1<<uint(i+1)) != 0 {
					byday = append(byday, days[toPyWeekday(gap.AddDate(0, 0, i).Weekday())])
				}
			}
			if len(byday) != 0 {
				parts = append(parts, "BYDAY="+strings.Join(byday, ","))
			}
		}
		if s := pick([]int{0, gapHour - 1 + 24*btoi(gapHour == 0), gapHour, (gapHour + 1) % 24, 23}); s != "" {
			parts = append(parts, "BYHOUR="+s)
		}
		if s := pick([]int{0, 20, 30, 45}); s != "" {
			parts = append(parts, "BYMINUTE="+s)
		}
		if s := pick([]int{0, 30}); s != "" {
			parts = append(parts, "BYSECOND="+s)
		}
		positions := []string{"", "1", "2", "3", "-1", "-2", "-3", "1,-1", "2,-2"}
		if zone == "Pacific/Apia" {
			positions = []string{"", "1", "-1"}
		}
		if p := positions[read()%len(positions)]; p != "" {
			parts = append(parts, "BYSETPOS="+p)
		}
	} else {
		// Sub-daily: start up to three hours before the gap; only lower-order
		// expansions, and BYSETPOS limited to +/-1 (as FuzzIterate does).
		start = start.Add(-time.Duration(1+read()%180) * time.Minute)
		start = time.Date(start.Year(), start.Month(), start.Day(), start.Hour(), start.Minute(), []int{0, 10, 30, 45}[read()%4], 0, time.UTC)
		if freq == HOURLY {
			if s := pick([]int{0, 15, 20, 30, 45, 59}); s != "" {
				parts = append(parts, "BYMINUTE="+s)
			}
		}
		if freq <= MINUTELY {
			if s := pick([]int{0, 15, 30, 45}); s != "" {
				parts = append(parts, "BYSECOND="+s)
			}
		}
		if p := []string{"", "1", "-1"}[read()%3]; p != "" {
			parts = append(parts, "BYSETPOS="+p)
		}
	}
	parts = append(parts, fmt.Sprintf("WKST=%s", []string{"MO", "SU", "TH"}[read()%3]))
	parts = append(parts, fmt.Sprintf("COUNT=%d", 1+read()%30))
	return fmt.Sprintf("DTSTART;TZID=%s:%s\nRRULE:FREQ=%s;INTERVAL=%d;%s", zone, start.Format("20060102T150405"), freq, interval, strings.Join(parts, ";"))
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// FuzzIterateZoned compares zoned rules near spring-forward gaps with the
// reference oracle: no panic, bounded time, strictly ascending and unique,
// and exactly the oracle's sequence (RFC 5545 Erratum 4271).
func FuzzIterateZoned(f *testing.F) {
	for _, seed := range [][]byte{
		{0, 3, 0}, {2, 5, 2}, {2, 4, 7}, {3, 6, 0}, {4, 4, 1}, {5, 1, 0, 1, 23, 3, 1, 7, 3, 1, 3, 1, 9},
		{6, 2, 0, 1, 9}, {6, 3, 0, 0, 9, 0, 0, 0, 3, 0, 1, 2, 5}, {1, 0, 1, 0, 2, 1, 0, 7, 3, 3, 3, 1, 4},
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		input := fuzzZonedRule(t, data)
		began := time.Now()
		r, err := parseBothModes(t, input)
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		got := r.All()
		if elapsed := time.Since(began); elapsed > 10*time.Second {
			t.Fatalf("%q took %s", input, elapsed)
		}
		ref, err := oracleFromString(t, input).expand(400000)
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		if len(got) != len(ref) {
			t.Fatalf("%q: iterator %v, oracle %v", input, dstUTCList(got), dstUTCList(ref))
		}
		for i := range ref {
			if !got[i].Equal(ref[i]) || i > 0 && !got[i].After(got[i-1]) {
				t.Fatalf("%q: [%d] iterator %v, oracle %v", input, i, dstUTCList(got), dstUTCList(ref))
			}
		}
	})
}

// fuzzYear0Pair moves a decoded rule to a DTSTART in year 0 and to the same
// date in year 2000, with a bounded UNTIL translated alike. The Gregorian
// calendar repeats every 400 years, so the year-0 occurrences must equal the
// year-2000 ones moved back 2000 years (kentonium3/rrule-go#27). BYEASTER is
// dropped: the Easter computus does not repeat on that cycle.
func fuzzYear0Pair(option ROption) (year0, ref ROption) {
	option.Byeaster = nil
	d := option.Dtstart
	year0 = option
	year0.Dtstart = time.Date(0, d.Month(), d.Day(), d.Hour(), d.Minute(), d.Second(), 0, time.UTC)
	if option.Freq >= HOURLY {
		year0.Until = year0.Dtstart.AddDate(0, 0, 40)
	} else {
		year0.Until = year0.Dtstart.AddDate(8, 0, 0)
	}
	ref = year0
	ref.Dtstart = year0.Dtstart.AddDate(2000, 0, 0)
	ref.Until = year0.Until.AddDate(2000, 0, 0)
	return year0, ref
}

func fuzzYear0Check(t *testing.T, option ROption) {
	t.Helper()
	year0, ref := fuzzYear0Pair(option)
	r0, err0 := NewRRule(year0)
	rr, errr := NewRRule(ref)
	if (err0 == nil) != (errr == nil) {
		t.Fatalf("constructor disagreement: year 0 %v, year 2000 %v", err0, errr)
	}
	if err0 != nil {
		return
	}
	next0, nextr := r0.Iterator(), rr.Iterator()
	for i := 0; i < 16; i++ {
		got, ok0 := next0()
		want, okr := nextr()
		if ok0 != okr || (ok0 && !got.Equal(want.AddDate(-2000, 0, 0))) {
			t.Fatalf("occurrence %d: year 0 %v (%v), year 2000 moved back %v (%v); rule %s", i, got, ok0, want.AddDate(-2000, 0, 0), okr, year0.String())
		}
		if !ok0 {
			return
		}
	}
}

func TestFuzzIterateYear0Controls(t *testing.T) {
	for freq := uint8(0); freq < 7; freq++ {
		option := fuzzIterateOption(freq, 2, nil)
		t.Run(option.Freq.String(), func(t *testing.T) {
			year0, _ := fuzzYear0Pair(option)
			r, err := NewRRule(year0)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.All(); len(got) == 0 || !got[0].Equal(year0.Dtstart) {
				t.Fatalf("positive control: %v", got)
			}
			fuzzYear0Check(t, option)
		})
	}
}

func FuzzIterateYear0(f *testing.F) {
	for freq := uint8(0); freq < 7; freq++ {
		for interval := uint8(0); interval < 13; interval++ {
			f.Add(freq, interval, []byte{})
		}
	}
	for field, boundaries := range []int{9, 5, 7, 7, 7, 13, 6, 6, 6} {
		for selector := 0; selector < boundaries; selector++ {
			data := make([]byte, 30)
			data[field*3], data[field*3+1] = 1, byte(selector)
			f.Add(uint8(YEARLY), uint8(2), data)
			f.Add(uint8(MONTHLY), uint8(2), data)
		}
	}
	f.Fuzz(func(t *testing.T, freq, interval uint8, data []byte) {
		fuzzYear0Check(t, fuzzIterateOption(freq, interval, data))
	})
}
