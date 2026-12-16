package rrule

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// untilZones are the named zones of kentonium3/rrule-go#46: New York's DST,
// Sao Paulo's historical midnight gaps, Apia's skipped 2011-12-30 and Lord
// Howe's half-hour DST.
var untilZones = []string{"America/New_York", "America/Sao_Paulo", "Pacific/Apia", "Australia/Lord_Howe"}

func untilZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// TestUntilZoneScan runs each expensive case in a child process, as
// TestUntilScan does, so a red run cannot leave a CPU-bound iterator behind.
// A child that is still running after 10 s is killed.
func TestUntilZoneScan(t *testing.T) {
	if os.Getenv("RRULE_UNTIL_ZONE_CHILD") != "" {
		untilZoneChild(t)
		return
	}
	operations := []string{"iterator", "all", "between", "before", "after", "set"}
	type scanCase struct{ zone, rule, mode string }
	cases := []scanCase{{"America/Sao_Paulo", "issue46", "strict"}, {"America/Sao_Paulo", "issue46", "lenient"}}
	for _, zone := range untilZones {
		cases = append(cases, scanCase{zone, "byhour2", "strict"}, scanCase{zone, "heavy", "lenient"}, scanCase{zone, "control", "strict"})
	}
	// Bound the children running at once, and give each a watchdog well above
	// the 100 ms it is measured against, so a loaded or -race run does not
	// kill a correct child during start-up.
	slots := make(chan struct{}, runtime.NumCPU())
	for _, c := range cases {
		for _, operation := range operations {
			c, operation := c, operation
			key := strings.Join([]string{c.zone, c.rule, c.mode, operation}, ",")
			t.Run(key, func(t *testing.T) {
				t.Parallel()
				slots <- struct{}{}
				defer func() { <-slots }()
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestUntilZoneScan$", "-test.v")
				cmd.Env = append(os.Environ(), "RRULE_UNTIL_ZONE_CHILD="+key)
				output, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("child: %v (watchdog: %v)\n%s", err, ctx.Err(), output)
				}
				t.Log(strings.TrimSpace(string(output)))
			})
		}
	}
}

func untilZoneChild(t *testing.T) {
	parts := strings.Split(os.Getenv("RRULE_UNTIL_ZONE_CHILD"), ",")
	zone, rule, mode, operation := parts[0], parts[1], parts[2], parts[3]
	loc := untilZone(t, zone)
	start := time.Date(2026, 1, 5, 10, 0, 0, 0, loc)
	until := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	text := "DTSTART;TZID=" + zone + ":20260105T100000\nRRULE:FREQ=DAILY;UNTIL=20260201T000000Z;"
	want := 0
	switch rule {
	case "issue46":
		// The report's rule: BYEASTER=2 in a MINUTELY rule never matches
		// before UNTIL, which is one day after DTSTART.
		start = time.Date(2025, 2, 9, 0, 43, 1, 0, loc)
		until = time.Date(2025, 2, 10, 3, 54, 19, 0, time.UTC)
		text = "DTSTART;TZID=" + zone + ":20250209T004301\nRRULE:FREQ=MINUTELY;BYMONTH=10,5,11;BYHOUR=18,9;BYEASTER=2;UNTIL=20250210T035419Z"
	case "byhour2":
		text += "BYHOUR=10;BYSETPOS=2"
	case "heavy":
		positions := []string{}
		for i := 2; i <= 366; i++ {
			positions = append(positions, strconv.Itoa(i))
		}
		text += "BYSETPOS=" + strings.Join(positions, ",")
	case "control":
		text += "BYHOUR=10;BYSETPOS=1"
		for d := start; !d.After(until); d = time.Date(d.Year(), d.Month(), d.Day()+1, 10, 0, 0, 0, loc) {
			want++
		}
	}
	parser := Parser{Lenient: mode == "lenient"}
	set, err := parser.RRuleSet(text)
	if err != nil {
		t.Fatal(err)
	}
	r := set.GetRRule()
	if !r.GetDTStart().Equal(start) || !r.GetUntil().Equal(until) {
		t.Fatalf("parsed %v until %v", r.GetDTStart(), r.GetUntil())
	}
	begin := time.Now()
	count := 0
	switch operation {
	case "iterator":
		next := r.Iterator()
		for {
			if _, ok := next(); !ok {
				break
			}
			count++
		}
		if _, ok := next(); ok {
			t.Fatal("iterator revived after exhaustion")
		}
	case "all":
		count = len(r.All())
	case "between":
		count = len(r.Between(start, until, true))
	case "before":
		if !r.Before(until, true).IsZero() {
			count = 1
		}
	case "after":
		if !r.After(start, true).IsZero() {
			count = 1
		}
	case "set":
		count = len(set.All())
	}
	elapsed := time.Since(begin)
	if want != 0 && (operation == "before" || operation == "after") {
		want = 1
	}
	if count != want {
		t.Fatalf("count %d, want %d", count, want)
	}
	t.Logf("%s operation=%s", os.Getenv("RRULE_UNTIL_ZONE_CHILD"), elapsed)
	if elapsed >= 100*time.Millisecond {
		t.Fatalf("operation %s exceeds 100ms", elapsed)
	}
}

