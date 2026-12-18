package rrule

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// The tests in this file judge Clone by the public surface: occurrences,
// String(), OrigOptions, Options, GetRDate, GetExDate, GetDTStart and
// GetUntil. They never assert whether NewRRule or buildRRule shares its
// argument's slices. TestCloneStructuralGuard is the one structural check.

// --- snapshot helpers, written independently of clone.go ---

func dupIntsForTest(s []int) []int {
	if s == nil {
		return nil
	}
	c := make([]int, 0, len(s))
	for _, v := range s {
		c = append(c, v)
	}
	return c
}

func dupWeekdaysForTest(s []Weekday) []Weekday {
	if s == nil {
		return nil
	}
	c := make([]Weekday, 0, len(s))
	for _, v := range s {
		c = append(c, v)
	}
	return c
}

func dupTimesForTest(s []time.Time) []time.Time {
	if s == nil {
		return nil
	}
	c := make([]time.Time, 0, len(s))
	for _, v := range s {
		c = append(c, v)
	}
	return c
}

// copyOptionsForTest deep-copies o slice by slice. It deliberately does not
// call cloneOptions, so a bug there cannot hide in a snapshot.
func copyOptionsForTest(o ROption) ROption {
	return ROption{
		Freq:       o.Freq,
		Dtstart:    o.Dtstart,
		Interval:   o.Interval,
		Wkst:       o.Wkst,
		Count:      o.Count,
		Until:      o.Until,
		Bysetpos:   dupIntsForTest(o.Bysetpos),
		Bymonth:    dupIntsForTest(o.Bymonth),
		Bymonthday: dupIntsForTest(o.Bymonthday),
		Byyearday:  dupIntsForTest(o.Byyearday),
		Byweekno:   dupIntsForTest(o.Byweekno),
		Byweekday:  dupWeekdaysForTest(o.Byweekday),
		Byhour:     dupIntsForTest(o.Byhour),
		Byminute:   dupIntsForTest(o.Byminute),
		Bysecond:   dupIntsForTest(o.Bysecond),
		Byeaster:   dupIntsForTest(o.Byeaster),
		parse:      o.parse,
	}
}

func sameInstant(a, b time.Time) bool {
	return a.Equal(b) && a.Location().String() == b.Location().String()
}

func timesDiff(want, got []time.Time) string {
	if len(want) != len(got) {
		return fmt.Sprintf("%d values, want %d:\n got  %v\n want %v", len(got), len(want), got, want)
	}
	for i := range want {
		if !sameInstant(want[i], got[i]) {
			return fmt.Sprintf("value %d is %v, want %v", i, got[i], want[i])
		}
	}
	return ""
}

// ruleSnap records what the public surface shows of a rule.
type ruleSnap struct {
	all            []time.Time
	str            string
	orig, opt      ROption
	dtstart, until time.Time
}

func snapRule(t *testing.T, r *RRule) ruleSnap {
	t.Helper()
	return ruleSnap{
		all:     r.All(),
		str:     r.String(),
		orig:    copyOptionsForTest(r.OrigOptions),
		opt:     copyOptionsForTest(r.Options),
		dtstart: r.GetDTStart(),
		until:   r.GetUntil(),
	}
}

func (s ruleSnap) check(t *testing.T, label string, r *RRule) {
	t.Helper()
	if d := timesDiff(s.all, r.All()); d != "" {
		t.Errorf("%s: occurrences changed: %s", label, d)
	}
	if got := r.String(); got != s.str {
		t.Errorf("%s: String() changed:\n got  %q\n want %q", label, got, s.str)
	}
	if !reflect.DeepEqual(r.OrigOptions, s.orig) {
		t.Errorf("%s: OrigOptions changed:\n got  %+v\n want %+v", label, r.OrigOptions, s.orig)
	}
	if !reflect.DeepEqual(r.Options, s.opt) {
		t.Errorf("%s: Options changed:\n got  %+v\n want %+v", label, r.Options, s.opt)
	}
	if !sameInstant(r.GetDTStart(), s.dtstart) {
		t.Errorf("%s: GetDTStart() is %v, want %v", label, r.GetDTStart(), s.dtstart)
	}
	if !sameInstant(r.GetUntil(), s.until) {
		t.Errorf("%s: GetUntil() is %v, want %v", label, r.GetUntil(), s.until)
	}
}

// setSnap records what the public surface shows of a set.
type setSnap struct {
	all           []time.Time
	str           string
	dtstart       time.Time
	rdate, exdate []time.Time
	rule          *ruleSnap
}

func snapSet(t *testing.T, s *Set) setSnap {
	t.Helper()
	snap := setSnap{
		all:     s.All(),
		str:     s.String(),
		dtstart: s.GetDTStart(),
		rdate:   dupTimesForTest(s.GetRDate()),
		exdate:  dupTimesForTest(s.GetExDate()),
	}
	if r := s.GetRRule(); r != nil {
		rs := snapRule(t, r)
		snap.rule = &rs
	}
	return snap
}

func (s setSnap) check(t *testing.T, label string, set *Set) {
	t.Helper()
	if d := timesDiff(s.all, set.All()); d != "" {
		t.Errorf("%s: set occurrences changed: %s", label, d)
	}
	if got := set.String(); got != s.str {
		t.Errorf("%s: set String() changed:\n got  %q\n want %q", label, got, s.str)
	}
	if !sameInstant(set.GetDTStart(), s.dtstart) {
		t.Errorf("%s: set GetDTStart() is %v, want %v", label, set.GetDTStart(), s.dtstart)
	}
	if d := timesDiff(s.rdate, set.GetRDate()); d != "" {
		t.Errorf("%s: GetRDate() changed: %s", label, d)
	}
	if d := timesDiff(s.exdate, set.GetExDate()); d != "" {
		t.Errorf("%s: GetExDate() changed: %s", label, d)
	}
	switch r := set.GetRRule(); {
	case s.rule == nil && r != nil:
		t.Errorf("%s: set gained an RRULE", label)
	case s.rule != nil && r == nil:
		t.Errorf("%s: set lost its RRULE", label)
	case s.rule != nil:
		s.rule.check(t, label+" (RRULE)", r)
	}
}

// mustRule and mustSet are in rrule_context_test.go and rruleset_context_test.go.

func mustNewRule(t *testing.T, opt ROption) *RRule {
	t.Helper()
	r, err := NewRRule(opt)
	if err != nil {
		t.Fatalf("NewRRule(%+v): %v", opt, err)
	}
	return r
}

// --- fixtures ---

// cloneFullText fills every parsed option slice; Jan 4 and 5 2027 are a
// Monday and Tuesday in week 1 (WKST=SU), so the BY lists intersect.
const cloneFullText = "DTSTART:20270104T090000\n" +
	"RRULE:FREQ=YEARLY;BYSETPOS=1,-1;BYMONTH=1,2;BYMONTHDAY=4,5;" +
	"BYYEARDAY=4,5;BYWEEKNO=1,2;BYDAY=MO,TU;BYHOUR=9,10;BYMINUTE=0,30;" +
	"BYSECOND=0,15;WKST=SU;UNTIL=20400101T000000"

