package rrule

import (
	"reflect"
	"testing"
	"time"
)

func TestMixedOrdinalAndPlainByday(t *testing.T) {
	for _, tc := range []struct {
		name, start, rule string
		want              []string
	}{
		{"monthly", "20270427", "FREQ=MONTHLY;BYDAY=+2WE,FR,SU;COUNT=6",
			[]string{"20270430", "20270502", "20270507", "20270509", "20270512", "20270514"}},
		{"monthly missing ordinal", "20270201", "FREQ=MONTHLY;BYDAY=-5MO,TU;COUNT=4",
			[]string{"20270202", "20270209", "20270216", "20270223"}},
		{"yearly", "20271215", "FREQ=YEARLY;BYDAY=-2MO,TU;COUNT=3",
			[]string{"20271220", "20271221", "20271228"}},
		{"yearly within month", "20271201", "FREQ=YEARLY;BYMONTH=12;BYDAY=1WE,TU;COUNT=3",
			[]string{"20271201", "20271207", "20271214"}},
		{"overlap", "20271201", "FREQ=MONTHLY;BYDAY=1WE,WE;COUNT=3",
			[]string{"20271201", "20271208", "20271215"}},
		{"set position", "20271201", "FREQ=MONTHLY;BYDAY=1WE,TU;BYSETPOS=2;COUNT=2",
			[]string{"20271207", "20280105"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := StrToRRule("DTSTART:" + tc.start + "T063000Z\nRRULE:" + tc.rule)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, occurrence := range r.All() {
				got = append(got, occurrence.In(time.UTC).Format("20060102"))
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("occurrences = %v, want %v", got, tc.want)
			}
		})
	}
}