// boundedGenerate is generate's loop with a period limit, so a red run on a
// tree without the stop ends. It returns the number of periods prepared.
func boundedGenerate(it *rIterator, maxPeriods int) int {
	for n := 1; n <= maxPeriods; n++ {
		if it.finished || it.remain.Len() != 0 {
			return n
		}
		if !it.expanding && it.prepare() {
			return n
		}
		if it.expanding && (it.expand() || it.expanding) {
			return n
		}
		if it.advance() {
			return n
		}
	}
	return maxPeriods
}

// dayFrontier is frontier() for the civil day y-m-d, computed from the day
// profile directly: no candidate on or after that day precedes it.
func dayFrontier(y int, m time.Month, d int, loc *time.Location) time.Time {
	p := newCivilDay(y, m, d, loc)
	offset := p.before
	if p.after > offset {
		offset = p.after
	}
	return time.Unix(p.midnight-int64(offset), 0)
}

// TestUntilZoneStopsAtBound checks where a never-matching DAILY rule stops:
// at the first day whose frontier is after UNTIL, for every location form.
func TestUntilZoneStopsAtBound(t *testing.T) {
	const never = "FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30"
	apia := untilZone(t, "Pacific/Apia")
	type boundCase struct {
		name string
		r    func(t *testing.T) *RRule
	}
	option := func(loc *time.Location, until time.Time) func(t *testing.T) *RRule {
		return func(t *testing.T) *RRule {
			r, err := NewRRule(ROption{Freq: DAILY, Dtstart: time.Date(2026, 1, 5, 10, 0, 0, 0, loc),
				Until: until, Bymonth: []int{2}, Bymonthday: []int{30}})
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
	}
	parsed := func(text string, loc *time.Location) func(t *testing.T) *RRule {
		return func(t *testing.T) *RRule {
			set, err := Parser{}.RRuleSetFromLines(strings.Split(text, "\n"), loc)
			if err != nil {
				t.Fatal(err)
			}
			return set.GetRRule()
		}
	}
	// A rule fragment reads a floating or DATE UNTIL in the location given;
	// the DTSTART is then set separately (kentonium3/rrule-go#6).
	fragment := func(text string, loc *time.Location) func(t *testing.T) *RRule {
		return func(t *testing.T) *RRule {
			opt, err := Parser{}.ROption(text, loc)
			if err != nil {
				t.Fatal(err)
			}
			opt.Dtstart = time.Date(2026, 1, 5, 10, 0, 0, 0, loc)
			r, err := NewRRule(*opt)
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
	}
	until := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	utcLoaded, err := time.LoadLocation("UTC")
	if err != nil {
		t.Fatal(err)
	}
	cases := []boundCase{}
	for _, zone := range untilZones {
		cases = append(cases, boundCase{name: zone, r: option(untilZone(t, zone), until)})
		cases = append(cases, boundCase{name: zone + "/no-until", r: option(untilZone(t, zone), time.Time{})})
		cases = append(cases,
			boundCase{name: zone + "/floating-until", r: fragment(never+";UNTIL=20260201T000000", untilZone(t, zone))},
			boundCase{name: zone + "/date-until", r: fragment(never+";UNTIL=20260201", untilZone(t, zone))})
	}
	for _, fixed := range []*time.Location{
		time.FixedZone("p14", 14*3600), time.FixedZone("m12", -12*3600),
		time.FixedZone("p0545", 5*3600+45*60), time.FixedZone("UTC", 0),
	} {
		cases = append(cases, boundCase{name: "fixed-" + fixed.String(), r: option(fixed, until)})
	}
	cases = append(cases,
		// Controls: time.UTC stopped before the fix too.
		boundCase{name: "time.UTC", r: option(time.UTC, until)},
		boundCase{name: "LoadLocation-UTC", r: option(utcLoaded, until)})
	for _, day := range []string{"20111229", "20111230"} {
		cases = append(cases,
			boundCase{name: "apia-floating-" + day, r: parsed("DTSTART:"+day+"T100000\nRRULE:"+never+";UNTIL=20120201T000000", apia)},
			boundCase{name: "apia-date-" + day, r: parsed("DTSTART;VALUE=DATE:"+day+"\nRRULE:"+never+";UNTIL=20120201", apia)})
	}
	if utcLoaded != time.UTC {
		t.Fatal("LoadLocation(\"UTC\") is no longer time.UTC; make it a separate case")
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			r := c.r(t)
			loc := r.dtstart.Location()
			// The first day whose frontier is after UNTIL. Earlier days are at
			// least 16 hours before it in every location here, so the search
			// starts three days before UNTIL's date (or at DTSTART's day).
			uy, um, ud := r.until.UTC().Date()
			day := time.Date(uy, um, ud-3, 0, 0, 0, 0, time.UTC)
			first := time.Date(r.anchor.year, r.anchor.month, r.anchor.day, 0, 0, 0, 0, time.UTC)
			if day.Before(first) {
				day = first
			}
			for !dayFrontier(day.Year(), day.Month(), day.Day(), loc).After(r.until) {
				day = day.AddDate(0, 0, 1)
			}
			if prev := day.AddDate(0, 0, -1); !prev.Before(first) && dayFrontier(prev.Year(), prev.Month(), prev.Day(), loc).After(r.until) {
				t.Fatalf("search started too late: %v", prev)
			}
			// Unix days: the default horizon is past time.Duration's range.
			periods := int((day.Unix()-first.Unix())/86400) + 2
			it := r.newIterator()
			n := boundedGenerate(it, periods)
			got := time.Date(it.year, it.month, it.day, 0, 0, 0, 0, time.UTC)
			if !it.finished || !got.Equal(day) {
				t.Fatalf("finished=%v at %v after %d periods, want stop at %v (until %v, location %s)",
					it.finished, got, n, day, r.until, loc)
			}
			if _, ok := it.next(); ok {
				t.Fatal("exhausted iterator gained results")
			}
		})
	}
}