func cloneFullRule(t *testing.T) *RRule {
	t.Helper()
	r := mustRule(t, cloneFullText)
	if len(r.All()) == 0 {
		t.Fatal("fixture rule has no occurrences, so a change would not show")
	}
	return r
}

func cloneEasterRule(t *testing.T) *RRule {
	t.Helper()
	r := mustNewRule(t, ROption{
		Freq:     YEARLY,
		Dtstart:  time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC),
		Count:    3,
		Byeaster: []int{0, 1},
	})
	if len(r.All()) == 0 {
		t.Fatal("easter fixture has no occurrences")
	}
	return r
}

// sliceWrite writes element 0 of one named option slice.
type sliceWrite struct {
	field  string
	write  func(o *ROption)
	easter bool // the field is only filled in cloneEasterRule
}

var cloneSliceWrites = []sliceWrite{
	{field: "Bysetpos", write: func(o *ROption) { o.Bysetpos[0] = 2 }},
	{field: "Bymonth", write: func(o *ROption) { o.Bymonth[0] = 7 }},
	{field: "Bymonthday", write: func(o *ROption) { o.Bymonthday[0] = 6 }},
	{field: "Byyearday", write: func(o *ROption) { o.Byyearday[0] = 6 }},
	{field: "Byweekno", write: func(o *ROption) { o.Byweekno[0] = 3 }},
	{field: "Byweekday", write: func(o *ROption) { o.Byweekday[0] = FR }},
	{field: "Byhour", write: func(o *ROption) { o.Byhour[0] = 11 }},
	{field: "Byminute", write: func(o *ROption) { o.Byminute[0] = 45 }},
	{field: "Bysecond", write: func(o *ROption) { o.Bysecond[0] = 30 }},
	{field: "Byeaster", write: func(o *ROption) { o.Byeaster[0] = 2 }, easter: true},
}

// pokeAllSlices writes element 0 of every non-empty option slice of o.
func pokeAllSlices(o *ROption) {
	v := reflect.ValueOf(o).Elem()
	for _, w := range cloneSliceWrites {
		if v.FieldByName(w.field).Len() > 0 {
			w.write(o)
		}
	}
}

// --- rule independence, both directions ---

func TestCloneRuleSliceIndependence(t *testing.T) {
	containers := []struct {
		name string
		get  func(r *RRule) *ROption
	}{
		{"OrigOptions", func(r *RRule) *ROption { return &r.OrigOptions }},
		{"Options", func(r *RRule) *ROption { return &r.Options }},
	}
	for _, c := range containers {
		for _, w := range cloneSliceWrites {
			c, w := c, w
			fixture := cloneFullRule
			if w.easter {
				fixture = cloneEasterRule
			}
			t.Run(fmt.Sprintf("%s/%s/forward", c.name, w.field), func(t *testing.T) {
				r := fixture(t)
				cl := r.Clone()
				want := snapRule(t, r)
				w.write(c.get(cl))
				want.check(t, "original after writing into the clone", r)
			})
			t.Run(fmt.Sprintf("%s/%s/reverse", c.name, w.field), func(t *testing.T) {
				r := fixture(t)
				cl := r.Clone()
				want := snapRule(t, cl)
				w.write(c.get(r))
				want.check(t, "clone after writing into the original", cl)
			})
		}
	}
}

func TestCloneRuleSetterIndependence(t *testing.T) {
	newStart := time.Date(2028, 1, 3, 9, 0, 0, 0, time.UTC)
	newUntil := time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC)
	setters := []struct {
		name string
		set  func(r *RRule)
	}{
		{"DTStart", func(r *RRule) { r.DTStart(newStart) }},
		{"Until", func(r *RRule) { r.Until(newUntil) }},
	}
	for _, s := range setters {
		s := s
		t.Run(s.name+"/forward", func(t *testing.T) {
			r := cloneFullRule(t)
			cl := r.Clone()
			want := snapRule(t, r)
			s.set(cl)
			want.check(t, "original after a setter on the clone", r)
		})
		t.Run(s.name+"/reverse", func(t *testing.T) {
			r := cloneFullRule(t)
			cl := r.Clone()
			want := snapRule(t, cl)
			s.set(r)
			want.check(t, "clone after a setter on the original", cl)
		})
	}
}

// A clone of a rule built without DTSTART takes the DTSTART of the set it is
// added to; the original keeps its own.
func TestCloneRuleAddedToSet(t *testing.T) {
	r := mustNewRule(t, ROption{Freq: DAILY, Count: 3})
	want := snapRule(t, r)
	cl := r.Clone()
	s := &Set{}
	setStart := time.Date(2027, 3, 1, 8, 0, 0, 0, time.UTC)
	s.DTStart(setStart)
	s.RRule(cl)
	if !cl.GetDTStart().Equal(setStart) {
		t.Fatalf("clone in the set starts at %v, want the set's %v", cl.GetDTStart(), setStart)
	}
	want.check(t, "original after adding its clone to a set", r)
}

// A rule whose options were reassigned without a rebuild clones as it is,
// not as a rebuild would be.
func TestCloneRuleDivergentOptions(t *testing.T) {
	r := mustNewRule(t, ROption{
		Freq:    DAILY,
		Dtstart: time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC),
		Count:   5,
	})
	r.OrigOptions.Freq = MONTHLY
	r.Options.Bymonth = []int{3}
	cl := r.Clone()
	if d := timesDiff(r.All(), cl.All()); d != "" {
		t.Errorf("clone occurrences differ from the original's: %s", d)
	}
	if got, want := cl.String(), r.String(); got != want {
		t.Errorf("clone String() = %q, want %q", got, want)
	}
	if !sameInstant(cl.GetUntil(), r.GetUntil()) {
		t.Errorf("clone GetUntil() = %v, want %v", cl.GetUntil(), r.GetUntil())
	}
	if !reflect.DeepEqual(cl.Options.Bymonth, []int{3}) || cl.OrigOptions.Freq != MONTHLY {
		t.Errorf("clone options were rebuilt: Freq %v, Bymonth %v", cl.OrigOptions.Freq, cl.Options.Bymonth)
	}
}

// --- set independence ---

const cloneSetText = "DTSTART:20270104T090000\n" +
	"RRULE:FREQ=WEEKLY;COUNT=8;BYDAY=MO,WE\n" +
	"RDATE;VALUE=DATE:20270110\n" +
	"RDATE;TZID=America/New_York:20270112T100000\n" +
	"RDATE:20270114T100000\n" +
	"EXDATE;VALUE=DATE:20270111\n" +
	"EXDATE;TZID=America/New_York:20270113T040000\n" +
	"EXDATE:20270118T090000"

