//go:build go1.18
// +build go1.18

package rrule

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// FuzzParseConformance builds rule text from fuzz bytes and checks the default
// and lenient parsers against fuzzConforms, a predicate written here from the
// RFC 5545 section 3.3.10 RECUR productions and rules. It does not call the
// library's checks.
//
// Input layout: freq, start form, number of parts (at most 8), then per part
// a name selector, an item count (at most 3) and four bytes per item: sign,
// leading zeros, magnitude, weekday. Missing bytes read as zero.

var fzParts = []string{"INTERVAL", "COUNT", "UNTIL", "WKST", "BYSETPOS", "BYMONTH", "BYMONTHDAY",
	"BYYEARDAY", "BYWEEKNO", "BYDAY", "BYHOUR", "BYMINUTE", "BYSECOND", "FREQ"}

const (
	fzInterval = iota
	fzCount
	fzUntil
	fzWkst
	fzBysetpos
	fzBymonth
	fzBymonthday
	fzByyearday
	fzByweekno
	fzByday
	fzByhour
	fzByminute
	fzBysecond
	fzFreq
)

// fzMagnitudes are the numbers an item can carry; -1 means no number (a bare
// weekday, or only the sign and zeros). The list holds every boundary of the
// RFC ranges.
var fzMagnitudes = []int{-1, 0, 1, 2, 5, 9, 12, 13, 23, 24, 31, 32, 53, 54, 59, 60, 61, 99, 365, 366, 367}

var fzFreqs = []string{"YEARLY", "MONTHLY", "WEEKLY", "DAILY", "HOURLY", "MINUTELY", "SECONDLY"}
var fzDays = []string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}

// Start forms. Instants are in 9999 so that iteration stops at the civil
// horizon (see FuzzIterate): calendar frequencies start on 1 January, sub-daily
// ones in the last minute (or, for DATE, the last day) of 9999.
const (
	fzStartUTC = iota
	fzStartValueDate
	fzStartBareDate
	fzStartFloating
)

type fzRule struct {
	freq       int
	start      int
	dtstart    string // the DTSTART line
	rule       string // the text after RRULE:
	startForm  string // "utc", "date" or "floating"
	untilForms []string
}

func fzBuild(data []byte) fzRule {
	i := 0
	read := func() int {
		i++
		if i > len(data) {
			return 0
		}
		return int(data[i-1])
	}
	r := fzRule{freq: read() % 7, start: read() % 4}
	subDaily := r.freq >= 4
	switch r.start {
	case fzStartUTC:
		r.startForm, r.dtstart = "utc", "DTSTART:99990101T100000Z"
		if subDaily {
			r.dtstart = "DTSTART:99991231T235900Z"
		}
	case fzStartValueDate, fzStartBareDate:
		r.startForm, r.dtstart = "date", "DTSTART;VALUE=DATE:99990101"
		if subDaily {
			r.dtstart = "DTSTART;VALUE=DATE:99991231"
		}
		if r.start == fzStartBareDate {
			r.dtstart = strings.Replace(r.dtstart, ";VALUE=DATE", "", 1)
		}
	default:
		r.startForm, r.dtstart = "floating", "DTSTART:99990101T100000"
		if subDaily {
			r.dtstart = "DTSTART:99991231T235900"
		}
	}
	parts := []string{"FREQ=" + fzFreqs[r.freq]}
	n := read() % 9
	for p := 0; p < n; p++ {
		name := read() % len(fzParts)
		count := read()%3 + 1
		var items []string
		for k := 0; k < count; k++ {
			sign, zeros, mag, day := read()%3, read()%3, fzMagnitudes[read()%len(fzMagnitudes)], fzDays[read()%7]
			item := []string{"", "+", "-"}[sign] + strings.Repeat("0", zeros)
			if mag >= 0 {
				item += fmt.Sprint(mag)
			}
			switch name {
			case fzUntil:
				form := []string{"utc", "date", "floating"}[sign]
				r.untilForms = append(r.untilForms, form)
				item = map[string]string{"utc": "99991201T000000Z", "date": "99991201", "floating": "99991201T000000"}[form]
			case fzWkst, fzByday:
				item += day
			case fzFreq:
				item = fzFreqs[(sign+zeros+mag+7)%7]
			}
			items = append(items, item)
			if name == fzUntil || name == fzFreq || name == fzWkst || name == fzCount || name == fzInterval {
				break // single-valued parts
			}
		}
		parts = append(parts, fzParts[name]+"="+strings.Join(items, ","))
	}
	r.rule = strings.Join(parts, ";")
	return r
}

