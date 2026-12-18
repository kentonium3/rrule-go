//go:build go1.18
// +build go1.18

package rrule

import (
	"encoding/json"
	"io/ioutil"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// FuzzParseContentLines checks the content-line reader on
// mutated calendar text, in both modes and through every entry point:
//   - no input panics (rules are parsed and printed, not evaluated);
//   - the CRLF form of LF text gives the same result;
//   - inserting a fold (a line break and one space or tab) anywhere changes
//     nothing;
//   - lower-case ASCII text gives the same result as the text, outside TZID
//     and quoted values;
//   - accepted sets with a DTSTART round-trip.
//
// Seeds are the inline cases below and, where present, the rows of the golden
// corpora, which live in the kentonium3/rrule-go-dev development repository.
// Run with
//
//	go test -run=^$ -fuzz=FuzzParseContentLines -fuzztime=60s
func FuzzParseContentLines(f *testing.F) {
	for i, s := range []string{
		"DTSTART:20260101T090000Z\r\nRRULE:FREQ=DAILY;COUNT=3",
		"DTSTART;TZID=\"America/New_York\":20260101T090000\nRRULE:FREQ=WEEK\n LY;BYDAY=MO,WE",
		"dtstart;value=date:20260101\nrrule:freq=daily;count=2;byhour=9\nexdate;value=date:20260102",
		"DTSTART;X-FOO=bar:20260101T090000Z\nRRULE;X-A=1:FREQ=MONTHLY;BYSECOND=0,60;COUNT=2",
		"DTSTART:20260101T090000Z\nX-IGNORED:a\n b\nRDATE;VALUE=DATE:20260110,20260111",
		"FREQ=YEARLY;BYMONTH=1;BYMONTHDAY=1;COUNT=2",
		// Sets with a DTSTART and RDATE values of type PERIOD (#56), with no
		// RRULE, so the round trip compares their occurrences too.
		"DTSTART:20260101T090000Z\nRDATE;VALUE=PERIOD:20260110T090000Z/PT1H,20260111T090000Z/20260111T100000Z",
		"DTSTART;TZID=Europe/Berlin:20260101T090000\nRDATE;VALUE=PERIOD:20261025T023000/PT1H,20261025T023000Z/P1D\nEXDATE:20261025T023000Z",
		"dtstart:20260101T090000Z\r\nrdate;tzid=\"America/New_York\";value=period:20260308T013000/20260308T0\r\n 23000",
		"DTSTART:20260101T090000\nRDATE;VALUE=PERIOD:20260110T090000/20260110T100000Z,20260112T090000Z/+P2W",
	} {
		f.Add(s, uint16(i*7), uint8(i))
	}
	for _, path := range []string{
		"docs/repro/05-07-backlog/golden/corpus-forms.json",
		"docs/repro/09-parser-conformance/corpus-conformance.json",
		"docs/repro/12-calendar-text-interop/corpus-content-lines.json",
	} {
		b, err := ioutil.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			f.Fatal(err)
		}
		var c struct {
			Cases []struct{ Rule string } `json:"cases"`
		}
		if err := json.Unmarshal(b, &c); err != nil {
			f.Fatal(err)
		}
		for i, row := range c.Cases {
			f.Add(row.Rule, uint16(i*7), uint8(i))
		}
	}
	f.Fuzz(func(t *testing.T, text string, at uint16, op uint8) {
		if len(text) > 1024 {
			return
		}
		for _, p := range []Parser{{}, {Lenient: true}} {
			// Every entry point, for panics only.
			_, _ = p.ROption(text, time.UTC)
			if r, err := p.RRule(text); err == nil {
				_ = r.String()
			}
			if s, err := p.RRuleSetFromLines(strings.Split(text, "\n"), time.UTC); err == nil {
				fuzzOccurrences(s)
			}
			_, _ = StrToDtStart(text, time.UTC)
			_, _ = StrToDates(text)

			want := fuzzResult(p, text)

			if !strings.Contains(text, "\r") {
				crlf := strings.Replace(text, "\n", "\r\n", -1)
				if got := fuzzResult(p, crlf); got != want {
					t.Fatalf("lenient=%v: CRLF form differs\n text %q\n  got %s\n want %s", p.Lenient, text, got, want)
				}
			}

			// A fold inserted anywhere except straight after a line break,
			// where it would change which character starts the next line.
			if len(text) > 0 {
				i := int(at) % (len(text) + 1)
				if !(i > 0 && (text[i-1] == '\r' || text[i-1] == '\n')) {
					fold := []string{"\r\n ", "\n ", "\r ", "\r\n\t", "\n\t"}[int(op)%5]
					folded := text[:i] + fold + text[i:]
					if got := fuzzResult(p, folded); got != want {
						t.Fatalf("lenient=%v: folded form differs (fold %q at %d)\n text %q\n  got %s\n want %s", p.Lenient, fold, i, text, got, want)
					}
				}
			}

			// Lower case, where it cannot touch a TZID value, a quoted value
			// or a multi-byte character. EXRULE is left out: its ignored
			// legacy check keeps case-sensitive keys on purpose. The names are
			// looked for after unfolding, as a fold may split them.
			upper := strings.ToUpper(strings.Join(logicalLines(text), "\n"))
			if fuzzASCII(text) && !strings.Contains(upper, "TZID") && !strings.Contains(upper, "EXRULE") && !strings.Contains(text, `"`) {
				if got := fuzzResult(p, strings.ToLower(text)); fuzzAccepted(got) != fuzzAccepted(want) ||
					fuzzAccepted(want) && got != want {
					t.Fatalf("lenient=%v: lower case differs\n text %q\n  got %s\n want %s", p.Lenient, text, got, want)
				}
			}

			// Round trip.
			s, err := p.RRuleSet(text)
			if err != nil || s.GetDTStart().IsZero() {
				continue
			}
			printed := s.String()
			if printed == "" {
				continue
			}
			again, err := p.RRuleSet(printed)
			if err != nil {
				t.Fatalf("lenient=%v: reparse of %q (from %q): %v", p.Lenient, printed, text, err)
			}
			if again.String() != printed {
				t.Fatalf("lenient=%v: String changed on reparse: %q then %q", p.Lenient, printed, again.String())
			}
			if a, b := fuzzOccurrences(s), fuzzOccurrences(again); a != b {
				t.Fatalf("lenient=%v: occurrences changed on reparse of %q: %s then %s", p.Lenient, printed, a, b)
			}
		}
	})
}

// fuzzResult summarises RRuleSet's result: the error, or String() and, when
// evaluation is bounded, the first occurrences.
func fuzzResult(p Parser, text string) string {
	s, err := p.RRuleSet(text)
	if err != nil {
		return "error"
	}
	return "ok " + s.String() + " | " + fuzzOccurrences(s)
}

func fuzzAccepted(result string) bool { return strings.HasPrefix(result, "ok ") }

// fuzzOccurrences gives the first ten occurrences of a set with no RRULE.
// A rule is not evaluated: a mutated rule whose BY parts never match scans
// to the end of time even with a COUNT (a known limit; see "Search cost and
// materialization" in docs/limitations.md), so rules' occurrences are compared
// by the corpus round-trip test in the kentonium3/rrule-go-dev development
// repository instead.
func fuzzOccurrences(s *Set) string {
	if s.GetRRule() != nil {
		return "rule"
	}
	next := s.Iterator()
	var out []string
	for i := 0; i < 10; i++ {
		v, ok := next()
		if !ok {
			break
		}
		out = append(out, v.Format(time.RFC3339))
	}
	return strings.Join(out, ",")
}

func fuzzASCII(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}