func cloneSet(t *testing.T) *Set {
	t.Helper()
	s := mustSet(t, cloneSetText)
	if n := len(s.GetRDate()); cap(s.GetRDate()) <= n {
		t.Fatalf("fixture RDATE list has no spare capacity (len %d, cap %d)", n, cap(s.GetRDate()))
	}
	if n := len(s.GetExDate()); cap(s.GetExDate()) <= n {
		t.Fatalf("fixture EXDATE list has no spare capacity (len %d, cap %d)", n, cap(s.GetExDate()))
	}
	return s
}

func containsInstant(ts []time.Time, x time.Time) bool {
	for _, t := range ts {
		if t.Equal(x) {
			return true
		}
	}
	return false
}

// setSteps are applied in order to one side, checking the other after each.
func cloneSetSteps(t *testing.T, loc *time.Location) []struct {
	name string
	do   func(s *Set)
} {
	other := mustRule(t, "DTSTART:20270201T120000Z\nRRULE:FREQ=DAILY;COUNT=3")
	return []struct {
		name string
		do   func(s *Set)
	}{
		{"write GetRDate()[0]", func(s *Set) { s.GetRDate()[0] = time.Date(2027, 2, 9, 9, 0, 0, 0, loc) }},
		{"write GetExDate()[0]", func(s *Set) { s.GetExDate()[0] = time.Date(2027, 1, 4, 9, 0, 0, 0, loc) }},
		{"RDate", func(s *Set) { s.RDate(time.Date(2027, 2, 10, 9, 0, 0, 0, loc)) }},
		{"ExDate", func(s *Set) { s.ExDate(time.Date(2027, 1, 6, 9, 0, 0, 0, loc)) }},
		{"RRULE DTStart", func(s *Set) { s.GetRRule().DTStart(time.Date(2027, 1, 5, 9, 0, 0, 0, loc)) }},
		{"RRULE Until", func(s *Set) { s.GetRRule().Until(time.Date(2027, 1, 20, 0, 0, 0, 0, loc)) }},
		{"DTStart", func(s *Set) { s.DTStart(time.Date(2027, 1, 7, 9, 0, 0, 0, loc)) }},
		{"RRule", func(s *Set) { s.RRule(other.Clone()) }},
		{"SetRDates", func(s *Set) { s.SetRDates([]time.Time{time.Date(2027, 3, 1, 9, 0, 0, 0, loc)}) }},
		{"SetExDates", func(s *Set) { s.SetExDates([]time.Time{time.Date(2027, 2, 2, 12, 0, 0, 0, time.UTC)}) }},
	}
}

func TestCloneSetIndependence(t *testing.T) {
	t.Run("forward", func(t *testing.T) {
		s := cloneSet(t)
		cl := s.Clone()
		want := snapSet(t, s)
		for _, step := range cloneSetSteps(t, s.GetDTStart().Location()) {
			step.do(cl)
			want.check(t, "original after "+step.name+" on the clone", s)
		}
	})
	t.Run("reverse", func(t *testing.T) {
		s := cloneSet(t)
		cl := s.Clone()
		want := snapSet(t, cl)
		for _, step := range cloneSetSteps(t, s.GetDTStart().Location()) {
			step.do(s)
			want.check(t, "clone after "+step.name+" on the original", cl)
		}
	})
}

// Appends on both sides must not write into shared spare capacity.
func TestCloneSetCompetingAppends(t *testing.T) {
	check := func(t *testing.T, s *Set) {
		t.Helper()
		loc := s.GetDTStart().Location()
		a := time.Date(2027, 1, 20, 12, 0, 0, 0, loc)
		b := time.Date(2027, 1, 21, 12, 0, 0, 0, loc)
		cl := s.Clone()
		s.RDate(a)
		cl.RDate(b)
		if rd := s.GetRDate(); !rd[len(rd)-1].Equal(a) {
			t.Errorf("original's last RDATE is %v, want %v", rd[len(rd)-1], a)
		}
		if rd := cl.GetRDate(); !rd[len(rd)-1].Equal(b) {
			t.Errorf("clone's last RDATE is %v, want %v", rd[len(rd)-1], b)
		}
		if all := s.All(); !containsInstant(all, a) || containsInstant(all, b) {
			t.Errorf("original's occurrences: want %v and not %v, got %v", a, b, all)
		}
		if all := cl.All(); !containsInstant(all, b) || containsInstant(all, a) {
			t.Errorf("clone's occurrences: want %v and not %v, got %v", b, a, all)
		}

		e1 := time.Date(2027, 1, 25, 9, 0, 0, 0, loc)
		e2 := time.Date(2027, 1, 27, 9, 0, 0, 0, loc)
		cl = s.Clone()
		s.ExDate(e1)
		cl.ExDate(e2)
		if ex := s.GetExDate(); !ex[len(ex)-1].Equal(e1) {
			t.Errorf("original's last EXDATE is %v, want %v", ex[len(ex)-1], e1)
		}
		if ex := cl.GetExDate(); !ex[len(ex)-1].Equal(e2) {
			t.Errorf("clone's last EXDATE is %v, want %v", ex[len(ex)-1], e2)
		}
		if all := s.All(); containsInstant(all, e1) || !containsInstant(all, e2) {
			t.Errorf("original's occurrences: want %v excluded and %v kept, got %v", e1, e2, all)
		}
		if all := cl.All(); containsInstant(all, e2) || !containsInstant(all, e1) {
			t.Errorf("clone's occurrences: want %v excluded and %v kept, got %v", e2, e1, all)
		}
	}
	t.Run("parsed", func(t *testing.T) { check(t, cloneSet(t)) })
	t.Run("empty with capacity", func(t *testing.T) {
		s := &Set{}
		s.DTStart(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
		s.RRule(mustRule(t, "RRULE:FREQ=WEEKLY;COUNT=8;BYDAY=MO,WE"))
		// No public call leaves an empty list with spare capacity, so set
		// the lists directly: the hazard is append into shared storage.
		s.rdate = make([]time.Time, 0, 4)
		s.exdate = make([]time.Time, 0, 4)
		check(t, s)
	})
}

func TestCloneSetSharedRule(t *testing.T) {
	r := mustRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY;COUNT=5")
	s1, s2 := &Set{}, &Set{}
	s1.RRule(r)
	s2.RRule(r)
	s1.RDate(time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC))
	wantR, want1, want2 := snapRule(t, r), snapSet(t, s1), snapSet(t, s2)

	cl := s1.Clone()
	cl.DTStart(time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC))
	cl.GetRRule().Until(time.Date(2027, 1, 12, 0, 0, 0, 0, time.UTC))
	wantR.check(t, "shared rule after changing the clone", r)
	want1.check(t, "cloned set after changing the clone", s1)
	want2.check(t, "other set after changing the clone", s2)

	wantClone := snapSet(t, cl)
	r.DTStart(time.Date(2027, 1, 20, 9, 0, 0, 0, time.UTC))
	wantClone.check(t, "clone after changing the shared rule", cl)
}

// --- read-back, revision, example ---

