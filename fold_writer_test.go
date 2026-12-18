package rrule

import (
	"testing"
	"time"
)

// An RDATE or EXDATE at the second of two repeated local times cannot be
// written as local digits: RFC 5545 section 3.3.5 reads them as the first.
// Set.String must keep the instant, and write every other time as before.
// DTSTART keeps its zone instead (docs/limitations.md).
func TestFoldWriterKeepsInstant(t *testing.T) {
	ber, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	second := time.Date(2026, 10, 25, 1, 30, 0, 0, time.UTC).In(ber) // 02:30 CET
	first := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC).In(ber)  // 02:30 CEST
	plain := time.Date(2026, 10, 24, 2, 30, 0, 0, ber)

	t.Run("set values", func(t *testing.T) {
		r, _ := NewRRule(ROption{Freq: DAILY, Count: 1, Dtstart: time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)})
		set := &Set{}
		set.RRule(r)
		set.RDate(second)
		set.RDate(first)
		set.ExDate(second)
		back, err := StrToRRuleSet(set.String())
		if err != nil {
			t.Fatal(err)
		}
		if got := back.GetRDate(); len(got) != 2 || !got[0].Equal(second) || !got[1].Equal(first) {
			t.Errorf("RDATE %v, want %v and %v; text %q", got, second, first, set.String())
		}
		if got := back.GetExDate(); len(got) != 1 || !got[0].Equal(second) {
			t.Errorf("EXDATE %v, want %v; text %q", got, second, set.String())
		}
	})

	t.Run("unchanged text", func(t *testing.T) {
		for _, c := range []struct {
			tm   time.Time
			want string
		}{
			{first, "DTSTART;TZID=Europe/Berlin:20261025T023000\nRRULE:FREQ=DAILY;COUNT=1"},
			{plain, "DTSTART;TZID=Europe/Berlin:20261024T023000\nRRULE:FREQ=DAILY;COUNT=1"},
		} {
			r, _ := NewRRule(ROption{Freq: DAILY, Count: 1, Dtstart: c.tm})
			if got := r.String(); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		}
	})

	t.Run("set text and occurrences", func(t *testing.T) {
		r, _ := NewRRule(ROption{Freq: DAILY, Count: 1, Dtstart: time.Date(2026, 10, 1, 9, 0, 0, 0, ber)})
		set := &Set{}
		set.RRule(r)
		set.RDate(first)
		set.RDate(plain)
		set.ExDate(plain)
		set.ExDate(time.Date(2027, 10, 31, 0, 30, 0, 0, time.UTC).In(ber)) // first 02:30
		set.RDate(second)
		set.ExDate(time.Date(2027, 10, 31, 1, 30, 0, 0, time.UTC).In(ber)) // second 02:30
		want := "DTSTART;TZID=Europe/Berlin:20261001T090000\nRRULE:FREQ=DAILY;COUNT=1\n" +
			"RDATE;TZID=Europe/Berlin:20261025T023000\nRDATE;TZID=Europe/Berlin:20261024T023000\n" +
			"RDATE:20261025T013000Z\nEXDATE;TZID=Europe/Berlin:20261024T023000\n" +
			"EXDATE;TZID=Europe/Berlin:20271031T023000\nEXDATE:20271031T013000Z"
		if got := set.String(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		back, err := StrToRRuleSet(set.String())
		if err != nil {
			t.Fatal(err)
		}
		a, b := set.All(), back.All()
		if len(a) != 3 || len(a) != len(b) {
			t.Fatalf("occurrences %v, then %v", a, b)
		}
		for i := range a {
			if !a[i].Equal(b[i]) {
				t.Fatalf("occurrences %v, then %v", a, b)
			}
		}
	})

	t.Run("DATE value with a TZID in a fold", func(t *testing.T) {
		// Go reads this DATE as the later of Amman's two midnights. Its
		// instant is kept; docs/limitations.md gives the DATE EXDATE limit.
		if _, err := time.LoadLocation("Asia/Amman"); err != nil {
			t.Skip(err)
		}
		s, err := StrToRRuleSet("DTSTART:20211027T220000Z\nRDATE;VALUE=DATE;TZID=Asia/Amman:20211029")
		if err != nil {
			t.Fatal(err)
		}
		back, err := StrToRRuleSet(s.String())
		if err != nil {
			t.Fatal(err)
		}
		a, b := s.All(), back.All()
		if len(a) != 1 || len(b) != 1 || !a[0].Equal(b[0]) {
			t.Errorf("occurrences %v, then %v; text %q", a, b, s.String())
		}
	})
}
