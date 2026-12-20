package rrule_test

import (
	"fmt"
	"time"

	"github.com/kentonium3/rrule-go"
)

// A VTIMEZONE stored apart from the rule text is compiled once and supplied
// through Parser.Resolver.
func ExampleParseVTimezone() {
	vtz := `BEGIN:VTIMEZONE
TZID:Eastern Standard Time
BEGIN:STANDARD
DTSTART:16010101T020000
TZOFFSETFROM:-0400
TZOFFSETTO:-0500
RRULE:FREQ=YEARLY;BYDAY=1SU;BYMONTH=11
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:16010101T020000
TZOFFSETFROM:-0500
TZOFFSETTO:-0400
RRULE:FREQ=YEARLY;BYDAY=2SU;BYMONTH=3
END:DAYLIGHT
END:VTIMEZONE`
	loc, err := rrule.ParseVTimezone(vtz)
	if err != nil {
		fmt.Println(err)
		return
	}
	p := rrule.Parser{Resolver: rrule.TZIDResolverFunc(func(name string) (*time.Location, error) {
		if name == loc.String() {
			return loc, nil
		}
		return nil, fmt.Errorf("unknown zone %q", name)
	})}
	set, err := p.RRuleSet("DTSTART;TZID=Eastern Standard Time:20250308T090000\nRRULE:FREQ=DAILY;COUNT=3")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, t := range set.All() {
		fmt.Println(t.Format(time.RFC3339), t.UTC().Format(time.RFC3339))
	}
	// Output:
	// 2025-03-08T09:00:00-05:00 2025-03-08T14:00:00Z
	// 2025-03-09T09:00:00-04:00 2025-03-09T13:00:00Z
	// 2025-03-10T09:00:00-04:00 2025-03-10T13:00:00Z
}
