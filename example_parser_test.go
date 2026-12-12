// 2017-2022, Teambition. All rights reserved.

package rrule_test

import (
	"errors"
	"fmt"
	"time"

	"github.com/kentonium3/rrule-go"
)

func ExampleParser() {
	// RFC 5545 forbids BYMONTHDAY with FREQ=WEEKLY; v1.10.0 accepted it.
	stored := "DTSTART:20270101T000000Z\nRRULE:FREQ=WEEKLY;BYMONTHDAY=5;COUNT=2"

	_, err := rrule.StrToRRule(stored)
	fmt.Println(err)
	fmt.Println(errors.Is(err, rrule.ErrNonConformingRule))

	// Load the stored rule as v1.10.0 did, and flag it for migration.
	if errors.Is(err, rrule.ErrNonConformingRule) {
		r, err := rrule.Parser{Lenient: true}.RRule(stored)
		if err != nil {
			fmt.Println("lenient:", err)
			return
		}
		printTimeSlice(r.All())
	}
	// Output:
	// BYMONTHDAY=5 cannot be used with FREQ=WEEKLY; choose another frequency, or use BYDAY to pick weekdays (RFC 5545 section 3.3.10)
	// true
	// 2027-01-05 00:00:00 +0000 UTC
	// 2027-02-05 00:00:00 +0000 UTC
}

// A Resolver maps TZID values Go cannot load, such as the Windows zone names
// Outlook and Exchange send. The set prints the name as read, so the text
// parses back with the same Parser.
func ExampleParser_resolver() {
	windows := map[string]string{"Eastern Standard Time": "America/New_York"}
	p := rrule.Parser{Resolver: rrule.TZIDResolverFunc(func(name string) (*time.Location, error) {
		if iana, ok := windows[name]; ok {
			return time.LoadLocation(iana)
		}
		return nil, fmt.Errorf("unknown Windows zone %q", name)
	})}
	set, err := p.RRuleSet("DTSTART;TZID=Eastern Standard Time:20260101T090000\nRRULE:FREQ=DAILY;COUNT=2")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(set.String())
	for _, t := range set.All() {
		fmt.Println(t.Format(time.RFC3339), t.Location())
	}
	_, err = p.RRuleSet("DTSTART;TZID=Nowhere Time:20260101T090000\nRRULE:FREQ=DAILY;COUNT=2")
	fmt.Println(err)
	// Output:
	// DTSTART;TZID=Eastern Standard Time:20260101T090000
	// RRULE:FREQ=DAILY;COUNT=2
	// 2026-01-01T09:00:00-05:00 America/New_York
	// 2026-01-02T09:00:00-05:00 America/New_York
	// DTSTART: TZID "Nowhere Time": unknown time zone Nowhere Time; resolver: unknown Windows zone "Nowhere Time"
}