func cloneResolver() TZIDResolver {
	return TZIDResolverFunc(func(name string) (*time.Location, error) {
		if name == "Custom/Zone" {
			return time.FixedZone("Custom/Zone", 3600), nil
		}
		return nil, fmt.Errorf("unknown zone %q", name)
	})
}

type ruleForm struct {
	name string
	make func(t *testing.T) *RRule
}

func cloneRuleForms() []ruleForm {
	parse := func(text string) func(t *testing.T) *RRule {
		return func(t *testing.T) *RRule { return mustRule(t, text) }
	}
	return []ruleForm{
		{"UTC", parse("DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY;UNTIL=20270110T090000Z")},
		{"floating", parse("DTSTART:20270104T090000\nRRULE:FREQ=DAILY;UNTIL=20270110T090000")},
		{"DATE", parse("DTSTART;VALUE=DATE:20270104\nRRULE:FREQ=DAILY;UNTIL=20270110")},
		{"TZID", parse("DTSTART;TZID=America/New_York:20270104T090000\nRRULE:FREQ=DAILY;UNTIL=20270110T140000Z")},
		{"resolver", func(t *testing.T) *RRule {
			t.Helper()
			r, err := Parser{Resolver: cloneResolver()}.RRule(
				"DTSTART;TZID=Custom/Zone:20270104T090000\nRRULE:FREQ=DAILY;UNTIL=20270110T080000Z")
			if err != nil {
				t.Fatal(err)
			}
			return r
		}},
		{"COUNT", parse("DTSTART;TZID=Europe/Paris:20270104T090000\nRRULE:FREQ=DAILY;COUNT=4")},
		{"code-built", func(t *testing.T) *RRule {
			t.Helper()
			ny, err := time.LoadLocation("America/New_York")
			if err != nil {
				t.Fatal(err)
			}
			return mustNewRule(t, ROption{
				Freq:    DAILY,
				Dtstart: time.Date(2027, 1, 4, 9, 0, 0, 0, ny),
				Until:   time.Date(2027, 1, 10, 9, 0, 0, 0, ny),
			})
		}},
	}
}

func TestCloneRuleReadBack(t *testing.T) {
	for _, f := range cloneRuleForms() {
		f := f
		t.Run(f.name, func(t *testing.T) {
			r := f.make(t)
			cl := r.Clone()
			if got, want := cl.String(), r.String(); got != want {
				t.Errorf("clone String() = %q, want %q", got, want)
			}
			if d := timesDiff(r.All(), cl.All()); d != "" {
				t.Errorf("clone occurrences differ: %s", d)
			}
		})
	}
}

func TestCloneSetReadBack(t *testing.T) {
	parse := func(text string) func(t *testing.T) *Set {
		return func(t *testing.T) *Set { return mustSet(t, text) }
	}
	forms := []struct {
		name string
		make func(t *testing.T) *Set
	}{
		{"floating", parse(cloneSetText)},
		{"UTC", parse("DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY;COUNT=5\n" +
			"RDATE:20270110T090000Z\nEXDATE:20270105T090000Z")},
		{"DATE", parse("DTSTART;VALUE=DATE:20270104\nRRULE:FREQ=DAILY;COUNT=5\n" +
			"RDATE;VALUE=DATE:20270110\nEXDATE;VALUE=DATE:20270105")},
		{"TZID", parse("DTSTART;TZID=America/New_York:20270104T090000\nRRULE:FREQ=DAILY;COUNT=5\n" +
			"RDATE;TZID=Europe/Paris:20270110T150000\nEXDATE;TZID=America/New_York:20270105T090000")},
		{"no RRULE", parse("DTSTART:20270104T090000\nRDATE:20270105T090000,20270106T090000")},
		{"resolver", func(t *testing.T) *Set {
			t.Helper()
			s, err := Parser{Resolver: cloneResolver()}.RRuleSet(
				"DTSTART;TZID=Custom/Zone:20270104T090000\nRRULE:FREQ=DAILY;COUNT=5\n" +
					"RDATE;TZID=Custom/Zone:20270110T090000\nEXDATE;TZID=Custom/Zone:20270105T090000")
			if err != nil {
				t.Fatal(err)
			}
			return s
		}},
		{"code-built", func(t *testing.T) *Set {
			t.Helper()
			s := &Set{}
			s.DTStart(time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
			s.RRule(mustRule(t, "RRULE:FREQ=DAILY;COUNT=5"))
			s.RDate(time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC))
			s.ExDate(time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC))
			return s
		}},
		{"mixed", func(t *testing.T) *Set {
			t.Helper()
			s := mustSet(t, cloneSetText)
			s.RDate(time.Date(2027, 1, 30, 9, 0, 0, 0, time.UTC))
			s.ExDate(time.Date(2027, 1, 13, 9, 0, 0, 0, time.UTC))
			return s
		}},
	}
	for _, f := range forms {
		f := f
		t.Run(f.name, func(t *testing.T) {
			s := f.make(t)
			cl := s.Clone()
			if got, want := cl.String(), s.String(); got != want {
				t.Errorf("clone String() = %q, want %q", got, want)
			}
			if d := timesDiff(s.All(), cl.All()); d != "" {
				t.Errorf("clone occurrences differ: %s", d)
			}
		})
	}
}

func lineWithPrefix(text, prefix string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, prefix) {
			return l
		}
	}
	return ""
}

