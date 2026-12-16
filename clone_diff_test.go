package rrule

import (
	"flag"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestCloneDifferential checks Clone over random parsed rules and sets: a clone
// reads back and iterates like its original, and random changes to either
// side leave the other's public surface as recorded. It is
// deterministic for a seed. A drawn case with more than diffMaxValues values is
// redrawn, so every comparison covers a whole schedule; one that cannot be
// drained in time fails, because the generator only builds rules that match
// often.

var (
	cloneDiffSeed  = flag.Int64("clonediff.seed", 20261216, "seed for TestCloneDifferential")
	cloneDiffCases = flag.Int("clonediff.cases", cloneDiffDefaultCases, "cases for TestCloneDifferential (-short uses a quarter)")
)

const (
	cloneDiffDefaultCases = 2000
	diffMaxValues         = 500
	diffTimeout           = 2 * time.Second
)

// diffSliceFields are the named option slices, with domains whose values
// exist in every year, so a write never makes a rule starve.
var diffSliceFields = []struct {
	name   string
	domain []int // for Byweekday, indexes into diffWeekdays
}{
	{"Bysetpos", []int{1, -1, 2, -2}},
	{"Bymonth", diffRange(1, 12)},
	{"Bymonthday", append(diffRange(1, 28), -1)},
	{"Byyearday", diffRange(1, 365)},
	{"Byweekno", diffRange(1, 52)},
	{"Byweekday", diffRange(0, 6)},
	{"Byhour", diffRange(0, 23)},
	{"Byminute", diffRange(0, 59)},
	{"Bysecond", diffRange(0, 59)},
	{"Byeaster", diffRange(-3, 3)},
}

var diffWeekdays = []Weekday{MO, TU, WE, TH, FR, SA, SU}

var diffWeekdayText = []string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}

func diffRange(lo, hi int) []int {
	r := make([]int, 0, hi-lo+1)
	for v := lo; v <= hi; v++ {
		r = append(r, v)
	}
	return r
}

// drainBounded takes at most diffMaxValues values from an iterator, giving up
// after diffTimeout.
func drainBounded(next Next) ([]time.Time, error) {
	type result struct {
		ts   []time.Time
		more bool
	}
	done := make(chan result, 1)
	go func() {
		var ts []time.Time
		for {
			v, ok := next()
			if !ok {
				break
			}
			if len(ts) == diffMaxValues {
				done <- result{ts, true}
				return
			}
			ts = append(ts, v)
		}
		done <- result{ts, false}
	}()
	select {
	case r := <-done:
		if r.more {
			return nil, errOverCap
		}
		return r.ts, nil
	case <-time.After(diffTimeout):
		return nil, fmt.Errorf("draining took longer than %v", diffTimeout)
	}
}

// errOverCap reports a schedule with more than diffMaxValues values: it cannot
// be compared in full, so the generator draws another case.
var errOverCap = fmt.Errorf("more than %d values", diffMaxValues)

// --- generator ---

// diffWall is a wall-clock value, written in one of the forms below.
type diffWall struct {
	y             int
	m             time.Month
	d, hh, mm, ss int
	tzid          string
}

var diffForms = []string{"utc", "floating", "date", "tzid", "resolver"}

func (w diffWall) dateText() string { return fmt.Sprintf("%04d%02d%02d", w.y, w.m, w.d) }
func (w diffWall) timeText() string {
	return fmt.Sprintf("%sT%02d%02d%02d", w.dateText(), w.hh, w.mm, w.ss)
}

// line writes a DTSTART, RDATE or EXDATE content line in a form.
func (w diffWall) line(name, form string) string {
	switch form {
	case "utc":
		return name + ":" + w.timeText() + "Z"
	case "floating":
		return name + ":" + w.timeText()
	case "date":
		return name + ";VALUE=DATE:" + w.dateText()
	case "tzid", "resolver":
		return name + ";TZID=" + w.tzid + ":" + w.timeText()
	}
	panic("unknown form " + form)
}

