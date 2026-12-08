package rrule

import (
	"fmt"
	"testing"
	"time"
)

// Year 0 of the proleptic Gregorian calendar is a valid year in Go's time
// package and in the parser (kentonium3/rrule-go#27). These tests pin the
// iterator's output for rules whose DTSTART falls in year 0.

func utcDate(year int, month time.Month, day, hour, min, sec int) time.Time {
	return time.Date(year, month, day, hour, min, sec, 0, time.UTC)
}

func year0Times(t *testing.T, values ...string) []time.Time {
	t.Helper()
	var out []time.Time
	for _, v := range values {
		tm, err := time.Parse("2006-01-02", v)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, tm)
	}
	return out
}

func TestYear0Frequencies(t *testing.T) {
	for _, tt := range []struct {
		freq Frequency
		want []string
	}{
		{MONTHLY, []string{"0000-01-01", "0000-02-01", "0000-03-01"}},
		// 0000-01-01 is a Saturday, like 2000-01-01, 400 years per cycle later.
		{WEEKLY, []string{"0000-01-01", "0000-01-08", "0000-01-15"}},
		{YEARLY, []string{"0000-01-01", "0001-01-01", "0002-01-01"}},
		{DAILY, []string{"0000-01-01", "0000-01-02", "0000-01-03"}},
	} {
		want := year0Times(t, tt.want...)
		t.Run("text/"+tt.freq.String(), func(t *testing.T) {
			r, err := StrToRRule("DTSTART:00000101T000000Z\nRRULE:FREQ=" + tt.freq.String() + ";COUNT=3")
			if err != nil {
				t.Fatal(err)
			}
			if got := r.All(); !timesEqual(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
		t.Run("options/"+tt.freq.String(), func(t *testing.T) {
			r, err := NewRRule(ROption{Freq: tt.freq, Count: 3, Dtstart: utcDate(0, 1, 1, 0, 0, 0)})
			if err != nil {
				t.Fatal(err)
			}
			if got := r.All(); !timesEqual(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestYear0IntoLaterYears(t *testing.T) {
	// MONTHLY across the year-0/1 boundary: the year tables must rebuild.
	r, err := NewRRule(ROption{Freq: MONTHLY, Count: 15, Bymonthday: []int{-1}, Dtstart: utcDate(0, 1, 1, 0, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	got := r.All()
	if len(got) != 15 || !got[1].Equal(utcDate(0, 2, 29, 0, 0, 0)) || !got[13].Equal(utcDate(1, 2, 28, 0, 0, 0)) {
		t.Errorf("month ends from year 0: %v", got)
	}
	// Year 0 is a leap year: 29 February recurs in 0, 4 and 8.
	r, err = NewRRule(ROption{Freq: YEARLY, Count: 3, Bymonth: []int{2}, Bymonthday: []int{29}, Dtstart: utcDate(0, 1, 1, 0, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	want := year0Times(t, "0000-02-29", "0004-02-29", "0008-02-29")
	if got := r.All(); !timesEqual(got, want) {
		t.Errorf("leap days from year 0: got %v, want %v", got, want)
	}
}

// Go's zero time is 0001-01-01T00:00:00Z. The iterators used it to mean "no
// previous occurrence", so an occurrence exactly there could be duplicated.
func TestZeroInstantOccurrence(t *testing.T) {
	t.Run("set rrule and rdate", func(t *testing.T) {
		set, err := StrToRRuleSet("DTSTART:00001231T000000Z\nRRULE:FREQ=DAILY;COUNT=3\nRDATE:00010101T000000Z")
		if err != nil {
			t.Fatal(err)
		}
		want := year0Times(t, "0000-12-31", "0001-01-01", "0001-01-02")
		if got := set.All(); !timesEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("set exdate", func(t *testing.T) {
		set, err := StrToRRuleSet("DTSTART:00001231T000000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:00010101T000000Z")
		if err != nil {
			t.Fatal(err)
		}
		want := year0Times(t, "0000-12-31", "0001-01-02")
		if got := set.All(); !timesEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("set dates only", func(t *testing.T) {
		// No DTSTART and no RRULE: the duplicate came only from the sentinel.
		set := &Set{}
		set.RDate(time.Time{})
		set.RDate(time.Time{})
		if got := set.All(); len(got) != 1 || !got[0].IsZero() {
			t.Errorf("got %v, want one 0001-01-01T00:00:00Z", got)
		}
	})
	t.Run("rrule hourly", func(t *testing.T) {
		r, err := NewRRule(ROption{Freq: HOURLY, Count: 3, Dtstart: utcDate(0, 12, 31, 23, 0, 0)})
		if err != nil {
			t.Fatal(err)
		}
		want := []time.Time{utcDate(0, 12, 31, 23, 0, 0), utcDate(1, 1, 1, 0, 0, 0), utcDate(1, 1, 1, 1, 0, 0)}
		if got := r.All(); !timesEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
}

// year0Case is a rule shape for the reference comparison: the Gregorian
// calendar repeats exactly every 400 years (146097 days, a whole number of
// weeks), so a rule started in year 0 must give the occurrences of the same
// rule started in year 2000, moved back 2000 years. BYEASTER is excluded: the
// Easter computus does not repeat on that cycle (see TestYear0Easter).
type year0Case struct {
	name  string
	freqs []Frequency
	apply func(*ROption)
}

var (
	calendarFreqs = []Frequency{YEARLY, MONTHLY, WEEKLY, DAILY, HOURLY}
	allFreqs      = []Frequency{YEARLY, MONTHLY, WEEKLY, DAILY, HOURLY, MINUTELY, SECONDLY}
)

var year0Cases = []year0Case{
	{"plain", allFreqs, func(*ROption) {}},
	{"interval", allFreqs, func(o *ROption) { o.Interval = 3 }},
	{"time parts", []Frequency{YEARLY, MONTHLY, WEEKLY, DAILY, HOURLY, MINUTELY}, func(o *ROption) {
		o.Byhour = []int{0, 12}
		o.Byminute = []int{0, 30}
		o.Bysecond = []int{15}
	}},
	{"bymonth", calendarFreqs, func(o *ROption) { o.Bymonth = []int{2, 11} }},
	{"bymonthday", calendarFreqs, func(o *ROption) { o.Bymonthday = []int{1, 15, -1} }},
	{"leap day", []Frequency{YEARLY, MONTHLY, DAILY}, func(o *ROption) {
		o.Bymonth = []int{2}
		o.Bymonthday = []int{29}
	}},
	{"byyearday", []Frequency{YEARLY, HOURLY}, func(o *ROption) { o.Byyearday = []int{1, 60, -1} }},
	{"byweekno MO", []Frequency{YEARLY}, func(o *ROption) {
		o.Byweekno = []int{1, 9, 52, 53}
		o.Wkst = MO
	}},
	{"byweekno SU", []Frequency{YEARLY}, func(o *ROption) {
		o.Byweekno = []int{1, -1}
		o.Wkst = SU
	}},
	{"byday", calendarFreqs, func(o *ROption) { o.Byweekday = []Weekday{MO, FR} }},
	{"numbered byday", []Frequency{YEARLY, MONTHLY}, func(o *ROption) { o.Byweekday = []Weekday{MO.Nth(1), FR.Nth(-1)} }},
	{"bysetpos", []Frequency{YEARLY, MONTHLY, WEEKLY}, func(o *ROption) {
		o.Byweekday = []Weekday{MO, TU, WE, TH, FR}
		o.Bysetpos = []int{1, -1}
	}},
	{"until", allFreqs, func(o *ROption) { o.Until = o.Dtstart.AddDate(2, 6, 0) }},
}

var year0Starts = []time.Time{
	utcDate(0, 1, 1, 0, 0, 0),
	utcDate(0, 2, 29, 10, 30, 15),
	utcDate(0, 12, 31, 23, 0, 0),
}

func TestYear0MatchesYear2000(t *testing.T) {
	const limit = 64
	rows, emptyRefs := 0, 0
	defer func() {
		// Guard against a vacuous comparison: nearly every row must produce
		// occurrences.
		if rows == 0 || emptyRefs*10 > rows {
			t.Errorf("%d of %d rows have no occurrences", emptyRefs, rows)
		}
	}()
	for _, c := range year0Cases {
		for _, freq := range c.freqs {
			for _, start := range year0Starts {
				name := fmt.Sprintf("%s/%s/%s", c.name, freq, start.Format("01-02T15"))
				rows++
				t.Run(name, func(t *testing.T) {
					year0 := ROption{Freq: freq, Dtstart: start}
					c.apply(&year0)
					ref := year0
					ref.Dtstart = start.AddDate(2000, 0, 0)
					if !year0.Until.IsZero() {
						ref.Until = year0.Until.AddDate(2000, 0, 0)
					}
					got := firstN(t, year0, limit)
					refs := firstN(t, ref, limit)
					if len(refs) == 0 {
						// A shape that can never match (BYMONTH=2,11 from the 31st)
						// is empty from year 2000 too; it then only checks that
						// year 0 is equally empty.
						emptyRefs++
					} else if len(got) == 0 {
						t.Fatal("no occurrences from year 0")
					}
					want := make([]time.Time, len(refs))
					for i, r := range refs {
						want[i] = r.AddDate(-2000, 0, 0)
					}
					if !timesEqual(got, want) {
						t.Errorf("year 0: %v\nyear 2000 moved back: %v", got, want)
					}
				})
			}
		}
	}
}

func firstN(t *testing.T, o ROption, n int) []time.Time {
	t.Helper()
	r, err := NewRRule(o)
	if err != nil {
		t.Fatal(err)
	}
	var out []time.Time
	next := r.Iterator()
	for len(out) < n {
		v, ok := next()
		if !ok {
			break
		}
		out = append(out, v)
	}
	return out
}

// Gregorian Easter Sunday by the anonymous Gregorian (Meeus/Jones/Butcher)
// algorithm, computed by hand, not by the library. For these years
// b = c div 100 terms are 0, so d = e = f = g = 0 and i = c div 4 = 0:
//
//	h = (19a + 15) mod 30, l = (32 - h - k) mod 7, m = (a + 11h + 22l) div 451
//	month = (h + l - 7m + 114) div 31, day = (h + l - 7m + 114) mod 31 + 1
//
//	year 0: a=0 k=0 h=15 l=3 m=0 -> 132: 9 April
//	year 1: a=1 k=1 h=4  l=6 m=0 -> 124: 1 April
//	year 2: a=2 k=2 h=23 l=0 m=0 -> 137: 14 April
//
// Each is a Sunday: the same dates in 2000-2002 fall on Sundays.
func TestYear0Easter(t *testing.T) {
	r, err := NewRRule(ROption{Freq: YEARLY, Count: 3, Byeaster: []int{0}, Dtstart: utcDate(0, 1, 1, 0, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	want := year0Times(t, "0000-04-09", "0001-04-01", "0002-04-14")
	if got := r.All(); !timesEqual(got, want) {
		t.Errorf("BYEASTER=0: got %v, want %v", got, want)
	}
	r, err = NewRRule(ROption{Freq: YEARLY, Count: 3, Byeaster: []int{-2}, Dtstart: utcDate(0, 1, 1, 0, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	want = year0Times(t, "0000-04-07", "0001-03-30", "0002-04-12")
	if got := r.All(); !timesEqual(got, want) {
		t.Errorf("BYEASTER=-2: got %v, want %v", got, want)
	}
}

func TestYear0Horizon(t *testing.T) {
	// Without COUNT or UNTIL, a rule ends about 292 years after DTSTART (the
	// largest time.Duration). From year 0 that bound must match year 2000's.
	year0 := allOf(t, ROption{Freq: YEARLY, Dtstart: utcDate(0, 1, 1, 0, 0, 0)})
	ref := allOf(t, ROption{Freq: YEARLY, Dtstart: utcDate(2000, 1, 1, 0, 0, 0)})
	if len(year0) != 293 || len(ref) != 293 {
		t.Fatalf("occurrences: year 0 %d, year 2000 %d; want 293 each", len(year0), len(ref))
	}
	for i := range ref {
		if !year0[i].Equal(ref[i].AddDate(-2000, 0, 0)) {
			t.Fatalf("occurrence %d: %v, want %v", i, year0[i], ref[i].AddDate(-2000, 0, 0))
		}
	}
}

func allOf(t *testing.T, o ROption) []time.Time {
	t.Helper()
	r, err := NewRRule(o)
	if err != nil {
		t.Fatal(err)
	}
	return r.All()
}

// rIterator.emit is fed candidates in instant order. Public UTC iteration does
// not offer it the same instant twice, but DST-gap shifts can; this calls it
// directly with the zero instant twice, which must count once.
func TestEmitZeroInstantOnce(t *testing.T) {
	r, err := NewRRule(ROption{Freq: HOURLY, Count: 5, Dtstart: utcDate(0, 12, 31, 23, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	iterator := r.newIterator()
	var zero time.Time
	iterator.emit(zero)
	iterator.emit(zero)
	if iterator.total != 1 || iterator.remain.Len() != 1 || iterator.count != 4 {
		t.Errorf("zero instant emitted twice: total %d, remaining %d, count left %d", iterator.total, iterator.remain.Len(), iterator.count)
	}
}

// The year-2000 reference covers the range both rules share. A rule from year
// 0 can reach years that the same rule from year 2000 cannot, because both stop
// at year 9999 (MAXYEAR).
func TestYear0CalendarHorizon(t *testing.T) {
	for _, tt := range []struct {
		rule string
		want []time.Time
	}{
		{"DTSTART:00000101T000000Z\nRRULE:FREQ=YEARLY;INTERVAL=9000;UNTIL=99991231T235959Z",
			[]time.Time{utcDate(0, 1, 1, 0, 0, 0), utcDate(9000, 1, 1, 0, 0, 0)}},
		{"DTSTART:00001231T000000Z\nRRULE:FREQ=YEARLY;INTERVAL=9999;BYMONTH=12;BYMONTHDAY=31;UNTIL=99991231T235959Z",
			[]time.Time{utcDate(0, 12, 31, 0, 0, 0), utcDate(9999, 12, 31, 0, 0, 0)}},
		{"DTSTART:00000101T000000Z\nRRULE:FREQ=MONTHLY;INTERVAL=119987;UNTIL=99991231T235959Z",
			[]time.Time{utcDate(0, 1, 1, 0, 0, 0), utcDate(9998, 12, 1, 0, 0, 0)}},
	} {
		r, err := StrToRRule(tt.rule)
		if err != nil {
			t.Fatal(err)
		}
		if got := r.All(); !timesEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.rule, got, tt.want)
		}
	}
}
