package rrule

import (
	"strings"
	"testing"
)

// zonedDatesBenchCases are sets with zoned and floating RDATE and EXDATE
// date-times, away from daylight-saving transitions and inside a gap or fold.
// They time the resolution of such values (kentonium3/rrule-go#58), which
// follows RFC 5545 section 3.3.5 since v1.14.0. Every case parses in v1.13.0,
// so the file can be copied into an older tree for a benchstat comparison.
var zonedDatesBenchCases = []struct{ name, text string }{
	{"away", strings.Join([]string{
		"DTSTART;TZID=America/New_York:20260101T090000",
		"RRULE:FREQ=DAILY;COUNT=30",
		"RDATE;TZID=Europe/Berlin:20260610T090000,20260611T090000",
		"RDATE:20260612T090000,20260613T090000",
		"EXDATE;TZID=Australia/Lord_Howe:20260105T010000",
		"EXDATE:20260103T090000,20260104T090000",
	}, "\n")},
	{"transition", strings.Join([]string{
		"DTSTART;TZID=America/New_York:20260101T090000",
		"RRULE:FREQ=DAILY;COUNT=30",
		"RDATE;TZID=Europe/Berlin:20261025T023000,20260329T023000",
		"RDATE:20260308T023000,20261101T013000",
		"EXDATE;TZID=Australia/Lord_Howe:20260405T014500,20261004T021500",
		"EXDATE:20260308T023000,20261101T013000",
	}, "\n")},
}

// BenchmarkParseZonedDates times parsing those sets in each mode.
func BenchmarkParseZonedDates(b *testing.B) {
	for _, c := range zonedDatesBenchCases {
		for _, p := range []struct {
			name   string
			parser Parser
		}{{"default", Parser{}}, {"lenient", Parser{Lenient: true}}} {
			text, parser := c.text, p.parser
			b.Run(c.name+"/"+p.name, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, err := parser.RRuleSet(text); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
