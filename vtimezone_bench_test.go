package rrule

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Compile benchmarks and calibration. Each fixture is
// compiled from already-unfolded lines, so the figures exclude reading and
// unfolding the text, which v1.14.0 spends on any text alike.
//
//	go test -run '^$' -bench BenchmarkVTimezoneCompile -benchmem

// vtzFixture is one compile fixture: its VTIMEZONE texts (one per zone of a
// parse) and whether compiling them must succeed.
type vtzFixture struct {
	name     string
	zones    []string
	accepted bool
}

// openPair is a STANDARD and DAYLIGHT pair with open yearly rules from year.
func openPair(year int) []string {
	return []string{
		obsText("STANDARD", fmt.Sprintf("%04d1101T020000", year), "-0400", "-0500", "RRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU", "TZNAME:EST"),
		obsText("DAYLIGHT", fmt.Sprintf("%04d0308T020000", year), "-0500", "-0400", "RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=2SU", "TZNAME:EDT"),
	}
}

// productive is an observance with one onset and no rule.
var productive = obsText("STANDARD", "00000101T000000", "+0000", "+0100")

func repeatObs(obs string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = obs
	}
	return out
}

// quarters is four alternating open observances from year 0: 40,000 onsets
// and transitions at the static cost limit.
func quarters() []string {
	return []string{
		obsText("STANDARD", "00000101T020000", "+0200", "+0100", "RRULE:FREQ=YEARLY;BYMONTH=1;BYDAY=1SU", "TZNAME:S1"),
		obsText("DAYLIGHT", "00000401T020000", "+0100", "+0200", "RRULE:FREQ=YEARLY;BYMONTH=4;BYDAY=1SU", "TZNAME:D1"),
		obsText("STANDARD", "00000701T020000", "+0200", "+0100", "RRULE:FREQ=YEARLY;BYMONTH=7;BYDAY=1SU", "TZNAME:S2"),
		obsText("DAYLIGHT", "00001001T020000", "+0100", "+0200", "RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=1SU", "TZNAME:D2"),
	}
}

// weekly is two observances alternating every week, 48 changes a year, from
// year, which reach the raw onset limit after about 2,083 years.
func weekly(year int) []string {
	return []string{
		obsText("STANDARD", fmt.Sprintf("%04d0101T020000", year), "+0200", "+0100", "RRULE:FREQ=YEARLY;BYDAY=1SU,3SU;BYMONTH=1,2,3,4,5,6,7,8,9,10,11,12", "TZNAME:S"),
		obsText("DAYLIGHT", fmt.Sprintf("%04d0101T020000", year), "+0100", "+0200", "RRULE:FREQ=YEARLY;BYDAY=2SU,4SU;BYMONTH=1,2,3,4,5,6,7,8,9,10,11,12", "TZNAME:D"),
	}
}

// vzic is a full-history zone: 300 finite observances, each a two-year rule,
// then an open pair.
func vzic() []string {
	var obs []string
	for k := 0; k < 150; k++ {
		y := 1700 + 2*k
		obs = append(obs,
			obsText("STANDARD", fmt.Sprintf("%04d1101T020000", y), "-0400", "-0500",
				fmt.Sprintf("RRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU;UNTIL=%04d1231T000000Z", y+1), fmt.Sprintf("TZNAME:S%d", k%20)),
			obsText("DAYLIGHT", fmt.Sprintf("%04d0308T020000", y), "-0500", "-0400",
				fmt.Sprintf("RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=2SU;UNTIL=%04d1231T000000Z", y+1), fmt.Sprintf("TZNAME:D%d", k%20)))
	}
	return append(obs, openPair(2000)...)
}

