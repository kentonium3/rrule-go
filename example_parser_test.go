// 2017-2022, Teambition. All rights reserved.

package rrule_test

import (
	"errors"
	"fmt"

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