func cloneUntilText(text string) string {
	i := strings.Index(text, "UNTIL=")
	if i < 0 {
		return ""
	}
	rest := text[i:]
	if j := strings.IndexAny(rest, ";\n"); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// The documented recipe revises other options and keeps how DTSTART and
// UNTIL were written.
func TestCloneRevisionKeepsWrittenForms(t *testing.T) {
	for _, f := range cloneRuleForms() {
		f := f
		t.Run(f.name, func(t *testing.T) {
			r := f.make(t)
			want := snapRule(t, r)
			opt := r.Clone().OrigOptions
			opt.Freq = WEEKLY
			opt.Byweekday = []Weekday{MO, WE}
			r2, err := NewRRule(opt)
			if err != nil {
				t.Fatal(err)
			}
			got := r2.String()
			if a, b := lineWithPrefix(got, "DTSTART"), lineWithPrefix(r.String(), "DTSTART"); a != b {
				t.Errorf("revised DTSTART line %q, want %q", a, b)
			}
			if a, b := cloneUntilText(got), cloneUntilText(r.String()); a != b {
				t.Errorf("revised %q, want %q", a, b)
			}
			if !strings.Contains(got, "FREQ=WEEKLY") || !strings.Contains(got, "BYDAY=MO,WE") {
				t.Errorf("revision not applied: %q", got)
			}
			want.check(t, "original after revising a clone's options", r)
		})
	}
}

// codeBuiltDTStartLine is how DTSTART reads when opt carries no parse record.
func codeBuiltDTStartLine(t *testing.T, opt ROption) string {
	t.Helper()
	opt.parse = nil
	return lineWithPrefix(mustNewRule(t, opt).String(), "DTSTART")
}

// The written form is kept only while the value and location are unchanged. These assert existing behaviour, so it is seen.
func TestCloneRevisionBoundaries(t *testing.T) {
	const floating = "DTSTART:20270104T090000\nRRULE:FREQ=DAILY;COUNT=3"
	t.Run("changed value", func(t *testing.T) {
		r := mustRule(t, floating)
		opt := r.Clone().OrigOptions
		opt.Dtstart = opt.Dtstart.Add(time.Hour)
		r2 := mustNewRule(t, opt)
		got := lineWithPrefix(r2.String(), "DTSTART")
		if want := codeBuiltDTStartLine(t, opt); got != want {
			t.Errorf("DTSTART line %q, want the code-built %q", got, want)
		}
		if got == "DTSTART:20270104T100000" {
			t.Errorf("a changed value kept the floating form: %q", got)
		}
	})
	t.Run("same instant, other location", func(t *testing.T) {
		r := mustRule(t, floating)
		opt := r.Clone().OrigOptions
		opt.Dtstart = opt.Dtstart.In(time.FixedZone("Other", 0))
		r2 := mustNewRule(t, opt)
		got := lineWithPrefix(r2.String(), "DTSTART")
		if want := codeBuiltDTStartLine(t, opt); got != want {
			t.Errorf("DTSTART line %q, want the code-built %q", got, want)
		}
		if got == lineWithPrefix(r.String(), "DTSTART") {
			t.Errorf("a changed location kept the parsed form: %q", got)
		}
	})
	t.Run("DATE revised to HOURLY", func(t *testing.T) {
		// The DATE form is kept, so the text is a DATE DTSTART with a
		// sub-daily FREQ. Default parsing reads it back to the same text.
		r := mustRule(t, "DTSTART;VALUE=DATE:20270104\nRRULE:FREQ=DAILY;COUNT=3")
		opt := r.Clone().OrigOptions
		opt.Freq = HOURLY
		r2 := mustNewRule(t, opt)
		text := r2.String()
		if want := "DTSTART;VALUE=DATE:20270104\nRRULE:FREQ=HOURLY;COUNT=3"; text != want {
			t.Errorf("revised text %q, want %q", text, want)
		}
		back, err := StrToRRule(text)
		if err != nil {
			t.Fatalf("default parsing rejected %q: %v", text, err)
		}
		if back.String() != text {
			t.Errorf("read back as %q, want %q", back.String(), text)
		}
	})
}

// A rule built without DTSTART keeps the zero in its clone; the recipe sets
// it from GetDTStart.
func TestCloneRuleWithoutDTStart(t *testing.T) {
	r := mustNewRule(t, ROption{Freq: DAILY, Count: 3})
	cl := r.Clone()
	if !cl.OrigOptions.Dtstart.IsZero() {
		t.Errorf("clone OrigOptions.Dtstart = %v, want zero", cl.OrigOptions.Dtstart)
	}
	if got, want := cl.String(), r.String(); got != want {
		t.Errorf("clone String() = %q, want %q", got, want)
	}
	opt := r.Clone().OrigOptions
	if opt.Dtstart.IsZero() {
		opt.Dtstart = r.GetDTStart()
	}
	r2 := mustNewRule(t, opt)
	if !sameInstant(r2.GetDTStart(), r.GetDTStart()) {
		t.Errorf("recipe GetDTStart() = %v, want %v", r2.GetDTStart(), r.GetDTStart())
	}
	if d := timesDiff(r.All(), r2.All()); d != "" {
		t.Errorf("recipe occurrences differ: %s", d)
	}
}

func ExampleRRule_Clone() {
	r, _ := StrToRRule("DTSTART:20270104T090000\nRRULE:FREQ=DAILY;COUNT=3")

	opt := r.Clone().OrigOptions
	opt.Freq = WEEKLY
	weekly, _ := NewRRule(opt)

	fmt.Println(r)
	fmt.Println(weekly)
	// Output:
	// DTSTART:20270104T090000
	// RRULE:FREQ=DAILY;COUNT=3
	// DTSTART:20270104T090000
	// RRULE:FREQ=WEEKLY;COUNT=3
}

// --- running iterators and edge cases ---

func TestCloneWhileIterating(t *testing.T) {
	const k = 4
	run := func(t *testing.T, iter func() Next, want []time.Time, mutateClone func()) {
		t.Helper()
		var ready, done sync.WaitGroup
		start := make(chan struct{})
		got := make([][]time.Time, k)
		for i := 0; i < k; i++ {
			ready.Add(1)
			done.Add(1)
			go func(i int) {
				defer done.Done()
				next := iter()
				for j := 0; j < 2; j++ {
					if v, ok := next(); ok {
						got[i] = append(got[i], v)
					}
				}
				ready.Done()
				<-start
				for v, ok := next(); ok; v, ok = next() {
					got[i] = append(got[i], v)
				}
			}(i)
		}
		ready.Wait()
		mutateClone()
		close(start)
		done.Wait()
		for i := range got {
			if d := timesDiff(want, got[i]); d != "" {
				t.Errorf("iterator %d: %s", i, d)
			}
		}
	}

	t.Run("rule", func(t *testing.T) {
		r := cloneFullRule(t)
		want := r.All()
		run(t, func() Next { return r.Iterator() }, want, func() {
			cl := r.Clone()
			pokeAllSlices(&cl.OrigOptions)
			pokeAllSlices(&cl.Options)
			cl.DTStart(time.Date(2028, 1, 3, 9, 0, 0, 0, time.UTC))
			cl.Until(time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC))
			next := cl.Iterator()
			for _, ok := next(); ok; _, ok = next() {
			}
		})
	})
	t.Run("set", func(t *testing.T) {
		s := cloneSet(t)
		want := s.All()
		loc := s.GetDTStart().Location()
		run(t, func() Next { return s.Iterator() }, want, func() {
			cl := s.Clone()
			cl.GetRDate()[0] = time.Date(2027, 2, 9, 9, 0, 0, 0, loc)
			cl.GetExDate()[0] = time.Date(2027, 1, 4, 9, 0, 0, 0, loc)
			pokeAllSlices(&cl.GetRRule().OrigOptions)
			pokeAllSlices(&cl.GetRRule().Options)
			cl.RDate(time.Date(2027, 2, 10, 9, 0, 0, 0, loc))
			cl.ExDate(time.Date(2027, 1, 6, 9, 0, 0, 0, loc))
			cl.DTStart(time.Date(2027, 1, 7, 9, 0, 0, 0, loc))
			cl.RRule(mustRule(t, "DTSTART:20270201T120000Z\nRRULE:FREQ=DAILY;COUNT=3"))
			cl.SetRDates([]time.Time{time.Date(2027, 3, 1, 9, 0, 0, 0, loc)})
			cl.SetExDates(nil)
			next := cl.Iterator()
			for _, ok := next(); ok; _, ok = next() {
			}
		})
	})
}

