package rrule

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// The reference oracle expands a zoned rule by brute force, independently of
// rIterator, civilDay and rankSegments. Per period it resolves every candidate,
// sorts, removes duplicates and applies BYSETPOS. It then collects past the
// last instant needed, orders globally, and applies DTSTART, UNTIL and COUNT.
// It supports only the option subset the DST tests use and rejects the rest.

type oracleRule struct {
	freq                                            Frequency
	interval, count                                 int
	start                                           civilFields
	loc                                             *time.Location
	until                                           time.Time
	bymonth, bymonthday, byhour, byminute, bysecond []int
	bysetpos                                        []int
	byday                                           []Weekday
	wkst                                            int
}

// oracleWall is a civil date-time as seconds, read as if it were UTC.
func oracleWall(y int, m time.Month, d, h, mi, s int) int64 {
	return time.Date(y, m, d, h, mi, s, 0, time.UTC).Unix()
}
func oracleLocalWall(t time.Time) int64 { _, off := t.Zone(); return t.Unix() + int64(off) }

// oracleResolve returns the earliest instant showing the wall time. A
// nonexistent wall time uses the offset in force just before it (RFC 5545
// section 3.3.5): the offset of the latest instant whose wall time is earlier.
func oracleResolve(wall int64, loc *time.Location) time.Time {
	found := false
	var best time.Time
	seen := map[int]bool{}
	// Transitions are more than 72 hours apart, so 6-hourly samples across
	// ±42 hours see both offsets of any transition near the wall time.
	for k := int64(-7); k <= 7; k++ {
		_, off := time.Unix(wall+k*6*3600, 0).In(loc).Zone()
		if seen[off] {
			continue
		}
		seen[off] = true
		u := time.Unix(wall-int64(off), 0).In(loc)
		if oracleLocalWall(u) == wall && (!found || u.Before(best)) {
			best, found = u, true
		}
	}
	if found {
		return best
	}
	lo, hi := wall-50*3600, wall+50*3600
	for hi-lo > 1 {
		mid := lo + (hi-lo)/2
		if oracleLocalWall(time.Unix(mid, 0).In(loc)) < wall {
			lo = mid
		} else {
			hi = mid
		}
	}
	_, off := time.Unix(lo, 0).In(loc).Zone()
	return time.Unix(wall-int64(off), 0).In(loc)
}

