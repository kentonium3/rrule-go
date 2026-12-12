package rrule

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// Tests for Parser.Resolver.

var windowsZones = map[string]string{
	"Eastern Standard Time": "America/New_York",
	"Custom:East":           "America/New_York",
	"A;B":                   "Europe/Paris",
	"x,y":                   "Asia/Tokyo",
}

// mapResolver resolves the names in windowsZones. It only reads the map, so
// it is safe for concurrent use.
var mapResolver = TZIDResolverFunc(func(name string) (*time.Location, error) {
	zone, ok := windowsZones[name]
	if !ok {
		return nil, errors.New("not a known zone")
	}
	return time.LoadLocation(zone)
})

// mapParsers are the two modes with the map resolver. TZIDResolverFunc is not
// comparable, so the Parsers are kept in a slice, never compared.
var mapParsers = []Parser{{Resolver: mapResolver}, {Lenient: true, Resolver: mapResolver}}

func resolverOccurrences(t *testing.T, s *Set) string {
	t.Helper()
	var out []string
	next := s.Iterator()
	for i := 0; i < 6; i++ {
		v, ok := next()
		if !ok {
			break
		}
		out = append(out, v.Format(time.RFC3339))
	}
	return strings.Join(out, ",")
}

const resolverSet = "DTSTART;TZID=%s:20260310T090000\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;TZID=%s:20260311T090000\nRDATE;TZID=%s:20260320T090000"

func resolverText(zone string) string {
	return strings.Replace(resolverSet, "%s", zone, -1)
}

func TestResolverStory2(t *testing.T) {
	want := ""
	{
		s, err := Parser{}.RRuleSet(resolverText("America/New_York"))
		if err != nil {
			t.Fatal(err)
		}
		want = resolverOccurrences(t, s)
	}
	for _, p := range mapParsers {
		// Scenario 1.
		s, err := p.RRuleSet(resolverText("Eastern Standard Time"))
		if err != nil {
			t.Fatalf("lenient=%v resolved: %v", p.Lenient, err)
		}
		if got := resolverOccurrences(t, s); got != want {
			t.Errorf("lenient=%v resolved: %s, want %s", p.Lenient, got, want)
		}
		// Scenario 4: print, reparse with the same resolver.
		text := s.String()
		if !strings.HasPrefix(text, "DTSTART;TZID=Eastern Standard Time:20260310T090000\n") {
			t.Errorf("lenient=%v String: %q", p.Lenient, text)
		}
		again, err := p.RRuleSet(text)
		if err != nil {
			t.Fatalf("lenient=%v reparse: %v", p.Lenient, err)
		}
		if got := resolverOccurrences(t, again); got != want {
			t.Errorf("lenient=%v reparse: %s, want %s", p.Lenient, got, want)
		}
		if again.String() != text {
			t.Errorf("lenient=%v reprint:\n got %q\nwant %q", p.Lenient, again.String(), text)
		}
		// Scenario 3: a failing resolver names the TZID.
		_, err = p.RRuleSet(resolverText("Nowhere Standard Time"))
		wantErr := `DTSTART: TZID "Nowhere Standard Time": unknown time zone Nowhere Standard Time; resolver: not a known zone`
		if errText(err) != wantErr {
			t.Errorf("lenient=%v failing resolver:\n got %v\nwant %s", p.Lenient, err, wantErr)
		}
	}
	// Scenario 2: no resolver gives v1.11.1's error, byte for byte.
	for _, p := range []Parser{{}, {Lenient: true}} {
		_, err := p.RRuleSet(resolverText("Eastern Standard Time"))
		if errText(err) != noResolverErr {
			t.Errorf("lenient=%v no resolver:\n got %v\nwant %s", p.Lenient, err, noResolverErr)
		}
	}
}

// noResolverErr is v1.11.1's text, captured from the unfixed tree.
const noResolverErr = "DTSTART: unknown time zone Eastern Standard Time"

func TestResolverNilLocation(t *testing.T) {
	p := Parser{Resolver: TZIDResolverFunc(func(string) (*time.Location, error) { return nil, nil })}
	_, err := p.RRuleSet(resolverText("Eastern Standard Time"))
	if want := `DTSTART: TZID "Eastern Standard Time": resolver returned no location`; errText(err) != want {
		t.Errorf("nil location:\n got %v\nwant %s", err, want)
	}
}

