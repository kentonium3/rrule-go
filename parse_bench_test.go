// 2017-2022, Teambition. All rights reserved.

package rrule

import (
	"strings"
	"testing"
)

// parseBenchCases are representative texts: a simple rule, a rule with many
// BY parts, a DTSTART+RRULE pair and a five-line set. Each is valid in v1.10.0
// and conforms to RFC 5545, so every mode parses it. The cases marked
// candidate-only use content-line forms added in v1.12.0.
var parseBenchCases = []struct {
	name, text string
	set        bool
}{
	{"simple", "FREQ=DAILY;COUNT=10", false},
	{"many-by", "FREQ=YEARLY;INTERVAL=2;COUNT=10;WKST=SU;BYMONTH=1,3,5,7;BYMONTHDAY=1,15,-1;BYDAY=MO,TU,WE;BYHOUR=9,17;BYMINUTE=0,30;BYSECOND=0;BYSETPOS=1,-1", false},
	{"dtstart-rrule", "DTSTART;TZID=America/New_York:20270101T090000\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;UNTIL=20271231T140000Z", false},
	{"set-5-lines", strings.Join([]string{
		"DTSTART:20270101T090000Z",
		"RRULE:FREQ=DAILY;COUNT=30;BYHOUR=9,17",
		"RDATE:20270301T090000Z",
		"EXDATE:20270103T090000Z",
		"EXRULE:FREQ=WEEKLY;UNTIL=20270601T090000Z",
	}, "\n"), true},
	// Content-line forms v1.11.1 rejects (v1.12.0): they take the reader's
	// slow path, so they are timed in the candidate only.
	{"crlf-set", "DTSTART:20270101T090000Z\r\nRRULE:FREQ=DAILY;COUNT=30;BYHOUR=9,17\r\nEXDATE:20270103T090000Z", true},             // candidate-only
	{"folded-set", "DTSTART:20270101T090000Z\r\nRRULE:FREQ=DAILY;COUNT=30;\r\n BYHOUR=9,17\r\nEXDATE:20270103T09\r\n 0000Z", true}, // candidate-only
	{"lower-rule", "freq=weekly;byday=mo,we,fr;count=10", false},                                                                   // candidate-only
	{"quoted-tzid", "DTSTART;TZID=\"America/New_York\":20270101T090000\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;COUNT=10", false},         // candidate-only
}

// BenchmarkParse times parsing in each mode: "default" uses the StrTo
// functions and "lenient" uses Parser{Lenient: true}, which v1.11.0 added. To
// run this file in an older tree, remove the lines marked candidate-only (the
// input cases added in v1.12.0) and, for v1.10.0, the lenient mode (see
// docs/repro/09-parser-conformance and docs/repro/12-calendar-text-interop
// in the kentonium3/rrule-go-dev development repository).
func BenchmarkParse(b *testing.B) {
	type mode struct {
		name string
		rule func(string) error
		set  func(string) error
	}
	modes := []mode{
		{"default",
			func(s string) error { _, err := StrToRRule(s); return err },
			func(s string) error { _, err := StrToRRuleSet(s); return err }},
		{"lenient",
			func(s string) error { _, err := Parser{Lenient: true}.RRule(s); return err },
			func(s string) error { _, err := Parser{Lenient: true}.RRuleSet(s); return err }},
	}
	for _, c := range parseBenchCases {
		for _, m := range modes {
			parse := m.rule
			if c.set {
				parse = m.set
			}
			text := c.text
			b.Run(c.name+"/"+m.name, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if err := parse(text); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
