package rrule

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The benchmarks compare Clone with what a caller does without it:
// building a rule again from its options, and for a set, that plus copying
// its lists.

// benchFullRule fills every option slice: the parsed fixture (its
// DTSTART and UNTIL parse records kept) plus BYEASTER, which no single
// matching rule combines with the other lists.
func benchFullRule(b *testing.B) *RRule {
	b.Helper()
	parsed, err := StrToRRule(cloneFullText)
	if err != nil {
		b.Fatal(err)
	}
	opt := copyOptionsForTest(parsed.OrigOptions)
	opt.Byeaster = []int{0, 1}
	r, err := NewRRule(opt)
	if err != nil {
		b.Fatal(err)
	}
	v := reflect.ValueOf(r.OrigOptions)
	for _, f := range cloneSliceWrites {
		if v.FieldByName(f.field).Len() == 0 {
			b.Fatalf("benchmark rule leaves %s empty", f.field)
		}
	}
	return r
}

func benchSet(b *testing.B) *Set {
	b.Helper()
	lines := []string{"DTSTART;TZID=America/New_York:20270104T090000",
		"RRULE:FREQ=WEEKLY;COUNT=40;BYDAY=MO,WE,FR;BYHOUR=9,14"}
	for i := 0; i < 20; i++ {
		lines = append(lines, fmt.Sprintf("RDATE;TZID=America/New_York:202702%02dT120000", i+1))
		lines = append(lines, fmt.Sprintf("EXDATE;TZID=America/New_York:202701%02dT090000", i+4))
	}
	s, err := StrToRRuleSet(strings.Join(lines, "\n"))
	if err != nil {
		b.Fatal(err)
	}
	return s
}

var benchSinkRule *RRule
var benchSinkSet *Set

func BenchmarkClone(b *testing.B) {
	r := benchFullRule(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkRule = r.Clone()
	}
}

func BenchmarkNewRRuleFromOptions(b *testing.B) {
	r := benchFullRule(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c, err := NewRRule(r.OrigOptions)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkRule = c
	}
}

func BenchmarkSetClone(b *testing.B) {
	s := benchSet(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkSet = s.Clone()
	}
}

// BenchmarkSetCloneBaseline rebuilds the RRULE from its options and copies
// the set's four lists by hand, as a caller could before Clone.
func BenchmarkSetCloneBaseline(b *testing.B) {
	s := benchSet(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r, err := NewRRule(s.rrule.OrigOptions)
		if err != nil {
			b.Fatal(err)
		}
		c := &Set{dtstart: s.dtstart, parsedStart: s.parsedStart, rrule: r}
		c.rdate = append([]time.Time(nil), s.rdate...)
		c.exdate = append([]time.Time(nil), s.exdate...)
		c.rdateParsed = append([]*parsedTime(nil), s.rdateParsed...)
		c.exdateParsed = append([]*parsedTime(nil), s.exdateParsed...)
		benchSinkSet = c
	}
}