// fzNumber reports whether s is [sign] digits with 1 to maxDigits digits
// (maxDigits 0: any number of digits), and its value.
func fzNumber(s string, signed bool, maxDigits int) (int, bool) {
	neg := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		if !signed {
			return 0, false
		}
		neg = s[0] == '-'
		s = s[1:]
	}
	if s == "" || (maxDigits > 0 && len(s) > maxDigits) {
		return 0, false
	}
	v := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		v = v*10 + int(c-'0')
	}
	if neg {
		v = -v
	}
	return v, true
}

// fzInRange: lo <= |v| <= hi, and v >= 0 unless signed.
func fzInRange(v, lo, hi int, signed bool) bool {
	if v < 0 {
		if !signed {
			return false
		}
		v = -v
	}
	return v >= lo && v <= hi
}

// fzConforms is the RFC 5545 section 3.3.10 predicate over RRULE text, given
// the DTSTART value type ("utc", "date" or "floating"). It follows the RECUR
// grammar and value ranges (count/interval 1*DIGIT; seconds 0-60, minutes
// 0-59, hour 0-23 and monthnum 1-12 as 1*2DIGIT; ordmoday 1-31 and ordwk 1-53
// as [sign]1*2DIGIT; ordyrday and setposday 1-366 as [sign]1*3DIGIT;
// weekdaynum [[sign]ordwk]weekday; WKST a bare weekday) and the rules: each
// part at most once; FREQ required; COUNT >= 1 (DTSTART counts as the first
// occurrence) and INTERVAL >= 1; not both COUNT and UNTIL; UNTIL of DTSTART's
// value type (UTC when DTSTART is UTC); BYWEEKNO only with YEARLY; no
// BYYEARDAY with DAILY, WEEKLY or MONTHLY; no BYMONTHDAY with WEEKLY; a
// numbered BYDAY only with MONTHLY or YEARLY, and not with YEARLY plus
// BYWEEKNO; BYSETPOS only with another BYxxx part. Time parts with a DATE
// DTSTART are to be ignored, not rejected, so they are allowed here.
func fzConforms(rule, startForm string) (bool, string) {
	seen := map[string]string{}
	for _, part := range strings.Split(rule, ";") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			return false, "not NAME=value: " + part
		}
		name, value := kv[0], kv[1]
		if _, dup := seen[name]; dup {
			return false, "repeated " + name
		}
		seen[name] = value
		items := strings.Split(value, ",")
		isDay := func(s string) bool {
			for _, d := range fzDays {
				if s == d {
					return true
				}
			}
			return false
		}
		for _, item := range items {
			ok := true
			switch name {
			case "FREQ":
				ok = false
				for _, f := range fzFreqs {
					ok = ok || item == f
				}
			case "COUNT", "INTERVAL":
				v, num := fzNumber(item, false, 0)
				ok = num && v >= 1
			case "UNTIL":
				form := "utc"
				if len(item) == 8 {
					form = "date"
				} else if !strings.HasSuffix(item, "Z") {
					form = "floating"
				}
				ok = form == startForm
			case "WKST":
				ok = isDay(item)
			case "BYSECOND", "BYMINUTE", "BYHOUR", "BYMONTH":
				hi := map[string]int{"BYSECOND": 60, "BYMINUTE": 59, "BYHOUR": 23, "BYMONTH": 12}[name]
				lo := 0
				if name == "BYMONTH" {
					lo = 1
				}
				v, num := fzNumber(item, false, 2)
				ok = num && fzInRange(v, lo, hi, false)
			case "BYMONTHDAY", "BYWEEKNO":
				hi := map[string]int{"BYMONTHDAY": 31, "BYWEEKNO": 53}[name]
				v, num := fzNumber(item, true, 2)
				ok = num && fzInRange(v, 1, hi, true)
			case "BYYEARDAY", "BYSETPOS":
				v, num := fzNumber(item, true, 3)
				ok = num && fzInRange(v, 1, 366, true)
			case "BYDAY":
				if len(item) < 2 || !isDay(item[len(item)-2:]) {
					ok = false
				} else if n := item[:len(item)-2]; n != "" {
					v, num := fzNumber(n, true, 2)
					ok = num && fzInRange(v, 1, 53, true)
				}
			default:
				ok = false
			}
			if !ok {
				return false, "bad value " + name + "=" + value
			}
		}
	}
	freq, ok := seen["FREQ"]
	if !ok {
		return false, "no FREQ"
	}
	has := func(n string) bool { _, ok := seen[n]; return ok }
	if has("COUNT") && has("UNTIL") {
		return false, "COUNT with UNTIL"
	}
	if has("BYWEEKNO") && freq != "YEARLY" {
		return false, "BYWEEKNO without YEARLY"
	}
	if has("BYYEARDAY") && (freq == "DAILY" || freq == "WEEKLY" || freq == "MONTHLY") {
		return false, "BYYEARDAY with " + freq
	}
	if has("BYMONTHDAY") && freq == "WEEKLY" {
		return false, "BYMONTHDAY with WEEKLY"
	}
	numbered := false
	for _, item := range strings.Split(seen["BYDAY"], ",") {
		numbered = numbered || len(item) > 2
	}
	if numbered && freq != "MONTHLY" && freq != "YEARLY" {
		return false, "numbered BYDAY with " + freq
	}
	if numbered && freq == "YEARLY" && has("BYWEEKNO") {
		return false, "numbered BYDAY with YEARLY and BYWEEKNO"
	}
	if has("BYSETPOS") {
		other := false
		for n := range seen {
			other = other || (strings.HasPrefix(n, "BY") && n != "BYSETPOS")
		}
		if !other {
			return false, "BYSETPOS alone"
		}
	}
	return true, ""
}