func untilUTCList(v []time.Time) []string {
	out := make([]string, len(v))
	for i, t := range v {
		out[i] = t.Format(time.RFC3339)
	}
	return out
}

// TestUntilZoneSet keeps a set's RDATE after its rule stopped at UNTIL, and
// applies EXDATEs on both sides of UNTIL.
func TestUntilZoneSet(t *testing.T) {
	for _, c := range []struct {
		name, rule string
		want       []string
	}{
		{"matching", "FREQ=DAILY;BYHOUR=10;BYSETPOS=1;UNTIL=20260108T150000Z",
			[]string{"2026-01-05T10:00:00-05:00", "2026-01-07T10:00:00-05:00", "2026-01-08T10:00:00-05:00", "2026-01-11T10:00:00-05:00"}},
		{"never", "FREQ=DAILY;BYMONTH=6;BYHOUR=10;BYSETPOS=1;UNTIL=20260108T150000Z",
			[]string{"2026-01-11T10:00:00-05:00"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			set, err := StrToRRuleSet("DTSTART;TZID=America/New_York:20260105T100000\nRRULE:" + c.rule +
				"\nRDATE;TZID=America/New_York:20260111T100000" +
				"\nEXDATE;TZID=America/New_York:20260106T100000,20260110T100000")
			if err != nil {
				t.Fatal(err)
			}
			begin := time.Now()
			got := untilUTCList(set.All())
			if strings.Join(got, " ") != strings.Join(c.want, " ") {
				t.Fatalf("got %v want %v", got, c.want)
			}
			if elapsed := time.Since(begin); elapsed >= 100*time.Millisecond {
				t.Fatalf("set took %s", elapsed)
			}
			next := set.Iterator()
			n := 0
			for _, ok := next(); ok; _, ok = next() {
				n++
			}
			if n != len(c.want) {
				t.Fatalf("set iterator %d instants", n)
			}
		})
	}
}

