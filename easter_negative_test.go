package rrule

import (
	"fmt"
	"math"
	"testing"
	"time"
)

// Negative-year BYEASTER (kentonium3/rrule-go#61). The oracle evaluates the
// same anonymous Gregorian algorithm with floor division, which is defined for
// every year and is invariant under the formula's 5,700,000-year period. The
// fix instead maps a negative year into that period and uses Go's truncating
// arithmetic, so the two are independent paths to the same date.

func easterFloorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func easterFloorMod(a, b int64) int64 { return a - b*easterFloorDiv(a, b) }

func easterOracle(year int) time.Time {
	y := int64(year)
	g := easterFloorMod(y, 19)
	c := easterFloorDiv(y, 100)
	h := easterFloorMod(c-easterFloorDiv(c, 4)-easterFloorDiv(8*c+13, 25)+19*g+15, 30)
	i := h - (h/28)*(1-(h/28)*(29/(h+1))*((21-g)/11))
	j := easterFloorMod(y+easterFloorDiv(y, 4)+i+2-c+easterFloorDiv(c, 4), 7)
	p := i - j
	d := 1 + easterFloorMod(p+27+easterFloorDiv(p+6, 40), 31)
	m := 3 + easterFloorDiv(p+26, 30)
	return time.Date(year, time.Month(m), int(d), 0, 0, 0, 0, time.UTC)
}

func TestEasterNegativeIssueExample(t *testing.T) {
	r, err := NewRRule(ROption{Freq: YEARLY, Count: 2, Byeaster: []int{0},
		Dtstart: time.Date(-99, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	got := r.All()
	want := []time.Time{easterOracle(-99), easterOracle(-98)}
	if len(got) != 2 || !got[0].Equal(want[0]) || !got[1].Equal(want[1]) {
		t.Fatalf("All() = %v, want %v", got, want)
	}
}

// yearlyEasterOracle lists the YEARLY BYEASTER occurrences from DTSTART to
// UNTIL: for each year, Easter plus each offset, kept only inside that year.
func yearlyEasterOracle(start, until time.Time, offsets []int) []time.Time {
	var out []time.Time
	for y := start.Year(); y <= until.Year(); y++ {
		e := easterOracle(y)
		seen := map[int64]bool{}
		var year []time.Time
		for _, off := range offsets {
			d := e.AddDate(0, 0, off)
			if d.Year() != y || d.Before(start) || d.After(until) || seen[d.Unix()] {
				continue
			}
			seen[d.Unix()] = true
			year = append(year, d)
		}
		for i := 1; i < len(year); i++ {
			for k := i; k > 0 && year[k].Before(year[k-1]); k-- {
				year[k], year[k-1] = year[k-1], year[k]
			}
		}
		out = append(out, year...)
	}
	return out
}

var easterNegativeOffsets = [][]int{{0}, {-1, 1}, {0, 0}, {-60, 60}, {-1, 258}}

func TestEasterNegativeYearlyMatrix(t *testing.T) {
	until := time.Date(1, 12, 31, 0, 0, 0, 0, time.UTC)
	for _, offsets := range easterNegativeOffsets {
		for year := -1000; year <= -1; year++ {
			start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
			r, err := NewRRule(ROption{Freq: YEARLY, Byeaster: offsets, Dtstart: start, Until: until})
			if err != nil {
				t.Fatal(err)
			}
			got := r.All()
			want := yearlyEasterOracle(start, until, offsets)
			if !sameTimes(got, want) {
				t.Fatalf("BYEASTER=%v from %d: got %d values, want %d\n got %v\nwant %v",
					offsets, year, len(got), len(want), got, want)
			}
			if len(offsets) == 1 && offsets[0] == 0 {
				for _, v := range got {
					if v.Weekday() != time.Sunday {
						t.Fatalf("BYEASTER=0 from %d: %v is a %v", year, v, v.Weekday())
					}
				}
			}
		}
	}
}

func TestEasterNegativeOtherFrequencies(t *testing.T) {
	until := time.Date(1, 12, 31, 0, 0, 0, 0, time.UTC)
	for _, offsets := range easterNegativeOffsets {
		for _, year := range []int{-400, -100, -4, -1} {
			start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
			want := yearlyEasterOracle(start, until, offsets)
			for _, freq := range []Frequency{MONTHLY, WEEKLY, DAILY} {
				r, err := NewRRule(ROption{Freq: freq, Byeaster: offsets, Dtstart: start, Until: until})
				if err != nil {
					t.Fatal(err)
				}
				got := r.All()
				if freq == WEEKLY {
					// A week that crosses a year boundary may add spill days
					// from the previous year's mask; only exact spill days
					// are dropped.
					got = withoutSpill(got, want, offsets)
				}
				if !sameTimes(got, want) {
					t.Fatalf("%v BYEASTER=%v from %d:\n got %v\nwant %v", freq, offsets, year, got, want)
				}
			}
		}
	}
	start := time.Date(-4, 3, 1, 0, 0, 0, 0, time.UTC)
	r, err := NewRRule(ROption{Freq: HOURLY, Byeaster: []int{0}, Dtstart: start,
		Until: time.Date(-4, 5, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.All(); len(got) != 24 || !got[0].Equal(easterOracle(-4)) {
		t.Fatalf("HOURLY BYEASTER=0 in -4: %d values starting %v, want 24 from %v", len(got), got, easterOracle(-4))
	}
}

// withoutSpill drops only values that are exact spill days: the previous
// year's Easter plus one of the rule's offsets, landing in the value's own
// year. Any other unexpected value is kept, so it still fails the comparison.
func withoutSpill(got, want []time.Time, offsets []int) []time.Time {
	in := map[int64]bool{}
	for _, w := range want {
		in[w.Unix()] = true
	}
	var out []time.Time
	for _, g := range got {
		if !in[g.Unix()] && isEasterSpill(g, offsets) {
			continue
		}
		out = append(out, g)
	}
	return out
}

func isEasterSpill(t time.Time, offsets []int) bool {
	prev := easterOracle(t.Year() - 1)
	for _, off := range offsets {
		if d := prev.AddDate(0, 0, off); d.Year() == t.Year() && d.Equal(t) {
			return true
		}
	}
	return false
}

func TestEasterHelperBoundaries(t *testing.T) {
	for _, year := range []int{-5700001, -5700000, -5699999, -400, -100, -4, -1, math.MinInt32} {
		t.Run(fmt.Sprint(year), func(t *testing.T) {
			got := easter(year)
			want := easterOracle(year)
			if !got.Equal(want) {
				t.Fatalf("easter(%d) = %v, want %v", year, got, want)
			}
			if got.Year() != year || got.Weekday() != time.Sunday {
				t.Fatalf("easter(%d) = %v (%v), want a Sunday in year %d", year, got, got.Weekday(), year)
			}
		})
	}
	// Years 0 and above keep the existing path: the oracle agrees there too.
	for year := 0; year <= 9999; year++ {
		if got, want := easter(year), easterOracle(year); !got.Equal(want) {
			t.Fatalf("easter(%d) = %v, want %v", year, got, want)
		}
	}
}