// rdateZone has the most RDATE values a VTIMEZONE may hold, alternating
// between two observances every five days.
func rdateZone() []string {
	var std, day []string
	start := time.Date(1800, 1, 1, 0, 0, 0, 0, time.UTC)
	var s, d []string
	for i := 0; i < maxZoneRdates; i++ {
		v := start.AddDate(0, 0, 5*i).Format(LocalDateTimeFormat)
		if i%2 == 0 {
			s = append(s, v)
		} else {
			d = append(d, v)
		}
		if len(s) == 400 {
			std, s = append(std, "RDATE:"+strings.Join(s, ",")), nil
		}
		if len(d) == 400 {
			day, d = append(day, "RDATE:"+strings.Join(d, ",")), nil
		}
	}
	if len(s) > 0 {
		std = append(std, "RDATE:"+strings.Join(s, ","))
	}
	if len(d) > 0 {
		day = append(day, "RDATE:"+strings.Join(d, ","))
	}
	return []string{
		obsText("STANDARD", "17991201T000000", "+0200", "+0100", append(std, "TZNAME:S")...),
		obsText("DAYLIGHT", "17991101T000000", "+0100", "+0200", append(day, "TZNAME:D")...),
	}
}

func zone(tzid string, obs []string) string { return vtzText(tzid, obs...) }

func zones(n int, f func(i int) string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = f(i)
	}
	return out
}

var (
	sparseSetpos = obsText("STANDARD", "00000101T000000", "+0000", "+0100",
		"RRULE:FREQ=YEARLY;BYDAY=MO,TU,WE,TH,FR,SA,SU;BYSETPOS=366")
	neverSetposCount1 = obsText("STANDARD", "00000101T000000", "+0000", "+0100",
		"RRULE:FREQ=YEARLY;BYMONTH=1,2,3,4,5,6,7,8,9,10,11;BYDAY=MO,TU,WE,TH,FR,SA,SU;BYSETPOS=366;COUNT=1")
	weekno = obsText("DAYLIGHT", "00000101T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;BYWEEKNO=1;BYDAY=MO")
	dense  = obsText("STANDARD", "96000301T000000", "+0000", "+0100",
		"RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=SU;BYHOUR=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23")
	never = obsText("DAYLIGHT", "00000101T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30")
	// Rules whose list filters are the most expensive per unit of static
	// cost measured: eight BYYEARDAY values tested on every day outside
	// February, never matching.
	yeardayFilter = obsText("DAYLIGHT", "00000101T000000", "+0000", "+0100",
		"RRULE:FREQ=YEARLY;BYMONTH=1,3,4,5,6,7,8,9,10,11,12;BYYEARDAY=32,33,34,35,36,37,38,39")
	// The dense BYSETPOS rule, at the static cost limit: weight 21 for 1,904
	// years.
	setposAtLimit = obsText("STANDARD", "80960101T000000", "+0000", "+0100",
		"RRULE:FREQ=YEARLY;BYDAY=MO,TU,WE,TH,FR,SA,SU;BYSETPOS=-1")
)

// listRule is a one-year RRULE observance with every list part as long as
// the limits allow, so parsing and building it allocate the most.
var listRule = obsText("STANDARD", "20250101T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;UNTIL=20250101T000000Z"+
	";BYMONTH="+cycleList(1, 12)+";BYMONTHDAY="+cycleList(1, 28)+";BYYEARDAY="+cycleList(1, 300)+
	";BYWEEKNO="+cycleList(1, 52)+";BYDAY="+strings.Repeat("MO,TU,WE,TH,FR,SA,SU,", 9)+"MO"+
	";BYSETPOS="+cycleList(1, 300)+";BYHOUR=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23")

// cycleList is 64 values counting from lo and wrapping after hi.
func cycleList(lo, hi int) string {
	var v []string
	for i := 0; i < maxRuleList; i++ {
		v = append(v, fmt.Sprint(lo+i%(hi-lo+1)))
	}
	return strings.Join(v, ",")
}

