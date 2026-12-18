//go:build go1.18
// +build go1.18

package rrule

import (
	"strings"
	"testing"
)

// periodFuzzContexts are the DTSTART and RDATE TZID choices FuzzParsePeriod
// builds a set from: UTC, a TZID on the RDATE, and a floating RDATE that
// inherits a zoned or floating DTSTART. Every set is read with the default
// location UTC, so the fixed-zone exception to the round trip
// never applies here.
var periodFuzzContexts = []struct{ dtstart, tzid string }{
	{"DTSTART:20260101T090000Z", ""},
	{"DTSTART:20260101T090000Z", "Europe/Berlin"},
	{"DTSTART;TZID=America/New_York:20260101T090000", ""},
	{"DTSTART:20260101T090000Z", "America/New_York"},
	{"DTSTART:20260101T090000Z", "Australia/Lord_Howe"},
	{"DTSTART:20260101T090000", ""},
}

func periodFuzzText(start, end string, ctx uint8) string {
	c := periodFuzzContexts[int(ctx)%len(periodFuzzContexts)]
	params := ""
	if c.tzid != "" {
		params = ";TZID=" + c.tzid
	}
	return c.dtstart + "\nRRULE:FREQ=DAILY;COUNT=3\nRDATE" + params + ";VALUE=PERIOD:" + start + "/" + end
}

// FuzzParsePeriod checks RDATE values of type PERIOD (kentonium3/rrule-go#56)
// built from a fuzzed start, a fuzzed end or duration, and a context choice:
//   - no input panics;
//   - default and Lenient parsing agree, as PERIOD parsing is the same in
//     both modes;
//   - an accepted set's String() parses back to the same occurrences, the
//     same period start and end instants or duration texts, and the same text.
//
// Seeds are the accepted and rejected values of period_test.go. Run with
//
//	go test -run=^$ -fuzz=FuzzParsePeriod -fuzztime=60s
func FuzzParsePeriod(f *testing.F) {
	// The fixtures of TestPeriodAccepted: each RDATE PERIOD line, split at
	// its first slash, in the context with the same TZID.
	for _, fx := range periodFixtures {
		for _, line := range strings.Split(fx.text, "\n") {
			upper := strings.ToUpper(line)
			if !strings.HasPrefix(upper, "RDATE") || !strings.Contains(upper, "VALUE=PERIOD") {
				continue
			}
			value := line[strings.LastIndex(line, ":")+1:]
			slash := strings.Index(value, "/")
			if slash < 0 {
				continue
			}
			ctx := uint8(0)
			for i, c := range periodFuzzContexts {
				if c.tzid != "" && strings.Contains(line, c.tzid) {
					ctx = uint8(i)
				}
			}
			f.Add(value[:slash], value[slash+1:], ctx)
		}
	}

	const start = "20260110T090000Z"
	// TestPeriodDurations, accepted and rejected. PT0H1S is rejected: the
	// RFC 5545 section 3.3.6 grammar cannot produce it.
	for _, d := range []string{
		"PT1H", "+PT1H", "pt1h", "P1D", "P2W", "P1DT2H", "PT1H30M", "PT1H30M15S",
		"PT0H1M", "PT01H", "PT30M", "PT45S", "P0DT0H0M1S", "PT" + strings.Repeat("9", 40) + "S",
		"P0D", "PT0S", "P0W", "PT0H0M0S", "-PT1H", "-P0D", "PT", "P", "+P", "P1H",
		"P1W2D", "P1DT", "PT1H2H", "PT1M1H", "PT0H1S", "P1.5D", "PDT1H", "P1D1D",
		"P1Y", "++PT1H", "PT1 H", "PT1H,", "",
	} {
		f.Add(start, d, uint8(0))
	}

	// TestPeriodRejected, as start and end parts.
	for _, c := range []struct {
		start, end string
		ctx        uint8
	}{
		{"", "PT1H", 0},
		{start, "", 0},
		{start, "PT1H/PT2H", 0},
		{start, "PT1H,20260111T090000Z", 0},
		{"20260110", "PT1H", 0},
		{start, "20260111", 0},
		{"20261310T090000Z", "PT1H", 0},
		{start, "20260110T250000Z", 0},
		{start, "PT1:00H", 0},
		{"20260110T09:00:00Z", "PT1H", 0},
		{start + " ", "PT1H", 0},
		{start, " 20260110T100000Z", 0},
		{start, start, 0},
		{"20260110T100000Z", "20260110T090000Z", 0},
		{"20261025T013000Z", "20261025T023000", 1},  // Berlin fold, reversed
		{"20260308T023000", "20260308T031500", 3},   // New York gap, reversed
		{"20261025T023000", "20261025T010000Z", 1},  // Berlin fold, valid
		{"20260308T013000", "20260308T023000", 3},   // New York gap, valid
		{"20260405T014500", "PT30M", 4},             // Lord Howe fold
		{"00000101T000000Z", "00010101T000000Z", 0}, // end at Go's zero time
		{"20260110T090000", "20260110T113000", 2},   // floating, zoned DTSTART
		{"20260110T090000", "20260110T100000Z", 5},  // floating DTSTART, UTC end
		{"20260110T090000Z", "20260110T110000", 1},  // UTC start, Berlin end
	} {
		f.Add(c.start, c.end, c.ctx)
	}

	f.Fuzz(func(t *testing.T, start, end string, ctx uint8) {
		// Keep the fuzzed parts inside the one RDATE line.
		if len(start)+len(end) > 256 || strings.ContainsAny(start+end, "\r\n") {
			return
		}
		text := periodFuzzText(start, end, ctx)
		var results [2]string
		for i, p := range []Parser{{}, {Lenient: true}} {
			s, err := p.RRuleSet(text)
			if err != nil {
				results[i] = "error"
				continue
			}
			out := s.String()
			results[i] = out
			again, err := p.RRuleSet(out)
			if err != nil {
				t.Fatalf("lenient=%v: reparse of %q (from %q): %v", p.Lenient, out, text, err)
			}
			if got := again.String(); got != out {
				t.Fatalf("lenient=%v: String changed on reparse of %q: %q", p.Lenient, out, got)
			}
			if !sameInstants(again.All(), s.All()) {
				t.Fatalf("lenient=%v: occurrences changed on reparse of %q (from %q): %v then %v",
					p.Lenient, out, text, s.All(), again.All())
			}
			if !samePeriods(again, s) {
				t.Fatalf("lenient=%v: period instants changed on reparse of %q (from %q)", p.Lenient, out, text)
			}
		}
		if results[0] != results[1] {
			t.Fatalf("modes differ for %q:\n default %q\n lenient %q", text, results[0], results[1])
		}
	})
}
