package rrule

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

// TestMixedBydaySweep checks MONTHLY and YEARLY;BYMONTH rules that mix one
// numbered and one plain weekday in BYDAY (#48) across every month of
// 2024-2031, against a direct calendar computation. It includes months where
// the numbered weekday does not exist (a fifth or minus-fifth one).
func TestMixedBydaySweep(t *testing.T) {
	days := []Weekday{MO, TU, WE, TH, FR, SA, SU}
	goDay := func(w Weekday) time.Weekday { return time.Weekday((w.Day() + 1) % 7) }
	start := time.Date(2024, 1, 1, 6, 30, 0, 0, time.UTC)
	until := time.Date(2031, 12, 31, 23, 59, 59, 0, time.UTC)
	for _, n := range []int{1, 2, 4, 5, -1, -4, -5} {
		for _, ord := range days {
			plain := days[(ord.Day()+2)%7]
			var want []time.Time
			for m := start; m.Before(until); m = m.AddDate(0, 1, 0) {
				var ords []time.Time
				for d := m; d.Month() == m.Month(); d = d.AddDate(0, 0, 1) {
					if d.Weekday() == goDay(ord) {
						ords = append(ords, d)
					}
				}
				var nth time.Time
				if n > 0 && n <= len(ords) {
					nth = ords[n-1]
				} else if n < 0 && -n <= len(ords) {
					nth = ords[len(ords)+n]
				}
				for d := m; d.Month() == m.Month(); d = d.AddDate(0, 0, 1) {
					if d.Weekday() == goDay(plain) || d.Equal(nth) {
						want = append(want, d)
					}
				}
			}
			for _, freq := range []string{"MONTHLY", "YEARLY;BYMONTH=1,2,3,4,5,6,7,8,9,10,11,12"} {
				rule := fmt.Sprintf("DTSTART:20240101T063000Z\nRRULE:FREQ=%s;BYDAY=%d%s,%s;UNTIL=20311231T235959Z", freq, n, ord, plain)
				r, err := StrToRRule(rule)
				if err != nil {
					t.Fatal(err)
				}
				if got := r.All(); !reflect.DeepEqual(got, want) {
					t.Errorf("%s: %d occurrences, want %d", rule, len(got), len(want))
				}
			}
		}
	}
}