func vtzFixtures() []vtzFixture {
	return []vtzFixture{
		{"outlook-1601", []string{outlookEastern}, true},
		{"open-pair-year0", []string{zone("Y0", openPair(0))}, true},
		{"setpos-pair-1601", []string{setposPair}, true},
		{"sparse-setpos-dup", []string{zone("Sparse", []string{sparseSetpos, sparseSetpos})}, false},
		{"never-setpos-count1-dup", []string{zone("Never", []string{neverSetposCount1, neverSetposCount1})}, false},
		{"weekno-dup2-year0", []string{zone("Weekno", repeatObs(weekno, 2))}, true},
		{"weekno-dup3-year0", []string{zone("Weekno", repeatObs(weekno, 3))}, false},
		{"dense-dup100", []string{zone("Dense", repeatObs(dense, 100))}, false},
		{"never-zone-4", []string{zone("Never", append(repeatObs(never, 4), productive))}, true},
		{"never-zone-5", []string{zone("Never", append(repeatObs(never, 5), productive))}, false},
		{"never-parse-4", zones(4, func(i int) string { return zone(fmt.Sprintf("N%d", i), append(repeatObs(never, 4), productive)) }), true},
		{"never-parse-5", zones(5, func(i int) string { return zone(fmt.Sprintf("N%d", i), append(repeatObs(never, 4), productive)) }), false},
		{"vzic-300", []string{zone("Vzic", vzic())}, true},
		{"quarters-year0", []string{zone("Quarters", quarters())}, true},
		{"yearday-filter", []string{zone("Filter", append(repeatObs(yeardayFilter, 1), append(openPair(5000), productive)...))}, true},
		{"setpos-limit", []string{zone("Setpos", []string{setposAtLimit, productive})}, true},
		{"weekly-raw-limit", []string{zone("Weekly", weekly(7917))}, true},
		{"weekly-raw-over", []string{zone("Weekly", weekly(7916))}, false},
		{"rdates-10000", []string{zone("Rdates", rdateZone())}, true},
		{"parse-quarters-4", zones(4, func(i int) string { return zone(fmt.Sprintf("Q%d", i), quarters()) }), true},
		{"parse-weekly-4", zones(4, func(i int) string { return zone(fmt.Sprintf("W%d", i), weekly(7917)) }), true},
		{"parse-rdates-64", zones(64, func(i int) string { return zone(fmt.Sprintf("R%d", i), rdateZone()) }), false},
		{"parse-rdates-40", zones(40, func(i int) string { return zone(fmt.Sprintf("R%d", i), rdateZone()) }), false},
		{"parse-rdates-39", zones(39, func(i int) string { return zone(fmt.Sprintf("R%d", i), rdateZone()) }), true},
		{"rules-parse-6666", append(zones(6, func(i int) string { return manyRules(fmt.Sprintf("M%d", i), maxObservances) }),
			manyRules("M6", 666)), true},
		{"rules-parse-6667", append(zones(6, func(i int) string { return manyRules(fmt.Sprintf("M%d", i), maxObservances) }),
			manyRules("M6", 667)), false},
		{"rules-parse-64x1000", zones(64, func(i int) string { return manyRules(fmt.Sprintf("M%d", i), maxObservances) }), false},
		{"lists-zone-103", []string{zone("L", repeatObs(listRule, 103))}, true},
		{"lists-zone-104", []string{zone("L", repeatObs(listRule, 104))}, false},
		{"lists-parse-412", zones(4, func(i int) string { return zone(fmt.Sprintf("L%d", i), repeatObs(listRule, 103)) }), true},
		{"lists-parse-413", append(zones(4, func(i int) string { return zone(fmt.Sprintf("L%d", i), repeatObs(listRule, 103)) }),
			zone("L4", repeatObs(listRule, 1))), false},
		{"norule-parse-64x1000", zones(64, func(i int) string {
			return zone(fmt.Sprintf("N%d", i), repeatObs(obsText("STANDARD", "20250101T000000", "+0000", "+0100"), maxObservances))
		}), true},
	}
}

