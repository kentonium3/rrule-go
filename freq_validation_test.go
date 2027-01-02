package rrule

import (
	"math"
	"strings"
	"testing"
	"time"
)

// An out-of-range Freq used to be accepted and left iteration unable to end
// (https://github.com/kentonium3/rrule-go/issues/74). These tests never
// iterate the rule, so a regression fails instead of hanging.
func TestNewRRuleRejectsInvalidFreq(t *testing.T) {
	dt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []ROption{
		{Freq: -1, Count: 3, Dtstart: dt},
		{Freq: 7, Count: 3, Dtstart: dt},
		{Freq: 9, Count: 3, Dtstart: dt},
		{Freq: Frequency(math.MaxInt32), Count: 3, Dtstart: dt},
		// Terminated before the fix (one occurrence); rejected now as well.
		{Freq: -1, Count: 1, Dtstart: dt},
	}
	for _, opt := range cases {
		if _, err := NewRRule(opt); err == nil || !strings.Contains(err.Error(), "freq") {
			t.Errorf("NewRRule(Freq %d): err = %v, want an error mentioning freq", int(opt.Freq), err)
		}
	}
	for f := YEARLY; f <= SECONDLY; f++ {
		if _, err := NewRRule(ROption{Freq: f, Count: 1, Dtstart: dt}); err != nil {
			t.Errorf("NewRRule(%v): unexpected error %v", f, err)
		}
	}
}

func TestFrequencyStringOutOfRange(t *testing.T) {
	want := []string{"YEARLY", "MONTHLY", "WEEKLY", "DAILY", "HOURLY", "MINUTELY", "SECONDLY"}
	for i, w := range want {
		if got := Frequency(i).String(); got != w {
			t.Errorf("Frequency(%d).String() = %q, want %q", i, got, w)
		}
	}
	for f, w := range map[Frequency]string{9: "Frequency(9)", -1: "Frequency(-1)", 7: "Frequency(7)"} {
		if got := f.String(); got != w {
			t.Errorf("Frequency(%d).String() = %q, want %q", int(f), got, w)
		}
	}
	if got := (&ROption{Freq: 9}).RRuleString(); got != "FREQ=Frequency(9)" {
		t.Errorf("RRuleString() = %q, want %q", got, "FREQ=Frequency(9)")
	}
}