func (w diffWall) addDays(n int) diffWall {
	t := time.Date(w.y, w.m, w.d+n, w.hh, w.mm, w.ss, 0, time.UTC)
	w.y, w.m, w.d = t.Date()
	return w
}

func diffWallOf(t time.Time, tzid string) diffWall {
	y, m, d := t.Date()
	return diffWall{y: y, m: m, d: d, hh: t.Hour(), mm: t.Minute(), ss: t.Second(), tzid: tzid}
}

type diffCase struct {
	text  string
	isSet bool
	form  string
	focus string // the slice the first mutation writes, when present
}

type diffGen struct {
	rng      *rand.Rand
	parser   Parser
	attempts int
	rejected int
	reasons  map[string]int // rejection message, cut at its first colon after 40 bytes
	// emptyUntil counts drawn rules whose UNTIL came before their first match.
	emptyUntil int
	// overCap counts drawn cases with more than diffMaxValues values.
	overCap int
}

func (g *diffGen) pick(xs []int) int { return xs[g.rng.Intn(len(xs))] }

func (g *diffGen) intList(domain []int, max int) string {
	n := 1 + g.rng.Intn(max)
	seen := map[int]bool{}
	var parts []string
	for len(parts) < n {
		v := g.pick(domain)
		if seen[v] {
			if len(seen) == len(domain) {
				break
			}
			continue
		}
		seen[v] = true
		parts = append(parts, fmt.Sprint(v))
	}
	return strings.Join(parts, ",")
}