// TestCloneConcurrentWithIteration overlaps the two sides: while
// goroutines iterate the original again and again, the test goroutine takes
// clones, changes them and iterates them. Nothing orders the two, so -race
// sees the accesses interleave. TestCloneWhileIterating pins the order instead.
func TestCloneConcurrentWithIteration(t *testing.T) {
	const k, rounds = 4, 20
	overlap := func(t *testing.T, iter func() Next, want []time.Time, useClone func()) {
		t.Helper()
		stop := make(chan struct{})
		errs := make(chan string, k)
		var wg sync.WaitGroup
		for i := 0; i < k; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-stop:
						return
					default:
					}
					var got []time.Time
					next := iter()
					for v, ok := next(); ok; v, ok = next() {
						got = append(got, v)
					}
					if d := timesDiff(want, got); d != "" {
						errs <- d
						return
					}
				}
			}()
		}
		for i := 0; i < rounds; i++ {
			useClone()
		}
		close(stop)
		wg.Wait()
		close(errs)
		for d := range errs {
			t.Errorf("an iterator on the original changed: %s", d)
		}
	}

	t.Run("rule", func(t *testing.T) {
		r := cloneFullRule(t)
		overlap(t, func() Next { return r.Iterator() }, r.All(), func() {
			cl := r.Clone()
			pokeAllSlices(&cl.OrigOptions)
			pokeAllSlices(&cl.Options)
			cl.DTStart(time.Date(2028, 1, 3, 9, 0, 0, 0, time.UTC))
			cl.Until(time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC))
			next := cl.Iterator()
			for _, ok := next(); ok; _, ok = next() {
			}
		})
	})
	t.Run("set", func(t *testing.T) {
		s := cloneSet(t)
		loc := s.GetDTStart().Location()
		other := mustRule(t, "DTSTART:20270201T120000Z\nRRULE:FREQ=DAILY;COUNT=3")
		overlap(t, func() Next { return s.Iterator() }, s.All(), func() {
			cl := s.Clone()
			cl.GetRDate()[0] = time.Date(2027, 2, 9, 9, 0, 0, 0, loc)
			cl.GetExDate()[0] = time.Date(2027, 1, 4, 9, 0, 0, 0, loc)
			pokeAllSlices(&cl.GetRRule().OrigOptions)
			pokeAllSlices(&cl.GetRRule().Options)
			cl.RDate(time.Date(2027, 2, 10, 9, 0, 0, 0, loc))
			cl.ExDate(time.Date(2027, 1, 6, 9, 0, 0, 0, loc))
			cl.DTStart(time.Date(2027, 1, 7, 9, 0, 0, 0, loc))
			next := cl.Iterator()
			for _, ok := next(); ok; _, ok = next() {
			}
			cl.RRule(other.Clone())
			cl.SetRDates([]time.Time{time.Date(2027, 3, 1, 9, 0, 0, 0, loc)})
			cl.SetExDates(nil)
		})
	})
}

func TestCloneEdgeCases(t *testing.T) {
	t.Run("nil rule", func(t *testing.T) {
		var r *RRule
		if r.Clone() != nil {
			t.Error("(*RRule)(nil).Clone() is not nil")
		}
	})
	t.Run("nil set", func(t *testing.T) {
		var s *Set
		if s.Clone() != nil {
			t.Error("(*Set)(nil).Clone() is not nil")
		}
	})
	t.Run("set without RRULE", func(t *testing.T) {
		s := &Set{}
		s.RDate(time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC))
		s.RDate(time.Date(2027, 1, 6, 9, 0, 0, 0, time.UTC))
		cl := s.Clone()
		if cl.GetRRule() != nil {
			t.Error("clone of a set without RRULE has one")
		}
		want := snapSet(t, s)
		want.check(t, "clone", cl)
		cl.RDate(time.Date(2027, 1, 7, 9, 0, 0, 0, time.UTC))
		want.check(t, "original after RDate on the clone", s)
	})
	t.Run("empty set", func(t *testing.T) {
		s := &Set{}
		cl := s.Clone()
		snapSet(t, s).check(t, "clone of an empty set", cl)
	})
	t.Run("BYSECOND=60 only", func(t *testing.T) {
		r := mustNewRule(t, ROption{
			Freq:     MINUTELY,
			Dtstart:  time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC),
			Count:    3,
			Bysecond: []int{60},
		})
		cl := r.Clone()
		if n := len(cl.All()); n != 0 || len(r.All()) != 0 {
			t.Errorf("BYSECOND=60 rule: original %d, clone %d occurrences, want 0", len(r.All()), n)
		}
		if got, want := cl.String(), r.String(); got != want {
			t.Errorf("clone String() = %q, want %q", got, want)
		}
	})
	t.Run("clone of a clone", func(t *testing.T) {
		r := cloneFullRule(t)
		want := snapRule(t, r)
		cl2 := r.Clone().Clone()
		want.check(t, "clone of a clone", cl2)
		pokeAllSlices(&cl2.OrigOptions)
		pokeAllSlices(&cl2.Options)
		want.check(t, "original after writing into a clone of a clone", r)
	})
	t.Run("nil and empty slices", func(t *testing.T) {
		r := mustNewRule(t, ROption{
			Freq:    DAILY,
			Dtstart: time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC),
			Count:   2,
			Bymonth: nil,
			Byhour:  []int{},
		})
		cl := r.Clone()
		if cl.OrigOptions.Bymonth != nil {
			t.Error("clone OrigOptions.Bymonth is not nil")
		}
		if cl.OrigOptions.Byhour == nil || len(cl.OrigOptions.Byhour) != 0 {
			t.Errorf("clone OrigOptions.Byhour = %#v, want empty non-nil", cl.OrigOptions.Byhour)
		}
		for _, pair := range []struct {
			name      string
			orig, got ROption
		}{{"OrigOptions", r.OrigOptions, cl.OrigOptions}, {"Options", r.Options, cl.Options}} {
			if !reflect.DeepEqual(pair.orig, pair.got) {
				t.Errorf("%s differ:\n got  %#v\n want %#v", pair.name, pair.got, pair.orig)
			}
			ov, gv := reflect.ValueOf(pair.orig), reflect.ValueOf(pair.got)
			for i := 0; i < ov.NumField(); i++ {
				if ov.Field(i).Kind() != reflect.Slice {
					continue
				}
				if ov.Field(i).IsNil() != gv.Field(i).IsNil() {
					t.Errorf("%s.%s: original nil %v, clone nil %v", pair.name,
						ov.Type().Field(i).Name, ov.Field(i).IsNil(), gv.Field(i).IsNil())
				}
			}
		}
	})
}

// --- structural guard and pinned sharing ---