// fzIterable reports whether iterating the rule is bounded by the 9999 horizon:
// sub-daily rules iterate only with time filters below their frequency and no
// other BY part (the unreachable-BY-list scan, as in FuzzIterate).
func fzIterable(o *ROption) bool {
	if o.Freq < HOURLY {
		return true
	}
	if len(o.Bysetpos)+len(o.Bymonth)+len(o.Bymonthday)+len(o.Byyearday)+len(o.Byweekno)+len(o.Byweekday)+len(o.Byeaster) > 0 {
		return false
	}
	return len(o.Byhour) == 0 && (o.Freq == HOURLY || len(o.Byminute) == 0) && (o.Freq != SECONDLY || len(o.Bysecond) == 0)
}

func fzFirst16(r *RRule) []time.Time {
	var out []time.Time
	next := r.Iterator()
	for len(out) < 16 {
		v, ok := next()
		if !ok {
			break
		}
		out = append(out, v)
	}
	return out
}

func fzCheck(t *testing.T, r fzRule) {
	t.Helper()
	text := r.dtstart + "\nRRULE:" + r.rule
	conforms, why := fzConforms(r.rule, r.startForm)

	strictOpt, serr := Parser{}.ROption(text, time.UTC)
	lenientOpt, lerr := Parser{Lenient: true}.ROption(text, time.UTC)
	if (serr == nil) != conforms {
		t.Fatalf("%q: default ROption error %v, predicate conforms=%v (%s)", text, serr, conforms, why)
	}
	if errors.Is(lerr, ErrNonConformingRule) {
		t.Fatalf("%q: lenient ROption returned the sentinel: %v", text, lerr)
	}
	if serr == nil {
		if lerr != nil {
			t.Fatalf("%q: default parses, lenient fails: %v", text, lerr)
		}
		if !reflect.DeepEqual(strictOpt, lenientOpt) || strictOpt.String() != lenientOpt.String() {
			t.Fatalf("%q: modes parse to different options:\n%s\n%s", text, strictOpt, lenientOpt)
		}
	}

	strict, serr := Parser{}.RRule(text)
	lenient, lerr := Parser{Lenient: true}.RRule(text)
	if serr == nil && !conforms {
		t.Fatalf("%q: default RRule accepts a non-conforming rule (%s)", text, why)
	}
	if errors.Is(serr, ErrNonConformingRule) && conforms {
		t.Fatalf("%q: default RRule reports the sentinel for a conforming rule: %v", text, serr)
	}
	if errors.Is(lerr, ErrNonConformingRule) {
		t.Fatalf("%q: lenient RRule returned the sentinel: %v", text, lerr)
	}
	if conforms && serr != nil && serr.Error() != "bysecond must be between 0 and 59" {
		// NewRRule's only limit beyond the RFC is the leap second.
		t.Fatalf("%q: conforming rule fails in RRule: %v", text, serr)
	}
	if serr != nil {
		return
	}
	if lerr != nil {
		t.Fatalf("%q: default RRule parses, lenient fails: %v", text, lerr)
	}
	if strict.String() != lenient.String() {
		t.Fatalf("%q: String differs: %q, %q", text, strict.String(), lenient.String())
	}
	iterable := fzIterable(&strict.OrigOptions)
	if iterable && !reflect.DeepEqual(fzFirst16(strict), fzFirst16(lenient)) {
		t.Fatalf("%q: modes give different occurrences", text)
	}
	again, err := Parser{}.RRule(strict.String())
	if err != nil {
		t.Fatalf("%q: round trip of %q fails: %v", text, strict.String(), err)
	}
	if again.String() != strict.String() {
		t.Fatalf("%q: round trip String %q, want %q", text, again.String(), strict.String())
	}
	if iterable && !reflect.DeepEqual(fzFirst16(again), fzFirst16(strict)) {
		t.Fatalf("%q: round trip gives different occurrences", text)
	}
}