func oracleFromString(t *testing.T, input string) oracleRule {
	t.Helper()
	// The oracle reads the rule exactly as the iterator under test was built:
	// leniently, because fuzzed rules may be forms RFC 5545 forbids.
	o, err := Parser{Lenient: true}.ROption(input, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	r, err := oracleFromOption(o)
	if err != nil {
		t.Fatalf("%q: %v", input, err)
	}
	return r
}

// oracleFromOption builds the oracle rule from parsed options. A DTSTART
// supplied as a time.Time (no parsed descriptor) starts at its own wall clock.
func oracleFromOption(o *ROption) (oracleRule, error) {
	if len(o.Byyearday) != 0 || len(o.Byweekno) != 0 || len(o.Byeaster) != 0 {
		return oracleRule{}, fmt.Errorf("oracle does not support BYYEARDAY, BYWEEKNO or BYEASTER")
	}
	start := civilFromTime(o.Dtstart)
	if p := o.parsedStart(); p != nil {
		start = p.nominal
	}
	r := oracleRule{freq: o.Freq, interval: o.Interval, count: o.Count, start: start, loc: o.Dtstart.Location(),
		until: o.Until, bymonth: o.Bymonth, bymonthday: o.Bymonthday, byhour: o.Byhour, byminute: o.Byminute,
		bysecond: o.Bysecond, bysetpos: o.Bysetpos, byday: o.Byweekday, wkst: o.Wkst.weekday}
	if r.interval < 1 {
		r.interval = 1
	}
	if len(r.bymonthday) == 0 && len(r.byday) == 0 {
		switch r.freq {
		case YEARLY:
			if len(r.bymonth) == 0 {
				r.bymonth = []int{int(start.month)}
			}
			r.bymonthday = []int{start.day}
		case MONTHLY:
			r.bymonthday = []int{start.day}
		case WEEKLY:
			r.byday = []Weekday{{weekday: toPyWeekday(start.utc().Weekday())}}
		}
	}
	if r.freq < HOURLY && len(r.byhour) == 0 {
		r.byhour = []int{start.hour}
	}
	if r.freq < MINUTELY && len(r.byminute) == 0 {
		r.byminute = []int{start.minute}
	}
	if r.freq < SECONDLY && len(r.bysecond) == 0 {
		r.bysecond = []int{start.second}
	}
	return r, nil
}

func oracleHas(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// oracleDayOK applies the day-level BY rules to one civil date.
func (r oracleRule) dayOK(d time.Time) bool {
	y, m, day := d.Date()
	if len(r.bymonth) != 0 && !oracleHas(r.bymonth, int(m)) {
		return false
	}
	if len(r.bymonthday) != 0 {
		last := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
		if !oracleHas(r.bymonthday, day) && !oracleHas(r.bymonthday, day-last-1) {
			return false
		}
	}
	if len(r.byday) != 0 {
		wd := toPyWeekday(d.Weekday())
		ok := false
		for _, w := range r.byday {
			if w.weekday != wd {
				continue
			}
			if w.n == 0 || r.freq > MONTHLY {
				ok = true
				break
			}
			// Ordinal within the month (MONTHLY, or YEARLY with BYMONTH) or the year.
			first, last := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC), time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
			if r.freq == YEARLY && len(r.bymonth) == 0 {
				first, last = time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC)
			}
			if w.n > 0 && int(d.Sub(first).Hours()/24)/7+1 == w.n || w.n < 0 && int(last.Sub(d).Hours()/24)/7+1 == -w.n {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func oracleValues(list []int, n int) []int {
	if len(list) != 0 {
		return list
	}
	v := make([]int, n)
	for i := range v {
		v[i] = i
	}
	return v
}

// period returns the k-th period's candidate walls and the wall of its start.
func (r oracleRule) period(k int) (walls []int64, start int64) {
	s := r.start
	var days []time.Time
	clocks := [][3]int{}
	switch r.freq {
	case YEARLY:
		y := s.year + k*r.interval
		for d := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() == y; d = d.AddDate(0, 0, 1) {
			days = append(days, d)
		}
	case MONTHLY:
		first := time.Date(s.year, s.month+time.Month(k*r.interval), 1, 0, 0, 0, 0, time.UTC)
		for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
			days = append(days, d)
		}
	case WEEKLY:
		d0 := time.Date(s.year, s.month, s.day, 0, 0, 0, 0, time.UTC)
		d0 = d0.AddDate(0, 0, -pymod(toPyWeekday(d0.Weekday())-r.wkst, 7)+7*k*r.interval)
		for i := 0; i < 7; i++ {
			// Like python-dateutil, the library's first weekly period starts on
			// DTSTART's own day, not on the week's first day; this matters for
			// BYSETPOS and is unchanged by Erratum 4271.
			if d := d0.AddDate(0, 0, i); k != 0 || !d.Before(time.Date(s.year, s.month, s.day, 0, 0, 0, 0, time.UTC)) {
				days = append(days, d)
			}
		}
	case DAILY:
		days = append(days, time.Date(s.year, s.month, s.day+k*r.interval, 0, 0, 0, 0, time.UTC))
	default:
		unit := map[Frequency]int{HOURLY: 3600, MINUTELY: 60, SECONDLY: 1}[r.freq]
		base := oracleWall(s.year, s.month, s.day, s.hour, s.minute, s.second)
		// Floor to the frequency unit within the day; Go's % truncates toward
		// zero, so a pre-1970 wall time needs the remainder made non-negative.
		clock := base % 86400
		if clock < 0 {
			clock += 86400
		}
		base -= clock % int64(unit)
		w := time.Unix(base+int64(k*r.interval*unit), 0).UTC()
		days = append(days, time.Date(w.Year(), w.Month(), w.Day(), 0, 0, 0, 0, time.UTC))
		h, mi, sec := w.Clock()
		switch r.freq {
		case HOURLY:
			for _, m := range oracleValues(r.byminute, 60) {
				for _, x := range oracleValues(r.bysecond, 60) {
					clocks = append(clocks, [3]int{h, m, x})
				}
			}
		case MINUTELY:
			for _, x := range oracleValues(r.bysecond, 60) {
				clocks = append(clocks, [3]int{h, mi, x})
			}
		default:
			clocks = append(clocks, [3]int{h, mi, sec})
		}
		start = w.Unix()
	}
	if r.freq <= DAILY {
		for _, h := range r.byhour {
			for _, m := range r.byminute {
				for _, x := range r.bysecond {
					clocks = append(clocks, [3]int{h, m, x})
				}
			}
		}
		start = days[0].Unix()
	}
	for _, d := range days {
		if !r.dayOK(d) {
			continue
		}
		for _, c := range clocks {
			if r.freq > DAILY && (len(r.byhour) != 0 && !oracleHas(r.byhour, c[0]) ||
				len(r.byminute) != 0 && !oracleHas(r.byminute, c[1]) ||
				len(r.bysecond) != 0 && !oracleHas(r.bysecond, c[2])) {
				continue
			}
			walls = append(walls, d.Unix()+int64(c[0]*3600+c[1]*60+c[2]))
		}
	}
	return walls, start
}

func oracleSortUnique(v []time.Time) []time.Time {
	sort.Slice(v, func(i, j int) bool { return v[i].Before(v[j]) })
	out := v[:0]
	for i, t := range v {
		if i == 0 || !t.Equal(out[len(out)-1]) {
			out = append(out, t)
		}
	}
	return out
}

// expand returns the rule's occurrences, or an error if maxPeriods is reached
// before the result is settled.
func (r oracleRule) expand(maxPeriods int) ([]time.Time, error) {
	dtstart := oracleResolve(oracleWall(r.start.year, r.start.month, r.start.day, r.start.hour, r.start.minute, r.start.second), r.loc)
	if r.until.IsZero() {
		// The library's implicit UNTIL: DTSTART plus the largest time.Duration.
		r.until = dtstart.Add(time.Duration(1<<63 - 1))
	}
	var all []time.Time
	final := func() []time.Time {
		var out []time.Time
		for _, t := range oracleSortUnique(append([]time.Time(nil), all...)) {
			if t.Before(dtstart) || !r.until.IsZero() && t.After(r.until) {
				continue
			}
			out = append(out, t)
			if r.count != 0 && len(out) == r.count {
				break
			}
		}
		return out
	}
	// Any later candidate's wall is at least the period start, and its instant
	// is at most 14 hours (the largest UTC offset) earlier than its wall.
	const margin = 15 * 3600
	// settled is the COUNT-th instant so far; it is recomputed only when a new
	// instant could precede it.
	var settled time.Time
	haveSettled := false
	for k := 0; k < maxPeriods; k++ {
		walls, start := r.period(k)
		// The library's calendar ends with MAXYEAR.
		if start >= oracleWall(MAXYEAR+1, 1, 1, 0, 0, 0) {
			return final(), nil
		}
		if !r.until.IsZero() && start > r.until.Unix()+margin {
			return final(), nil
		}
		if haveSettled && start > settled.Unix()+margin {
			return final(), nil
		}
		var set []time.Time
		for _, w := range walls {
			set = append(set, oracleResolve(w, r.loc))
		}
		set = oracleSortUnique(set)
		if len(r.bysetpos) != 0 {
			var picked []time.Time
			for _, pos := range r.bysetpos {
				i := pos - 1
				if pos < 0 {
					i = len(set) + pos
				}
				if i >= 0 && i < len(set) {
					picked = append(picked, set[i])
				}
			}
			set = picked
		}
		all = append(all, set...)
		earliest := false
		for _, t := range set {
			earliest = earliest || !haveSettled || t.Before(settled)
		}
		if r.count != 0 && earliest {
			out := final()
			haveSettled = len(out) == r.count
			if haveSettled {
				settled = out[len(out)-1]
			}
		}
	}
	if r.count == 0 && r.until.IsZero() {
		return final(), nil
	}
	return nil, fmt.Errorf("oracle did not settle within %d periods", maxPeriods)
}

// dstOracle expands input with the oracle and fails the test if it cannot.
func dstOracle(t *testing.T, input string, maxPeriods int) []time.Time {
	t.Helper()
	got, err := oracleFromString(t, input).expand(maxPeriods)
	if err != nil {
		t.Fatalf("%s: %v", input, err)
	}
	return got
}

// dstAgree checks the iterator against hand-written instants and the oracle.
// With no hand-written instants it checks the oracle and strict order only.
func dstAgree(t *testing.T, input string, want ...string) []time.Time {
	t.Helper()
	r, err := StrToRRule(input)
	if err != nil {
		t.Fatal(err)
	}
	got := r.All()
	if len(want) != 0 {
		dstCheck(t, got, want...)
	}
	ref := dstOracle(t, input, 200000)
	if len(ref) != len(got) {
		t.Fatalf("%s: iterator %d instants, oracle %d\n got %v\nwant %v", input, len(got), len(ref), dstUTCList(got), dstUTCList(ref))
	}
	for i := range ref {
		if !got[i].Equal(ref[i]) {
			t.Fatalf("%s: [%d] iterator %s, oracle %s", input, i, got[i].UTC(), ref[i].UTC())
		}
		if i > 0 && !got[i].After(got[i-1]) {
			t.Fatalf("%s: nonascending at %d: %s", input, i, got[i].UTC())
		}
	}
	return got
}

func dstUTCList(v []time.Time) []string {
	out := make([]string, len(v))
	for i, t := range v {
		out[i] = t.UTC().Format(time.RFC3339)
	}
	return out
}

// The oracle must agree with v1.9.0 wherever v1.9.0 was already right: UTC,
// and zoned rules that never meet a spring-forward gap. Otherwise it could not
// be trusted on gap days.
func TestDSTOracleSelfCheck(t *testing.T) {
	for _, input := range []string{
		"DTSTART:20270101T090000Z\nRRULE:FREQ=MONTHLY;BYMONTHDAY=30,31,-1;BYHOUR=9,10;BYSETPOS=1,-2;COUNT=20",
		"DTSTART;TZID=America/New_York:20270401T090000\nRRULE:FREQ=WEEKLY;WKST=SU;BYDAY=MO,SU;BYHOUR=1,9;BYMINUTE=0,30;COUNT=40",
		"DTSTART;TZID=America/New_York:20271101T000000\nRRULE:FREQ=HOURLY;INTERVAL=1;COUNT=30",
		"DTSTART;TZID=Australia/Sydney:20230401T023000\nRRULE:FREQ=DAILY;COUNT=5",
		"DTSTART;TZID=America/New_York:20270101T000000\nRRULE:FREQ=YEARLY;BYMONTH=5,11;BYDAY=2SU,-1MO;BYHOUR=8;COUNT=12",
		"DTSTART;TZID=Europe/Berlin:20270601T101530\nRRULE:FREQ=MINUTELY;INTERVAL=7;BYSECOND=0,15,45;COUNT=100",
		"DTSTART;TZID=Europe/Berlin:20270601T101530\nRRULE:FREQ=SECONDLY;INTERVAL=13;COUNT=100",
		"DTSTART;TZID=America/Nuuk:20240401T000000\nRRULE:FREQ=MONTHLY;BYMONTHDAY=30,31;BYHOUR=0,23;BYMINUTE=30;BYSETPOS=3,-1;COUNT=6",
	} {
		t.Run(input, func(t *testing.T) { dstAgree(t, input) })
	}
	// Before 1970 a Unix remainder is negative; sub-daily periods must floor,
	// not truncate toward zero (WP01 review finding 4).
	dstAgree(t, "DTSTART:19600101T013000Z\nRRULE:FREQ=HOURLY;BYMINUTE=45;COUNT=2", "1960-01-01T01:45:00Z", "1960-01-01T02:45:00Z")
}

// goldenRow is one changed row handed over by the golden comparison harness
// (docs/repro/08-dst-gap in the kentonium3/rrule-go-dev development repository).
type goldenRow struct {
	ID          string   `json:"id"`
	Rule        string   `json:"rule"`
	Location    string   `json:"location"`
	Start       string   `json:"start"`
	Action      string   `json:"action"`
	Occurrences []string `json:"occurrences"`
	Exhausted   bool     `json:"exhausted"`
}

var goldenExdate = regexp.MustCompile(`^EXDATE(?:;TZID=([^:;]+))?:([0-9TZ,]+)$`)

// goldenExpected expands a corpus row with the oracle, as the golden driver
// samples it: the first 16 instants, exhausted when fewer than 16 exist.
// EXDATE removes instants after COUNT has been applied. Anything the oracle
// cannot model returns an error, which the comparator treats as a failure.
func goldenExpected(t *testing.T, row goldenRow) (occurrences []string, exhausted bool, err error) {
	if row.Action != "" {
		return nil, false, fmt.Errorf("action %q is not modelled", row.Action)
	}
	var rule []string
	var exdates [][]string
	excluded := map[int64]bool{}
	for _, line := range strings.Split(row.Rule, "\n") {
		m := goldenExdate.FindStringSubmatch(line)
		if m == nil {
			if strings.HasPrefix(line, "RDATE") || strings.HasPrefix(line, "EXRULE") {
				return nil, false, fmt.Errorf("%q is not modelled", line)
			}
			if !strings.Contains(line, ":") {
				line = "RRULE:" + line // a bare rule, as the driver accepts it
			}
			rule = append(rule, line)
			continue
		}
		exdates = append(exdates, m)
	}
	// Mirror the driver: parse in the row's location, and give a fragment the
	// row's start as a time.Time, exactly as the driver does.
	loc := time.UTC
	if row.Location != "" {
		if loc, err = time.LoadLocation(row.Location); err != nil {
			return nil, false, err
		}
	}
	o, err := StrToROptionInLocation(strings.Join(rule, "\n"), loc)
	if err != nil {
		return nil, false, err
	}
	if o.Dtstart.IsZero() {
		start := row.Start
		if start == "" {
			start = "20260105T100000"
		}
		if o.Dtstart, err = time.ParseInLocation(LocalDateTimeFormat, start, loc); err != nil {
			return nil, false, err
		}
	}
	// EXDATE values without a zone use the set's default location: the shared
	// DTSTART's location when the set has one, else the row's (str.go).
	exDefault := loc
	if strings.Contains(row.Rule, "DTSTART") {
		exDefault = o.Dtstart.Location()
	}
	for _, m := range exdates {
		exLoc := exDefault
		if m[1] != "" {
			if exLoc, err = time.LoadLocation(m[1]); err != nil {
				return nil, false, err
			}
		}
		for _, v := range strings.Split(m[2], ",") {
			var x time.Time
			if strings.HasSuffix(v, "Z") {
				x, err = time.Parse("20060102T150405Z", v)
			} else {
				x, err = time.ParseInLocation("20060102T150405", v, exLoc)
			}
			if err != nil {
				return nil, false, err
			}
			excluded[x.Unix()] = true
		}
	}
	r, err := oracleFromOption(o)
	if err != nil {
		return nil, false, err
	}
	// The first 17 instants after EXDATE decide the sample and exhaustion;
	// COUNT keeps its prefix when capped.
	limit := 17 + len(excluded)
	if r.count == 0 || r.count > limit {
		r.count = limit
	}
	all, err := r.expand(400000)
	if err != nil {
		return nil, false, err
	}
	for _, x := range all {
		if excluded[x.Unix()] {
			continue
		}
		if len(occurrences) == 16 {
			return occurrences, false, nil
		}
		occurrences = append(occurrences, x.UTC().Format(time.RFC3339))
	}
	// The driver stops after 16 values without asking for a 17th.
	return occurrences, len(occurrences) < 16, nil
}

// TestGoldenChangedRowsMatchOracle is run by the development repository's golden
// comparison harness (docs/repro/08-dst-gap in kentonium3/rrule-go-dev): a
// row whose occurrences differ from v1.9.0 is accepted only if it is exactly
// the oracle's expansion. It writes one verdict per row ("ok" or a reason).
func TestGoldenChangedRowsMatchOracle(t *testing.T) {
	in, out := os.Getenv("RRULE_GOLDEN_ROWS"), os.Getenv("RRULE_GOLDEN_VERDICTS")
	if in == "" || out == "" {
		t.Skip("run by the golden comparison harness in kentonium3/rrule-go-dev")
	}
	b, err := ioutil.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	var rows []goldenRow
	if err = json.Unmarshal(b, &rows); err != nil {
		t.Fatal(err)
	}
	verdicts := map[string]string{}
	for _, row := range rows {
		row := row
		verdicts[row.ID] = "oracle could not model the row"
		t.Run(row.ID, func(t *testing.T) {
			want, exhausted, err := goldenExpected(t, row)
			switch {
			case err != nil:
				verdicts[row.ID] = "oracle: " + err.Error()
			case strings.Join(want, ",") != strings.Join(row.Occurrences, ","):
				verdicts[row.ID] = fmt.Sprintf("oracle expects %v", want)
			case exhausted != row.Exhausted:
				verdicts[row.ID] = fmt.Sprintf("oracle expects exhausted=%v", exhausted)
			default:
				verdicts[row.ID] = "ok"
			}
		})
	}
	if b, err = json.Marshal(verdicts); err == nil {
		err = ioutil.WriteFile(out, b, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}