// periodFrontiers drives a fresh iterator period by period and records each
// period's frontier() up to end, draining what the periods produce.
func periodFrontiers(r *RRule, end time.Time, maxPeriods int) []time.Time {
	it := r.newIterator()
	var out []time.Time
	for n := 0; n < maxPeriods && !it.finished; n++ {
		if !it.expanding {
			f := it.frontier()
			if f.After(end) {
				break
			}
			out = append(out, f)
			if it.prepare() {
				break
			}
		}
		ended := false
		for it.expanding && !ended {
			ended = it.expand()
			for it.remain.Len() != 0 {
				it.remain.Pop()
			}
		}
		for it.remain.Len() != 0 {
			it.remain.Pop()
		}
		if ended || it.advance() {
			break
		}
	}
	return out
}

func untilFormat(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

// TestUntilZoneBoundaries sets UNTIL at occurrences and at period frontiers,
// each also one second either side, and compares every result with the rule's
// own occurrences without UNTIL, cut at UNTIL. The stop must never drop one.
func TestUntilZoneBoundaries(t *testing.T) {
	rules := []struct {
		name, rule string
		span       time.Duration
	}{
		{"yearly", "FREQ=YEARLY;BYMONTH=1,12;BYMONTHDAY=1,31;BYHOUR=0,23", 3 * 366 * 24 * time.Hour},
		{"monthly", "FREQ=MONTHLY;BYMONTHDAY=1,-1;BYHOUR=0,23", 120 * 24 * time.Hour},
		{"weekly", "FREQ=WEEKLY;WKST=SU;BYDAY=SU,MO,SA;BYHOUR=0,12", 30 * 24 * time.Hour},
		{"daily", "FREQ=DAILY;BYHOUR=0,23;BYMINUTE=0,30", 8 * 24 * time.Hour},
		{"hourly", "FREQ=HOURLY;BYMINUTE=0,30", 4 * 24 * time.Hour},
		{"minutely", "FREQ=MINUTELY;BYHOUR=0,1,23;BYSECOND=0,30", 3 * 24 * time.Hour},
		{"minutely-jump", "FREQ=MINUTELY;INTERVAL=7;BYHOUR=9", 4 * 24 * time.Hour},
		{"secondly", "FREQ=SECONDLY;BYHOUR=0;BYMINUTE=0,1", 3 * 24 * time.Hour},
	}
	starts := []struct{ zone, start string }{
		{"America/New_York", "20261227T000000"},  // year end
		{"America/New_York", "20260306T000000"},  // spring-forward gap
		{"America/New_York", "20261030T000000"},  // fall-back fold
		{"America/Sao_Paulo", "20181102T000000"}, // midnight gap 2018-11-04
		{"Pacific/Apia", "20111228T000000"},      // skipped 2011-12-30
		{"Australia/Lord_Howe", "20260403T000000"},
	}
	for _, s := range starts {
		for _, rule := range rules {
			s, rule := s, rule
			t.Run(s.zone+"/"+s.start+"/"+rule.name, func(t *testing.T) {
				t.Parallel()
				head := "DTSTART;TZID=" + s.zone + ":" + s.start + "\nRRULE:" + rule.rule
				r0, err := StrToRRule(head)
				if err != nil {
					t.Fatal(err)
				}
				end := r0.GetDTStart().Add(rule.span)
				full := r0.Between(r0.GetDTStart(), end, true)
				if len(full) < 4 {
					t.Fatalf("only %d occurrences", len(full))
				}
				frontiers := periodFrontiers(r0, end.Add(48*time.Hour), 5000000)
				checkUntil(t, untilText(t, head), full, frontiers, end, false)
				// The oracle knows nothing of the stop: UNTIL at the first
				// frontier after the third civil day's last occurrence.
				if rule.name != "secondly" && rule.name != "minutely" {
					third := full[0].AddDate(0, 0, 3)
					for _, f := range frontiers {
						if f.After(third) {
							dstAgree(t, head+";UNTIL="+untilFormat(f))
							break
						}
					}
				}
			})
		}
	}
}

func untilText(t *testing.T, head string) func(time.Time) *RRule {
	return func(u time.Time) *RRule {
		r, err := StrToRRule(head + ";UNTIL=" + untilFormat(u))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
}

// checkUntil picks UNTIL candidates around the last occurrence of each civil
// day (or every occurrence) and checks each against full cut at UNTIL.
func checkUntil(t *testing.T, build func(time.Time) *RRule, full, frontiers []time.Time, end time.Time, every bool) {
	t.Helper()
	var candidates []time.Time
	add := func(u time.Time) {
		if u.Before(end.Add(-26*time.Hour)) && !u.Before(full[0].Add(-time.Second)) {
			candidates = append(candidates, u.Add(-time.Second), u, u.Add(time.Second))
		}
	}
	for i, occurrence := range full {
		if !every && i+1 < len(full) && full[i+1].Format("2006-01-02") == occurrence.Format("2006-01-02") {
			continue // only a civil day's last occurrence
		}
		add(occurrence)
		// The last frontier at or before it and the next three after it.
		k := 0
		for k < len(frontiers) && !frontiers[k].After(occurrence) {
			k++
		}
		for j := k - 1; j <= k+2; j++ {
			if j >= 0 && j < len(frontiers) {
				add(frontiers[j])
			}
		}
	}
	if len(candidates) == 0 {
		t.Fatal("no UNTIL candidates")
	}
	for _, u := range candidates {
		var want []time.Time
		for _, v := range full {
			if !v.After(u) {
				want = append(want, v)
			}
		}
		got := build(u).All()
		if strings.Join(untilUTCList(got), " ") != strings.Join(untilUTCList(want), " ") {
			t.Fatalf("UNTIL %s: got %d %v\nwant %d %v", u.UTC(), len(got), untilUTCList(got), len(want), untilUTCList(want))
		}
	}
	t.Logf("%d UNTIL values, %d occurrences, %d periods", len(candidates), len(full), len(frontiers))
}

// TestUntilZoneEdges covers an explicit later-fold DTSTART, gap instants
// pending across UNTIL, and the first and last supported years.
func TestUntilZoneEdges(t *testing.T) {
	ny := untilZone(t, "America/New_York")
	option := func(opt ROption) func(time.Time) *RRule {
		return func(u time.Time) *RRule {
			opt.Until = u
			r, err := NewRRule(opt)
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
	}
	for _, c := range []struct {
		name string
		opt  ROption
		span time.Duration
		want []string // the first occurrences, hand-written
	}{
		{"later-fold", ROption{Freq: HOURLY, Byminute: []int{30},
			Dtstart: time.Date(2026, 11, 1, 1, 30, 0, 0, ny).Add(time.Hour)}, 30 * time.Hour,
			[]string{"2026-11-01T01:30:00-05:00", "2026-11-01T02:30:00-05:00", "2026-11-01T03:30:00-05:00"}},
		{"gap-pending", ROption{Freq: MINUTELY, Interval: 15, Byhour: []int{1, 2, 3},
			Dtstart: time.Date(2026, 3, 8, 1, 0, 0, 0, ny)}, 30 * time.Hour,
			[]string{"2026-03-08T01:00:00-05:00", "2026-03-08T01:15:00-05:00", "2026-03-08T01:30:00-05:00",
				"2026-03-08T01:45:00-05:00", "2026-03-08T03:00:00-04:00", "2026-03-08T03:15:00-04:00"}},
		{"year-0", ROption{Freq: DAILY, Byhour: []int{0, 23}, Dtstart: time.Date(0, 1, 1, 0, 0, 0, 0, ny)}, 5 * 24 * time.Hour,
			[]string{"0000-01-01T00:00:00-04:56", "0000-01-01T23:00:00-04:56", "0000-01-02T00:00:00-04:56"}},
	} {
		c := c
		t.Run(c.name, func(t *testing.T) {
			r0, err := NewRRule(c.opt)
			if err != nil {
				t.Fatal(err)
			}
			end := r0.GetDTStart().Add(c.span)
			full := r0.Between(r0.GetDTStart(), end, true)
			if got := untilUTCList(full[:len(c.want)]); strings.Join(got, " ") != strings.Join(c.want, " ") {
				t.Fatalf("got %v want %v", got, c.want)
			}
			checkUntil(t, option(c.opt), full, periodFrontiers(r0, end.Add(48*time.Hour), 1000000), end, true)
		})
	}
	t.Run("year-9999", func(t *testing.T) {
		r, err := NewRRule(ROption{Freq: DAILY, Dtstart: time.Date(9999, 12, 30, 0, 0, 0, 0, ny),
			Until: time.Date(9999, 12, 31, 12, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"9999-12-30T00:00:00-05:00", "9999-12-31T00:00:00-05:00"}
		if got := untilUTCList(r.All()); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Fatalf("got %v want %v", got, want)
		}
	})
}

// BenchmarkUntilZoned measures the UNTIL check in America/New_York: far keeps
// UNTIL a year away (outside the margin), margin puts every period iterated
// within two days of UNTIL so each runs the exact check, and dst does so
// across the 2026-03-08 gap. It uses only the public API, so it also runs
// against a tree without the change.
func BenchmarkUntilZoned(b *testing.B) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		b.Fatal(err)
	}
	rules := []struct {
		name string
		opt  ROption
	}{
		{"daily", ROption{Freq: DAILY, Byhour: []int{0, 2, 4, 6, 8, 10, 12, 14, 16, 18, 20, 22}, Byminute: []int{0, 15, 30, 45}}},
		{"hourly", ROption{Freq: HOURLY, Byminute: []int{0, 10, 20, 30, 40, 50}}},
		{"minutely", ROption{Freq: MINUTELY, Interval: 15}},
		{"secondly", ROption{Freq: SECONDLY, Interval: 900}},
		{"monthly", ROption{Freq: MONTHLY, Bymonthday: []int{7, 8, 9}, Byhour: []int{0, 2, 4, 6, 8, 10, 12, 14, 16, 18, 20, 22}, Byminute: []int{0, 15, 30, 45}}},
	}
	const occurrences = 60
	for _, rule := range rules {
		for _, c := range []struct {
			name  string
			start time.Time
			until time.Duration
		}{
			{"far", time.Date(2026, 1, 7, 0, 0, 0, 0, ny), 365 * 24 * time.Hour},
			{"margin", time.Date(2026, 1, 7, 0, 0, 0, 0, ny), 40 * time.Hour},
			{"dst", time.Date(2026, 3, 7, 0, 0, 0, 0, ny), 40 * time.Hour},
		} {
			opt := rule.opt
			opt.Dtstart = c.start
			opt.Until = c.start.Add(c.until)
			r, err := NewRRule(opt)
			if err != nil {
				b.Fatal(err)
			}
			if n := len(r.All()); n < occurrences {
				b.Fatalf("%s/%s: %d occurrences before UNTIL", rule.name, c.name, n)
			}
			b.Run(rule.name+"/"+c.name, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					next := r.Iterator()
					for k := 0; k < occurrences; k++ {
						next()
					}
				}
			})
		}
	}
}