// cloneFieldPolicy classifies every field of every package-owned type that
// TestCloneStructuralGuard reaches from RRule, ROption and Set:
//   - "value": copied by value; must not be a reference kind, and a struct
//     value is walked in turn;
//   - "copy": a slice Clone copies into new storage (cap == len); its
//     elements are values or shared pointers;
//   - "options": an ROption that Clone copies with cloneOptions;
//   - "clone": a *RRule that Set.Clone replaces with its Clone;
//   - "share": a pointer Clone shares on purpose; its target type must be in
//     cloneSharedImmutable, and the guard walks that type as shared.
//
// Inside a shared type only "value" and "share" fields are allowed: Clone
// never copies what a shared pointer reaches.
var cloneFieldPolicy = map[string]map[string]string{
	"RRule": {
		"OrigOptions": "options", "Options": "options",
		"freq": "value", "dtstart": "value", "anchor": "value", "interval": "value",
		"wkst": "value", "count": "value", "until": "value", "untilKey": "value",
		"empty":    "value",
		"bysetpos": "copy", "bymonth": "copy", "bymonthday": "copy", "bynmonthday": "copy",
		"byyearday": "copy", "byweekno": "copy", "byweekday": "copy", "bynweekday": "copy",
		"byhour": "copy", "byminute": "copy", "bysecond": "copy", "byeaster": "copy",
		"timeset": "copy",
	},
	"ROption": {
		"Freq": "value", "Dtstart": "value", "Interval": "value", "Wkst": "value",
		"Count": "value", "Until": "value",
		"Bysetpos": "copy", "Bymonth": "copy", "Bymonthday": "copy", "Byyearday": "copy",
		"Byweekno": "copy", "Byweekday": "copy", "Byhour": "copy", "Byminute": "copy",
		"Bysecond": "copy", "Byeaster": "copy",
		"parse": "share",
	},
	"Set": {
		"dtstart": "value", "parsedStart": "share", "rrule": "clone",
		"rdate": "copy", "exdate": "copy", "rdateParsed": "copy", "exdateParsed": "copy",
	},
	"Weekday":       {"weekday": "value", "n": "value"},
	"civilFields":   {"year": "value", "month": "value", "day": "value", "hour": "value", "minute": "value", "second": "value"},
	"parseMetadata": {"dtstart": "share", "until": "share"},
	"periodEnd":     {"end": "value", "endUTC": "value", "duration": "value"},
	"parsedTime": {
		"form": "value", "nominal": "value", "location": "share", "snapshot": "value",
		"hasTZID": "value", "tzid": "value", "period": "share",
	},
}

// cloneSharedImmutable lists the types Clone shares by pointer, and why
// sharing them is safe. A "share" field must point to one of these.
var cloneSharedImmutable = map[reflect.Type]string{
	// Built once by the parser. Setters replace ROption.parse and never
	// write through it (civil_time.go setParsedStart, setParsedUntil).
	reflect.TypeOf(parseMetadata{}): "parse record",
	// Built once by the parser. Set.DTStart, Set.RRule and the ROption
	// setters replace the pointer; nothing writes through it.
	reflect.TypeOf(parsedTime{}): "parse record",
	// The end of an RDATE PERIOD value, built once by the parser and never
	// written after (period.go).
	reflect.TypeOf(periodEnd{}): "parse record",
	// Go treats a *time.Location as immutable once it is built.
	reflect.TypeOf(time.Location{}): "time zone",
}

// cloneExternalValues lists the struct types from other packages that Clone
// copies by value, and why that copy shares nothing mutable.
var cloneExternalValues = map[reflect.Type]string{
	// Its only pointer is an immutable *time.Location.
	reflect.TypeOf(time.Time{}): "time value",
}

func isReferenceKind(k reflect.Kind) bool {
	switch k {
	case reflect.Slice, reflect.Map, reflect.Ptr, reflect.Interface, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return true
	}
	return false
}

// cloneGuardFixture fills every "copy" field of RRule, both ROptions and Set.
func cloneGuardFixture(t *testing.T) *Set {
	t.Helper()
	r := mustNewRule(t, ROption{
		Freq:       YEARLY,
		Dtstart:    time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC),
		Count:      2,
		Bysetpos:   []int{1},
		Bymonth:    []int{1},
		Bymonthday: []int{4, -1},
		Byyearday:  []int{4},
		Byweekno:   []int{1},
		Byweekday:  []Weekday{MO, MO.Nth(1)},
		Byhour:     []int{9},
		Byminute:   []int{0},
		Bysecond:   []int{0},
		Byeaster:   []int{0},
	})
	s := mustSet(t, "DTSTART:20270104T090000\nRDATE;VALUE=DATE:20270110\nEXDATE;VALUE=DATE:20270111")
	s.RRule(r)
	return s
}

// cloneGuard walks the types Clone copies, failing on any field or type that
// cloneFieldPolicy does not classify.
type cloneGuard struct {
	t       *testing.T
	pkg     string
	visited map[cloneGuardKey]bool
	reached map[string]bool
	used    map[reflect.Type]bool // entries of cloneSharedImmutable and cloneExternalValues the walk met
}

type cloneGuardKey struct {
	typ    reflect.Type
	shared bool
}

func (g *cloneGuard) owned(t reflect.Type) bool { return t.PkgPath() == g.pkg }

func (g *cloneGuard) walkStruct(t reflect.Type, path string, shared bool) {
	if g.visited[cloneGuardKey{t, shared}] {
		return
	}
	g.visited[cloneGuardKey{t, shared}] = true
	g.reached[t.Name()] = true
	policy, ok := cloneFieldPolicy[t.Name()]
	if !ok {
		g.t.Errorf("type %s (reached at %s) is not classified for Clone: add each of its fields to "+
			"cloneFieldPolicy in clone_test.go, and update clone.go if Clone must copy any of them",
			t.Name(), path)
		return
	}
	seen := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		seen[f.Name] = true
		where := path + "." + f.Name
		p, ok := policy[f.Name]
		if !ok {
			g.t.Errorf("field %s.%s (%s, reached at %s) is not classified for Clone: decide whether Clone "+
				"copies or shares it, update clone.go, and add it to cloneFieldPolicy in clone_test.go",
				t.Name(), f.Name, f.Type.Kind(), where)
			continue
		}
		g.field(t, f, p, where, shared)
	}
	for field := range policy {
		if !seen[field] {
			g.t.Errorf("cloneFieldPolicy lists %s.%s, which no longer exists: remove it from clone_test.go",
				t.Name(), field)
		}
	}
}