// days writes a BYDAY list. With ordinals, every day takes one: a list that
// mixes ordinal and plain days (+2WE,FR) gives no occurrences in MONTHLY and
// YEARLY rules, as in v1.12.2, so it would make a COUNT rule scan its whole
// horizon. That behaviour is kentonium3/rrule-go#48.
func (g *diffGen) days(ordinals bool) string {
	n := 1 + g.rng.Intn(3)
	ordinals = ordinals && g.rng.Intn(3) == 0
	var parts []string
	for _, i := range g.rng.Perm(7)[:n] {
		p := diffWeekdayText[i]
		if ordinals {
			ord := 1 + g.rng.Intn(4)
			if g.rng.Intn(2) == 0 {
				ord = -ord
			}
			p = fmt.Sprintf("%+d%s", ord, p)
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, ",")
}

// rruleText builds an RRULE value. Combinations that could starve are left
// out: BYYEARDAY, BYWEEKNO and BYEASTER only with YEARLY and alone (BYWEEKNO
// with BYDAY); a sub-daily rule takes INTERVAL=1 when it filters on time
// parts, COUNT and no UNTIL, and no BYSETPOS; BYMONTHDAY stays within 1 to 28
// or -1; time lists are left out under a DATE DTSTART.
func (g *diffGen) rruleText(form string, start diffWall, focus string) string {
	freq := Frequency(g.rng.Intn(7))
	switch focus {
	case "Byyearday", "Byweekno", "Byeaster":
		freq = YEARLY
	case "Bysetpos":
		freq = Frequency(g.rng.Intn(4))
	case "Byhour", "Byminute", "Bysecond":
		if form == "date" {
			focus = ""
		}
	}
	if form == "date" && freq > DAILY {
		freq = Frequency(g.rng.Intn(4))
	}
	interval := 1 + g.rng.Intn(3)

	var by []string
	dateRule := g.rng.Intn(9)
	switch focus {
	case "Byyearday":
		dateRule = 6
	case "Byweekno":
		dateRule = 7
	case "Byeaster":
		dateRule = 8
	case "Bymonth":
		dateRule = 1 + 2*g.rng.Intn(2) // 1 or 3
	case "Bymonthday":
		dateRule = 2
	case "Byweekday":
		dateRule = 4
	case "Bysetpos":
		if dateRule == 0 || dateRule >= 6 {
			dateRule = 4
		}
	}
	if dateRule >= 6 && freq != YEARLY {
		dateRule = g.rng.Intn(6)
	}
	if freq > DAILY && dateRule >= 1 && dateRule <= 3 {
		// A sub-daily rule filtered to a few days a year scans every hour,
		// minute or second in between: too slow to drain. Coarsen it.
		freq = []Frequency{YEARLY, MONTHLY, DAILY}[g.rng.Intn(3)]
	}
	if freq == WEEKLY && (dateRule == 2 || dateRule == 3) { // RFC 5545: no BYMONTHDAY with WEEKLY
		dateRule = 4
	}
	subDaily := freq > DAILY
	parts := []string{"FREQ=" + freq.String()}
	switch dateRule {
	case 1:
		by = append(by, "BYMONTH="+g.intList(diffRange(1, 12), 3))
	case 2:
		by = append(by, "BYMONTHDAY="+g.intList(append(diffRange(1, 28), -1), 3))
	case 3:
		by = append(by, "BYMONTH="+g.intList(diffRange(1, 12), 3),
			"BYMONTHDAY="+g.intList(diffRange(1, 28), 2))
	case 4, 5:
		ordinals := !subDaily && (freq == MONTHLY || freq == YEARLY) && dateRule == 5
		by = append(by, "BYDAY="+g.days(ordinals))
	case 6:
		by = append(by, "BYYEARDAY="+g.intList(diffRange(1, 365), 3))
	case 7:
		by = append(by, "BYWEEKNO="+g.intList(diffRange(1, 52), 3), "BYDAY="+g.days(false))
	case 8:
		by = append(by, "BYEASTER="+g.intList(diffRange(-3, 3), 2))
	}

	if form != "date" {
		timeLists := []struct {
			name, field string
			domain      []int
			level       Frequency // the list filters at this frequency or finer
		}{
			{"BYHOUR", "Byhour", diffRange(0, 23), HOURLY},
			{"BYMINUTE", "Byminute", diffRange(0, 59), MINUTELY},
			{"BYSECOND", "Bysecond", diffRange(0, 59), SECONDLY},
		}
		// A sub-daily rule takes at most two filtering lists (BYDAY counts):
		// BYHOUR, BYMINUTE and BYSECOND together under SECONDLY match once
		// a day and scan every second in between.
		filters := 0
		if subDaily && len(by) > 0 {
			filters = 1
		}
		for _, tl := range timeLists {
			want := g.rng.Intn(4) == 0 || focus == tl.field
			isFilter := freq >= tl.level
			if !want || subDaily && isFilter && filters >= 2 {
				continue
			}
			by = append(by, tl.name+"="+g.intList(tl.domain, 2))
			if isFilter {
				interval = 1
				filters++
			}
		}
	}
	if subDaily && len(by) > 0 {
		interval = 1
	}
	if freq == MONTHLY && (dateRule == 1 || dateRule == 3) {
		// INTERVAL=2 from January never visits February: keep every month reachable.
		interval = 1
	}
	if (focus == "Bysetpos" || g.rng.Intn(6) == 0) && !subDaily && len(by) > 0 {
		by = append(by, "BYSETPOS="+g.intList([]int{1, -1}, 2))
	}
	if interval > 1 {
		parts = append(parts, fmt.Sprintf("INTERVAL=%d", interval))
	}
	if g.rng.Intn(5) == 0 {
		parts = append(parts, "WKST="+diffWeekdayText[g.rng.Intn(7)])
	}
	parts = append(parts, by...)

	if subDaily || g.rng.Intn(2) == 0 {
		parts = append(parts, fmt.Sprintf("COUNT=%d", 1+g.rng.Intn(40)))
	} else {
		until := start.addDays(1 + g.rng.Intn(3*365))
		switch form {
		case "date":
			parts = append(parts, "UNTIL="+until.dateText())
		case "floating":
			parts = append(parts, "UNTIL="+until.timeText())
		default: // UTC, and required as UTC with a TZID DTSTART
			parts = append(parts, "UNTIL="+until.timeText()+"Z")
		}
	}
	return "RRULE:" + strings.Join(parts, ";")
}

// zoned gives w the zone a form needs.
func (g *diffGen) zoned(w diffWall, form string) diffWall {
	switch form {
	case "tzid":
		w.tzid = []string{"America/New_York", "Europe/Berlin"}[g.rng.Intn(2)]
	case "resolver":
		w.tzid = "Custom/Zone"
	default:
		w.tzid = ""
	}
	return w
}

func (g *diffGen) wall(form string) diffWall {
	w := diffWall{y: 2027, m: time.Month(1 + g.rng.Intn(12)), d: 1 + g.rng.Intn(28),
		hh: g.rng.Intn(24), mm: 15 * g.rng.Intn(4), ss: 0}
	switch form {
	case "tzid":
		w.tzid = []string{"America/New_York", "Europe/Berlin"}[g.rng.Intn(2)]
	case "resolver":
		w.tzid = "Custom/Zone"
	}
	return w
}

// next returns case i. A generated RRULE that cannot be drained within the
// bounds, or that never matches, is a generator bug and returns an error.
func (g *diffGen) next(i int) (diffCase, error) {
	focus := diffSliceFields[i%len(diffSliceFields)].name
	reject := func(err error) {
		g.rejected++
		msg := err.Error()
		if len(msg) > 60 {
			msg = msg[:60]
		}
		g.reasons[msg]++
	}
	for {
		g.attempts++
		form := diffForms[g.rng.Intn(len(diffForms))]
		start := g.wall(form)
		isSet := g.rng.Intn(5) < 3
		lines := []string{start.line("DTSTART", form)}
		hasRule := !isSet || g.rng.Intn(5) > 0
		var occ []time.Time
		if hasRule {
			lines = append(lines, g.rruleText(form, start, focus))
			r, err := g.parser.RRule(lines[0] + "\n" + lines[1])
			if err != nil {
				reject(err)
				continue
			}
			if occ, err = drainBounded(r.Iterator()); err == errOverCap {
				g.overCap++
				continue
			} else if err != nil {
				return diffCase{}, fmt.Errorf("generated rule %q: %v", lines[0]+"\n"+lines[1], err)
			}
			if len(occ) == 0 {
				// With UNTIL the window can close before the first match: the
				// rule ends at once, so draw another. With COUNT an empty rule
				// scanned the whole default horizon: the generator is wrong.
				if strings.Contains(lines[1], "COUNT=") {
					return diffCase{}, fmt.Errorf("generated rule %q never matches", lines[0]+"\n"+lines[1])
				}
				g.emptyUntil++
				continue
			}
		}
		if isSet {
			for n := g.rng.Intn(5); n > 0; n-- {
				f := diffForms[g.rng.Intn(len(diffForms))]
				lines = append(lines, g.zoned(start.addDays(g.rng.Intn(60)), f).line("RDATE", f))
			}
			for n := g.rng.Intn(3); n > 0; n-- {
				f := diffForms[g.rng.Intn(len(diffForms))]
				w := g.wall(f)
				lines = append(lines, w.addDays(g.rng.Intn(60)).line("EXDATE", f))
			}
			// EXDATEs on rule occurrences, written like DTSTART, so they remove some.
			if hasRule {
				for n := g.rng.Intn(3); n > 0; n-- {
					o := occ[g.rng.Intn(len(occ))]
					lines = append(lines, diffWallOf(o, start.tzid).line("EXDATE", form))
				}
			}
		}
		c := diffCase{text: strings.Join(lines, "\n"), isSet: isSet, form: form, focus: focus}
		r, s, err := g.build(c)
		if err != nil {
			reject(err)
			continue
		}
		if s != nil {
			if _, err := drainBounded(s.Iterator()); err == errOverCap {
				g.overCap++
				continue
			} else if err != nil {
				return diffCase{}, fmt.Errorf("generated set %q: %v", c.text, err)
			}
		} else if _, err := drainBounded(r.Iterator()); err != nil {
			return diffCase{}, fmt.Errorf("generated rule %q: %v", c.text, err)
		}
		return c, nil
	}
}

func (g *diffGen) build(c diffCase) (*RRule, *Set, error) {
	if c.isSet {
		s, err := g.parser.RRuleSet(c.text)
		return nil, s, err
	}
	r, err := g.parser.RRule(c.text)
	return r, nil, err
}

// --- snapshots with bounded draining ---

type diffRuleSnap struct {
	occ            []time.Time
	str            string
	orig, opt      ROption
	dtstart, until time.Time
}

type diffSetSnap struct {
	occ           []time.Time
	str           string
	dtstart       time.Time
	rdate, exdate []time.Time
	rule          *diffRuleSnap
}

func diffSnapRule(r *RRule) (diffRuleSnap, error) {
	occ, err := drainBounded(r.Iterator())
	return diffRuleSnap{
		occ: occ, str: r.String(),
		orig: copyOptionsForTest(r.OrigOptions), opt: copyOptionsForTest(r.Options),
		dtstart: r.GetDTStart(), until: r.GetUntil(),
	}, err
}

func diffSnapSet(s *Set) (diffSetSnap, error) {
	occ, err := drainBounded(s.Iterator())
	snap := diffSetSnap{occ: occ, str: s.String(), dtstart: s.GetDTStart(),
		rdate: dupTimesForTest(s.GetRDate()), exdate: dupTimesForTest(s.GetExDate())}
	if r := s.GetRRule(); r != nil && err == nil {
		rs, rerr := diffSnapRule(r)
		snap.rule, err = &rs, rerr
	}
	return snap, err
}

// diffRuleCompare returns the first difference between r and snap, or "".
func diffRuleCompare(snap diffRuleSnap, r *RRule) string {
	now, err := diffSnapRule(r)
	switch {
	case err != nil:
		return "rule: " + err.Error()
	case timesDiff(snap.occ, now.occ) != "":
		return "rule occurrences: " + timesDiff(snap.occ, now.occ)
	case now.str != snap.str:
		return fmt.Sprintf("rule String() %q, want %q", now.str, snap.str)
	case !reflect.DeepEqual(now.orig, snap.orig):
		return fmt.Sprintf("OrigOptions %+v, want %+v", now.orig, snap.orig)
	case !reflect.DeepEqual(now.opt, snap.opt):
		return fmt.Sprintf("Options %+v, want %+v", now.opt, snap.opt)
	case !sameInstant(now.dtstart, snap.dtstart):
		return fmt.Sprintf("GetDTStart() %v, want %v", now.dtstart, snap.dtstart)
	case !sameInstant(now.until, snap.until):
		return fmt.Sprintf("GetUntil() %v, want %v", now.until, snap.until)
	}
	return ""
}

func diffSetCompare(snap diffSetSnap, s *Set) string {
	occ, err := drainBounded(s.Iterator())
	switch {
	case err != nil:
		return "set: " + err.Error()
	case timesDiff(snap.occ, occ) != "":
		return "set occurrences: " + timesDiff(snap.occ, occ)
	case s.String() != snap.str:
		return fmt.Sprintf("set String() %q, want %q", s.String(), snap.str)
	case !sameInstant(s.GetDTStart(), snap.dtstart):
		return fmt.Sprintf("set GetDTStart() %v, want %v", s.GetDTStart(), snap.dtstart)
	case timesDiff(snap.rdate, s.GetRDate()) != "":
		return "GetRDate(): " + timesDiff(snap.rdate, s.GetRDate())
	case timesDiff(snap.exdate, s.GetExDate()) != "":
		return "GetExDate(): " + timesDiff(snap.exdate, s.GetExDate())
	case (snap.rule == nil) != (s.GetRRule() == nil):
		return "set RRULE presence changed"
	case snap.rule != nil:
		return diffRuleCompare(*snap.rule, s.GetRRule())
	}
	return ""
}

// --- mutations ---

type diffMutator struct {
	rng     *rand.Rand
	written map[string]int // slice name -> writes
}

// writeSlice writes one element of a non-empty named slice of r's options,
// preferring focus. It returns a description, or "" if every slice is empty.
func (m *diffMutator) writeSlice(r *RRule, focus string) string {
	type target struct {
		container string
		opt       *ROption
		field     int
	}
	var targets, focused []target
	for _, c := range []struct {
		name string
		opt  *ROption
	}{{"OrigOptions", &r.OrigOptions}, {"Options", &r.Options}} {
		v := reflect.ValueOf(c.opt).Elem()
		for i, f := range diffSliceFields {
			if v.FieldByName(f.name).Len() > 0 {
				t := target{c.name, c.opt, i}
				targets = append(targets, t)
				if f.name == focus {
					focused = append(focused, t)
				}
			}
		}
	}
	if len(focused) > 0 {
		targets = focused
	}
	if len(targets) == 0 {
		return ""
	}
	t := targets[m.rng.Intn(len(targets))]
	f := diffSliceFields[t.field]
	s := reflect.ValueOf(t.opt).Elem().FieldByName(f.name)
	idx := m.rng.Intn(s.Len())
	elem := s.Index(idx)
	var v int
	for {
		v = f.domain[m.rng.Intn(len(f.domain))]
		if f.name == "Byweekday" {
			if !reflect.DeepEqual(elem.Interface(), diffWeekdays[v]) {
				elem.Set(reflect.ValueOf(diffWeekdays[v]))
				break
			}
		} else if int(elem.Int()) != v {
			elem.SetInt(int64(v))
			break
		}
	}
	m.written[f.name]++
	return fmt.Sprintf("%s.%s[%d]=%d", t.container, f.name, idx, v)
}

func (m *diffMutator) days(n int) time.Duration {
	return time.Duration(1+m.rng.Intn(n)) * 24 * time.Hour
}

// mutateRule applies one random change to r; first prefers a slice write.
func (m *diffMutator) mutateRule(r *RRule, focus string, first bool) string {
	op := m.rng.Intn(4)
	if first {
		op = 0
	}
	switch op {
	case 0, 1:
		if d := m.writeSlice(r, focus); d != "" {
			return d
		}
		fallthrough
	case 2:
		r.DTStart(r.GetDTStart().Add(m.days(30)))
		return "DTStart"
	default:
		r.Until(r.GetDTStart().Add(m.days(90)))
		return "Until"
	}
}

func (m *diffMutator) mutateSet(s *Set, focus string, first bool) string {
	loc := s.GetDTStart().Location()
	at := func() time.Time { return s.GetDTStart().Add(m.days(60)).In(loc) }
	if first && s.GetRRule() != nil {
		return "RRULE " + m.mutateRule(s.GetRRule(), focus, true)
	}
	switch m.rng.Intn(9) {
	case 0:
		s.DTStart(s.GetDTStart().Add(m.days(30)))
		return "DTStart"
	case 1:
		s.RDate(at())
		return "RDate"
	case 2:
		s.ExDate(at())
		return "ExDate"
	case 3:
		if rd := s.GetRDate(); len(rd) > 0 {
			rd[m.rng.Intn(len(rd))] = at()
			return "GetRDate()[i]="
		}
		s.RDate(at())
		return "RDate"
	case 4:
		if ex := s.GetExDate(); len(ex) > 0 {
			ex[m.rng.Intn(len(ex))] = at()
			return "GetExDate()[i]="
		}
		s.ExDate(at())
		return "ExDate"
	case 5:
		s.SetRDates([]time.Time{at(), at()})
		return "SetRDates"
	case 6:
		s.SetExDates([]time.Time{at()})
		return "SetExDates"
	case 7:
		if r := s.GetRRule(); r != nil {
			opt := r.Clone().OrigOptions
			opt.Interval = 1 + m.rng.Intn(3)
			if revised, err := NewRRule(opt); err == nil {
				s.RRule(revised)
				return "RRule(revised clone)"
			}
		}
		s.RDate(at())
		return "RDate"
	default:
		if r := s.GetRRule(); r != nil {
			return "RRULE " + m.mutateRule(r, focus, false)
		}
		s.ExDate(at())
		return "ExDate"
	}
}

// --- the test ---

func TestCloneDifferential(t *testing.T) {
	cases := *cloneDiffCases
	if testing.Short() {
		cases /= 4
	}
	if cases < 1 {
		cases = 1
	}
	seed := *cloneDiffSeed
	g := &diffGen{rng: rand.New(rand.NewSource(seed)), parser: Parser{Resolver: cloneResolver()},
		reasons: map[string]int{}}
	m := &diffMutator{rng: rand.New(rand.NewSource(seed + 1)), written: map[string]int{}}
	forms := map[string]int{}
	var sets, rules, mutations int
	var slowest time.Duration
	var slowestText string

	for i := 0; i < cases; i++ {
		c, err := g.next(i)
		if err != nil {
			t.Fatalf("seed %d, case %d: the generator broke its bounds: %v", seed, i, err)
		}
		began := time.Now()
		forms[c.form]++
		if c.isSet {
			sets++
		} else {
			rules++
		}
		fail := func(format string, args ...interface{}) {
			t.Helper()
			t.Fatalf("seed %d, case %d (%s DTSTART, focus %s):\n%s\n%s",
				seed, i, c.form, c.focus, c.text, fmt.Sprintf(format, args...))
		}

		for _, dir := range []string{"equal", "forward", "reverse"} {
			r, s, err := g.build(c)
			if err != nil {
				fail("rebuild: %v", err)
			}
			if c.isSet {
				cl := s.Clone()
				if dir == "equal" {
					snap, err := diffSnapSet(s)
					if err != nil {
						fail("original: %v", err)
					}
					if d := diffSetCompare(snap, cl); d != "" {
						fail("clone differs from the original: %s", d)
					}
					continue
				}
				watched, changed := s, cl
				if dir == "reverse" {
					watched, changed = cl, s
				}
				snap, err := diffSnapSet(watched)
				if err != nil {
					fail("%s: snapshot: %v", dir, err)
				}
				var applied []string
				for k, n := 0, 1+m.rng.Intn(5); k < n; k++ {
					applied = append(applied, m.mutateSet(changed, c.focus, k == 0))
					mutations++
					if d := diffSetCompare(snap, watched); d != "" {
						fail("%s: after %v: %s", dir, applied, d)
					}
				}
				continue
			}
			cl := r.Clone()
			if dir == "equal" {
				snap, err := diffSnapRule(r)
				if err != nil {
					fail("original: %v", err)
				}
				if d := diffRuleCompare(snap, cl); d != "" {
					fail("clone differs from the original: %s", d)
				}
				continue
			}
			watched, changed := r, cl
			if dir == "reverse" {
				watched, changed = cl, r
			}
			snap, err := diffSnapRule(watched)
			if err != nil {
				fail("%s: snapshot: %v", dir, err)
			}
			var applied []string
			for k, n := 0, 1+m.rng.Intn(5); k < n; k++ {
				applied = append(applied, m.mutateRule(changed, c.focus, k == 0))
				mutations++
				if d := diffRuleCompare(snap, watched); d != "" {
					fail("%s: after %v: %s", dir, applied, d)
				}
			}
		}
		if d := time.Since(began); d > slowest {
			slowest, slowestText = d, c.text
		}
	}

	if g.rejected*5 > g.attempts {
		t.Errorf("the parser rejected %d of %d generated texts (over 20%%): the generator has drifted: %v",
			g.rejected, g.attempts, g.reasons)
	}
	var missing []string
	for _, f := range diffSliceFields {
		if m.written[f.name] == 0 {
			missing = append(missing, f.name)
		}
	}
	// A run reduced below the -short size need not reach every field, so its
	// coverage is reported but not required.
	if len(missing) > 0 && cases >= cloneDiffDefaultCases/4 {
		t.Errorf("no case wrote into these option slices: %v", missing)
	} else if len(missing) > 0 {
		t.Logf("reduced run: no case wrote into %v", missing)
	}
	t.Logf("seed %d: %d cases (%d sets, %d rules), %d mutations; DTSTART forms %v; "+
		"slice writes %v; %d of %d generated texts rejected; %d rules redrawn as empty before UNTIL; "+
		"%d redrawn as over %d values",
		seed, cases, sets, rules, mutations, forms, m.written, g.rejected, g.attempts, g.emptyUntil,
		g.overCap, diffMaxValues)
	t.Logf("slowest case %v:\n%s", slowest, slowestText)
}