// TestUntilZoneOracleCases is run by a comparison harness (docs/repro/15-until-every-zone
// in the kentonium3/rrule-go-dev development repository): it checks
// the candidate's occurrences of cases that v1.12.2 could not finish against
// the DST oracle, which knows nothing of the UNTIL stop. Cases outside the
// oracle's subset are written to RRULE_UNTIL_ORACLE_OUTSIDE for a long rerun.
func TestUntilZoneOracleCases(t *testing.T) {
	in := os.Getenv("RRULE_UNTIL_ORACLE_CASES")
	if in == "" {
		t.Skip("run by the comparison harness in kentonium3/rrule-go-dev")
	}
	data, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		ID      string   `json:"id"`
		Lenient bool     `json:"lenient"`
		Lines   []string `json:"lines"`
		Loc     string   `json:"loc"`
		Fixed   *struct {
			Name   string `json:"name"`
			Offset int    `json:"offset"`
			Start  string `json:"start"`
			Until  string `json:"until"`
		} `json:"fixed"`
		Occ []string `json:"occ"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	outside := []string{}
	checked := 0
	for _, c := range cases {
		var opt *ROption
		if c.Fixed != nil {
			opt, err = Parser{Lenient: c.Lenient}.ROption(strings.Join(c.Lines, "\n"), time.UTC)
			if err == nil {
				zone := time.FixedZone(c.Fixed.Name, c.Fixed.Offset)
				opt.Dtstart, err = time.ParseInLocation("20060102T150405", c.Fixed.Start, zone)
				if err == nil {
					opt.Until, err = time.Parse("20060102T150405Z", c.Fixed.Until)
				}
			}
		} else if c.Loc == "" && len(c.Lines) == 2 {
			opt, err = Parser{Lenient: true}.ROption(strings.Join(c.Lines, "\n"), time.UTC)
		} else {
			outside = append(outside, c.ID)
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", c.ID, err)
		}
		o, err := oracleFromOption(opt)
		if err != nil {
			outside = append(outside, c.ID)
			continue
		}
		want, err := o.expand(5000000)
		if err != nil {
			outside = append(outside, c.ID)
			continue
		}
		got := strings.Join(c.Occ, " ")
		if exp := strings.Join(dstUTCList(want), " "); got != exp {
			t.Errorf("%s: candidate %d occurrences, oracle %d\n got %s\nwant %s", c.ID, len(c.Occ), len(want), got, exp)
			continue
		}
		checked++
	}
	out, _ := json.Marshal(outside)
	if err := os.WriteFile(os.Getenv("RRULE_UNTIL_ORACLE_OUTSIDE"), out, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("ORACLE checked=%d outside=%d", checked, len(outside))
}

// TestUntilZoneFrontierProfile keeps frontier() equal to the bound from
// newCivilDay's profile (the day's start read as UTC minus its larger offset)
// on every day around the zones' changes, stepping one iterator day by day so
// its cache is used, and jumping back so it is replaced.
func TestUntilZoneFrontierProfile(t *testing.T) {
	locs := []*time.Location{time.UTC, time.FixedZone("p14", 14*3600), time.FixedZone("m12", -12*3600)}
	for _, zone := range append(untilZones, "Asia/Manila", "America/Metlakatla", "Pacific/Kiritimati") {
		locs = append(locs, untilZone(t, zone))
	}
	for _, loc := range locs {
		r, err := NewRRule(ROption{Freq: DAILY, Dtstart: time.Date(2026, 1, 5, 10, 0, 0, 0, loc)})
		if err != nil {
			t.Fatal(err)
		}
		it := r.newIterator()
		for _, span := range [][2]int{{2018, 2020}, {1844, 1846}, {2010, 2013}, {2026, 2027}} {
			for d := time.Date(span[0], 1, 1, 0, 0, 0, 0, time.UTC); d.Year() < span[1]; d = d.AddDate(0, 0, 1) {
				for repeat := 0; repeat < 2; repeat++ {
					it.year, it.month, it.day = d.Date()
					if got, want := it.frontier(), dayFrontier(d.Year(), d.Month(), d.Day(), loc); !got.Equal(want) {
						t.Fatalf("%s %s: frontier %s, profile bound %s", loc, d.Format("2006-01-02"), got.UTC(), want.UTC())
					}
				}
			}
		}
	}
}