func TestResolverNotCalledForLoadableNames(t *testing.T) {
	p := Parser{Resolver: TZIDResolverFunc(func(name string) (*time.Location, error) {
		t.Errorf("resolver called for %q", name)
		return nil, errors.New("unexpected")
	})}
	for _, zone := range []string{"America/New_York", "UTC", `"America/New_York"`, `"Europe/Paris"`} {
		if _, err := p.RRuleSet(resolverText(zone)); err != nil {
			t.Errorf("%s: %v", zone, err)
		}
	}
}

func TestResolverSpecialNames(t *testing.T) {
	for _, name := range []string{"Custom:East", "A;B", "x,y"} {
		quoted := `"` + name + `"`
		for _, p := range mapParsers {
			s, err := p.RRuleSet("DTSTART;TZID=" + quoted + ":20260310T090000\nRRULE:FREQ=DAILY;COUNT=2")
			if err != nil {
				t.Fatalf("lenient=%v %s: %v", p.Lenient, name, err)
			}
			text := s.String()
			if !strings.HasPrefix(text, "DTSTART;TZID="+quoted+":20260310T090000\n") {
				t.Errorf("lenient=%v %s String: %q", p.Lenient, name, text)
			}
			again, err := p.RRuleSet(text)
			if err != nil {
				t.Fatalf("lenient=%v %s reparse: %v", p.Lenient, name, err)
			}
			if resolverOccurrences(t, again) != resolverOccurrences(t, s) || again.String() != text {
				t.Errorf("lenient=%v %s round trip: %q", p.Lenient, name, again.String())
			}
		}
	}
}

func TestResolverEveryPath(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	want := time.Date(2026, 3, 10, 9, 0, 0, 0, ny)
	for _, p := range mapParsers {
		opt, err := p.ROption("DTSTART;TZID=Eastern Standard Time:20260310T090000\nRRULE:FREQ=DAILY;COUNT=2", time.UTC)
		if err != nil {
			t.Fatalf("lenient=%v two-line ROption: %v", p.Lenient, err)
		}
		if !opt.Dtstart.Equal(want) || opt.Dtstart.Location().String() != "America/New_York" {
			t.Errorf("lenient=%v two-line ROption: %v", p.Lenient, opt.Dtstart)
		}
		r, err := p.RRule("DTSTART;TZID=Eastern Standard Time:20260310T090000\nRRULE:FREQ=DAILY;COUNT=2")
		if err != nil {
			t.Fatalf("lenient=%v RRule: %v", p.Lenient, err)
		}
		if !strings.HasPrefix(r.String(), "DTSTART;TZID=Eastern Standard Time:20260310T090000\n") {
			t.Errorf("lenient=%v RRule String: %q", p.Lenient, r.String())
		}
		s, err := p.RRuleSetFromLines([]string{
			"DTSTART:20260310T090000Z",
			"RDATE;TZID=Eastern Standard Time:20260320T090000",
			`EXDATE;TZID="x,y":20260321T090000`,
		}, time.UTC)
		if err != nil {
			t.Fatalf("lenient=%v RDATE/EXDATE: %v", p.Lenient, err)
		}
		if got := resolverOccurrences(t, s); got != "2026-03-20T09:00:00-04:00" {
			t.Errorf("lenient=%v RDATE: %s", p.Lenient, got)
		}
	}
	// StrTo* functions use no resolver.
	if _, err := StrToRRuleSet(resolverText("Eastern Standard Time")); errText(err) != noResolverErr {
		t.Errorf("StrToRRuleSet: %v", err)
	}
	if _, err := StrToDtStart("TZID=Eastern Standard Time:20260310T090000", time.UTC); err == nil {
		t.Error("StrToDtStart resolved a zone")
	}
}

func TestParserComparable(t *testing.T) {
	if !(Parser{} == Parser{}) || !(Parser{Lenient: true} == Parser{Lenient: true}) || (Parser{} == Parser{Lenient: true}) {
		t.Error("Parser comparison")
	}
}

func TestResolverConcurrent(t *testing.T) {
	p := Parser{Resolver: mapResolver}
	text := resolverText("Eastern Standard Time")
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				s, err := p.RRuleSet(text)
				if err != nil {
					t.Error(err)
					return
				}
				_ = s.All()
				_ = s.String()
			}
		}()
	}
	wg.Wait()
}