// fzSeed encodes a rule for the fuzz input layout. Each part is a selector
// followed by items of four bytes (sign, zeros, magnitude index, weekday).
func fzSeed(freq, start byte, parts ...[]byte) []byte {
	data := []byte{freq, start, byte(len(parts))}
	for _, p := range parts {
		data = append(data, p...)
	}
	return data
}

// fzP builds one part: name selector and items given as {sign, zeros, magnitude, weekday}.
func fzP(name int, items ...[4]byte) []byte {
	out := []byte{byte(name), byte(len(items) - 1)}
	for _, it := range items {
		out = append(out, it[:]...)
	}
	return out
}

// fzMag returns the selector of magnitude m in fzMagnitudes.
func fzMag(m int) byte {
	for i, v := range fzMagnitudes {
		if v == m {
			return byte(i)
		}
	}
	panic(m)
}

// fzSeeds are one rule per catalogue check (checks 0-10 in forbiddenForms) and one
// per positive control, as fuzz inputs.
func fzSeeds() map[string][]byte {
	const (
		yearly, monthly, weekly, daily, hourly = 0, 1, 2, 3, 4
		plus, minus                            = 1, 2
		mo, fr                                 = 0, 4
	)
	n := func(sign, zeros byte, m int, day byte) [4]byte { return [4]byte{sign, zeros, fzMag(m), day} }
	return map[string][]byte{
		// Catalogue checks.
		"check0-grammar":    fzSeed(daily, 0, fzP(fzByhour, n(plus, 0, 9, 0))),
		"check0-byday-zero": fzSeed(monthly, 0, fzP(fzByday, n(0, 0, 0, mo))),
		"check0-wkst":       fzSeed(weekly, 0, fzP(fzWkst, n(0, 0, 1, mo))),
		"check1-repeat":     fzSeed(daily, 0, fzP(fzInterval, n(0, 0, 2, 0)), fzP(fzInterval, n(0, 0, 2, 0))),
		"check2-count0":     fzSeed(daily, 0, fzP(fzCount, n(0, 0, 0, 0))),
		"check3-interval0":  fzSeed(daily, 0, fzP(fzInterval, n(0, 0, 0, 0))),
		"check4-count-until": fzSeed(daily, 0, fzP(fzCount, n(0, 0, 2, 0)),
			fzP(fzUntil, n(0, 0, 0, 0))),
		"check5-byweekno":   fzSeed(monthly, 0, fzP(fzByweekno, n(0, 0, 2, 0))),
		"check6-byyearday":  fzSeed(monthly, 0, fzP(fzByyearday, n(0, 0, 9, 0))),
		"check7-bymonthday": fzSeed(weekly, 0, fzP(fzBymonthday, n(0, 0, 5, 0))),
		"check8-numbered":   fzSeed(daily, 0, fzP(fzByday, n(0, 0, 1, mo))),
		"check9-weekno":     fzSeed(yearly, 0, fzP(fzByweekno, n(0, 0, 2, 0)), fzP(fzByday, n(0, 0, 1, mo))),
		"check10-bysetpos":  fzSeed(monthly, 0, fzP(fzBysetpos, n(0, 0, 1, 0))),
		// Positive controls.
		"control-count01":      fzSeed(daily, 0, fzP(fzCount, n(0, 1, 1, 0))),
		"control-interval01":   fzSeed(daily, 0, fzP(fzInterval, n(0, 1, 1, 0))),
		"control-bymonth01":    fzSeed(yearly, 0, fzP(fzBymonth, n(0, 1, 1, 0))),
		"control-byday1mo":     fzSeed(monthly, 0, fzP(fzByday, n(0, 0, 1, mo))),
		"control-byday01mo":    fzSeed(monthly, 0, fzP(fzByday, n(0, 1, 1, mo))),
		"control-byday+01mo":   fzSeed(monthly, 0, fzP(fzByday, n(plus, 1, 1, mo), n(minus, 0, 1, fr))),
		"control-bysetpos-001": fzSeed(monthly, 0, fzP(fzByday, n(0, 0, -1, mo)), fzP(fzBysetpos, n(minus, 2, 1, 0))),
		"control-bysecond60":   fzSeed(hourly, 0, fzP(fzBysecond, n(0, 0, 60, 0))),
		"control-date-byhour":  fzSeed(daily, fzStartValueDate, fzP(fzByhour, n(0, 0, 9, 0)), fzP(fzCount, n(0, 0, 2, 0))),
		"control-until-date":   fzSeed(daily, fzStartBareDate, fzP(fzUntil, n(1, 0, 0, 0))),
		"control-until-float":  fzSeed(daily, fzStartFloating, fzP(fzUntil, n(2, 0, 0, 0))),
		"control-plain":        fzSeed(weekly, 0, fzP(fzByday, n(0, 0, -1, mo), n(0, 0, -1, fr))),
	}
}

func fzSeedNames() []string {
	var names []string
	for name := range fzSeeds() {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func TestParseConformanceSeeds(t *testing.T) {
	seeds := fzSeeds()
	for _, name := range fzSeedNames() {
		r := fzBuild(seeds[name])
		conforms, _ := fzConforms(r.rule, r.startForm)
		wantConforms := strings.HasPrefix(name, "control-")
		if conforms != wantConforms {
			t.Errorf("%s: %q: predicate conforms=%v, want %v", name, r.rule, conforms, wantConforms)
		}
		t.Run(name, func(t *testing.T) { fzCheck(t, r) })
	}
}

func FuzzParseConformance(f *testing.F) {
	seeds := fzSeeds()
	for _, name := range fzSeedNames() {
		f.Add(seeds[name])
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		fzCheck(t, fzBuild(data))
	})
}