func (g *cloneGuard) field(owner reflect.Type, f reflect.StructField, p, where string, shared bool) {
	k := f.Type.Kind()
	if shared && p != "value" && p != "share" {
		g.t.Errorf("field %s (%q) is inside %s, which Clone shares, so Clone never copies it: make it a "+
			"value or a shared immutable pointer, or stop sharing %s in clone.go", where, p, owner.Name(),
			owner.Name())
		return
	}
	switch p {
	case "value":
		if isReferenceKind(k) {
			g.t.Errorf("field %s is a %s but classified \"value\": a copy would share it; update clone.go "+
				"and cloneFieldPolicy in clone_test.go", where, k)
			return
		}
		g.value(f.Type, where, shared)
	case "copy":
		if n := owner.Name(); n != "RRule" && n != "ROption" && n != "Set" {
			g.t.Errorf("field %s is classified \"copy\" inside %s: the storage checks below cover only "+
				"RRule, ROption and Set, so a nested copy needs a dynamic check in clone_test.go first", where, n)
			return
		}
		if k != reflect.Slice {
			g.t.Errorf("field %s is a %s but classified \"copy\" (slices only)", where, k)
			return
		}
		g.element(f.Type.Elem(), where+"[]", shared)
	case "options":
		if f.Type != reflect.TypeOf(ROption{}) {
			g.t.Errorf("field %s is %s but classified \"options\"", where, f.Type)
			return
		}
		g.walkStruct(f.Type, where, false)
	case "clone":
		if f.Type != reflect.TypeOf(&RRule{}) {
			g.t.Errorf("field %s is %s but classified \"clone\"", where, f.Type)
			return
		}
		g.walkStruct(f.Type.Elem(), where, false)
	case "share":
		if k != reflect.Ptr {
			g.t.Errorf("field %s is a %s but classified \"share\" (pointers only)", where, k)
			return
		}
		g.shared(f.Type.Elem(), where)
	default:
		g.t.Errorf("cloneFieldPolicy[%q][%q] = %q is not a known policy", owner.Name(), f.Name, p)
	}
}

// value checks a type copied by value.
func (g *cloneGuard) value(t reflect.Type, where string, shared bool) {
	switch t.Kind() {
	case reflect.Struct:
		if g.owned(t) {
			g.walkStruct(t, where, shared)
		} else if _, ok := cloneExternalValues[t]; ok {
			g.used[t] = true
		} else {
			g.t.Errorf("%s is a %s, from another package, copied by value: add it to cloneExternalValues in "+
				"clone_test.go with why the copy shares nothing mutable, or copy it in clone.go", where, t)
		}
	case reflect.Array:
		g.value(t.Elem(), where+"[]", shared)
	default:
		if isReferenceKind(t.Kind()) {
			g.t.Errorf("%s is a %s copied by value: a copy would share it", where, t.Kind())
		}
	}
}

// element checks the element type of a slice Clone copies: the copy holds the
// same elements, so they must be values or shared immutable pointers.
func (g *cloneGuard) element(t reflect.Type, where string, shared bool) {
	if t.Kind() == reflect.Ptr {
		g.shared(t.Elem(), where)
		return
	}
	if isReferenceKind(t.Kind()) {
		g.t.Errorf("%s holds %s values: copying the slice would share each element's storage", where, t.Kind())
		return
	}
	g.value(t, where, shared)
}

// shared checks the target of a pointer Clone shares.
func (g *cloneGuard) shared(t reflect.Type, where string) {
	if _, ok := cloneSharedImmutable[t]; !ok {
		g.t.Errorf("%s points to %s, which Clone shares: add %s to cloneSharedImmutable in clone_test.go "+
			"with why nothing writes through it, or copy it in clone.go", where, t, t)
		return
	}
	g.used[t] = true
	if g.owned(t) && t.Kind() == reflect.Struct {
		g.walkStruct(t, where, true)
	}
}

func TestCloneStructuralGuard(t *testing.T) {
	g := &cloneGuard{
		t:       t,
		pkg:     reflect.TypeOf(RRule{}).PkgPath(),
		visited: map[cloneGuardKey]bool{},
		reached: map[string]bool{},
		used:    map[reflect.Type]bool{},
	}
	g.walkStruct(reflect.TypeOf(RRule{}), "RRule", false)
	g.walkStruct(reflect.TypeOf(ROption{}), "ROption", false)
	g.walkStruct(reflect.TypeOf(Set{}), "Set", false)
	for name := range cloneFieldPolicy {
		if !g.reached[name] {
			t.Errorf("cloneFieldPolicy lists type %s, which Clone no longer reaches: remove it from clone_test.go",
				name)
		}
	}
	for _, list := range []struct {
		name  string
		types map[reflect.Type]string
	}{{"cloneSharedImmutable", cloneSharedImmutable}, {"cloneExternalValues", cloneExternalValues}} {
		for typ := range list.types {
			if !g.used[typ] {
				t.Errorf("%s lists %s, which Clone no longer reaches: remove it from clone_test.go", list.name, typ)
			}
		}
	}

	// Dynamic part: every "copy" field holds new storage in the clone.
	s := cloneGuardFixture(t)
	cl := s.Clone()
	var empty []string
	checkCopies := func(label, typeName string, orig, clone reflect.Value) {
		for field, p := range cloneFieldPolicy[typeName] {
			if p != "copy" {
				continue
			}
			o, c := orig.FieldByName(field), clone.FieldByName(field)
			where := label + "." + field
			if o.Len() == 0 {
				empty = append(empty, where)
				if o.IsNil() != c.IsNil() || c.Len() != 0 || c.Cap() != 0 {
					t.Errorf("%s: empty original (nil %v) cloned as nil %v, len %d, cap %d",
						where, o.IsNil(), c.IsNil(), c.Len(), c.Cap())
				}
				continue
			}
			if c.Pointer() == o.Pointer() {
				t.Errorf("%s: clone shares the original's storage", where)
			}
			if c.Len() != o.Len() || c.Cap() != c.Len() {
				t.Errorf("%s: clone len %d cap %d, want len %d and cap == len", where, c.Len(), c.Cap(), o.Len())
			}
		}
	}
	sv, cv := reflect.ValueOf(s).Elem(), reflect.ValueOf(cl).Elem()
	checkCopies("Set", "Set", sv, cv)
	rv, crv := reflect.ValueOf(s.GetRRule()).Elem(), reflect.ValueOf(cl.GetRRule()).Elem()
	if s.GetRRule() == cl.GetRRule() {
		t.Error("Set clone holds the original's *RRule")
	}
	checkCopies("RRule", "RRule", rv, crv)
	checkCopies("RRule.OrigOptions", "ROption", rv.FieldByName("OrigOptions"), crv.FieldByName("OrigOptions"))
	checkCopies("RRule.Options", "ROption", rv.FieldByName("Options"), crv.FieldByName("Options"))
	if len(empty) > 0 {
		t.Errorf("guard fixture leaves these \"copy\" fields empty, so the check is vacuous for them: %v", empty)
	}
}

func TestNewRRuleSharesOrigOptions(t *testing.T) {
	r := mustNewRule(t, ROption{
		Freq:    YEARLY,
		Dtstart: time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC),
		Count:   2,
		Bymonth: []int{1, 2},
	})
	r2, err := NewRRule(r.OrigOptions)
	if err != nil {
		t.Fatal(err)
	}
	r2.OrigOptions.Bymonth[0] = 7
	if r.OrigOptions.Bymonth[0] != 7 || !strings.Contains(r.String(), "BYMONTH=7,2") {
		t.Errorf("NewRRule(r.OrigOptions) no longer shares r's option slices; this sharing is " +
			"documented in doc.go (Clone paragraph). If the change is deliberate, update that " +
			"paragraph, Clone's doc comment and this test.")
	}
}