// sources splits each zone text into its VTIMEZONE block.
func (f vtzFixture) sources(tb testing.TB) []vtzSource {
	var out []vtzSource
	for _, text := range f.zones {
		out = append(out, zoneSource(tb, text))
	}
	return out
}

func BenchmarkVTimezoneCompile(b *testing.B) {
	for _, f := range vtzFixtures() {
		f := f
		b.Run(f.name, func(b *testing.B) {
			src := f.sources(b)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, err := compileZones(src)
				if (err == nil) != f.accepted {
					b.Fatalf("accepted %v: %v", err == nil, err)
				}
			}
		})
	}
}

// BenchmarkVTimezonePeakHeap reports the largest live heap sampled while one
// compile of the worst accepted VTIMEZONE runs, and its units of iterator
// work.
func BenchmarkVTimezonePeakHeap(b *testing.B) {
	for _, name := range []string{"quarters-year0", "weekly-raw-limit", "yearday-filter", "parse-quarters-4", "parse-weekly-4"} {
		var f vtzFixture
		for _, g := range vtzFixtures() {
			if g.name == name {
				f = g
			}
		}
		b.Run(name, func(b *testing.B) {
			src := f.sources(b)
			var peak uint64
			for i := 0; i < b.N; i++ {
				runtime.GC()
				var base runtime.MemStats
				runtime.ReadMemStats(&base)
				done := make(chan struct{})
				var max uint64
				go func() {
					var m runtime.MemStats
					for {
						runtime.ReadMemStats(&m)
						if m.HeapAlloc > max {
							max = m.HeapAlloc
						}
						select {
						case <-done:
							return
						case <-time.After(200 * time.Microsecond):
						}
					}
				}()
				if _, err := compileZones(src); err != nil {
					b.Fatal(err)
				}
				done <- struct{}{}
				if d := max - base.HeapAlloc; max > base.HeapAlloc && d > peak {
					peak = d
				}
			}
			b.ReportMetric(float64(peak), "peak-heap-B")
		})
	}
}

// Every fixture is accepted or rejected as recorded, and those the static
// cost decides are rejected before any iteration. The iterator work cap never
// fires for a statically accepted fixture, and leaves room to spare: every
// zone uses at most two thirds of it, and every parse at most two thirds of
// the parse cap.
func TestVTimezoneFixtures(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	static := map[string]bool{"sparse-setpos-dup": true, "never-setpos-count1-dup": true, "weekno-dup3-year0": true,
		"never-zone-5": true, "never-parse-5": true}
	for _, f := range vtzFixtures() {
		b := newParseBudget()
		var err error
		most := 0
		n := countIterators(func() {
			defined := map[string]bool{}
			for _, src := range f.sources(t) {
				before := b.work.used
				var tzid string
				if tzid, _, err = compileTZif(src, b); err != nil {
					return
				}
				if defined[tzid] {
					t.Fatalf("%s: TZID %s twice", f.name, tzid)
				}
				defined[tzid] = true
				if u := b.work.used - before; u > most {
					most = u
				}
			}
		})
		if (err == nil) != f.accepted {
			t.Errorf("%s: accepted %v, want %v: %v", f.name, err == nil, f.accepted, err)
		}
		if static[f.name] && (err == nil || !strings.Contains(err.Error(), "static cost")) {
			t.Errorf("%s: err %v; want a static cost error", f.name, err)
		}
		if static[f.name] && !strings.HasPrefix(f.name, "never-parse") && n != 0 {
			t.Errorf("%s: %d iterators before the static cost rejected it", f.name, n)
		}
		if f.accepted && (most > zoneWorkLimit*2/3 || b.work.used > b.work.limit*2/3) {
			t.Errorf("%s: %d units in one zone, %d in the parse; caps %d and %d", f.name, most, b.work.used, zoneWorkLimit, b.work.limit)
		}
		t.Logf("%s: %d units in the busiest zone, %d in the parse, %d iterators: %v", f.name, most, b.work.used, n, err)
	}
}
