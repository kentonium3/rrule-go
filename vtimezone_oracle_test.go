//go:build go1.19
// +build go1.19

package rrule

import (
	"archive/zip"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// The IANA oracle: for every zone in Go's zoneinfo.zip, a VTIMEZONE
// written from the zone's 1970 to 2037 history must compile, through
// StrToRRuleSet, to a location that agrees with the zone on offset, name and
// DST flag at each transition, a second either side of it, between
// transitions, and before the first transition. Time.ZoneBounds, which the
// generator walks, needs Go 1.19.

// Window of the oracle: the initial onset, and the end of the compared range.
var (
	oracleInitial = time.Date(1969, 12, 25, 0, 0, 0, 0, time.UTC)
	oracleFrom    = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	oracleEnd     = time.Date(2038, 1, 1, 0, 0, 0, 0, time.UTC)
)

// oracleBreakers lists the zones whose 1970 to 2037 history breaks the zone
// profile, which must be rejected. Every zone in Go's zoneinfo fits it.
var oracleBreakers = map[string]bool{}

// oracleInitialOnsetZones have a transition at 1970-01-01 08:00 UTC, which an
// initial onset late on 1969-12-31 would put inside the 72-hour window; they
// must compile (post-plan review 3).
var oracleInitialOnsetZones = []string{
	"America/Hermosillo", "America/Mazatlan", "America/Bahia_Banderas", "Mexico/BajaSur",
}

// oracleZoneData reads every zone in $GOROOT/lib/time/zoneinfo.zip, by name.
func oracleZoneData(t *testing.T) map[string][]byte {
	t.Helper()
	root := os.Getenv("GOROOT")
	if root == "" {
		root = runtime.GOROOT()
	}
	path := filepath.Join(root, "lib", "time", "zoneinfo.zip")
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Skipf("no zoneinfo.zip under GOROOT %q: %v", root, err)
	}
	defer zr.Close()
	out := map[string][]byte{}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := ioutil.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = b
	}
	return out
}

// oracleTuple is what a zone has in force over an interval.
type oracleTuple struct {
	offset int
	dst    bool
	name   string
}

func oracleAt(loc *time.Location, at time.Time) oracleTuple {
	t := at.In(loc)
	name, off := t.Zone()
	return oracleTuple{offset: off, dst: t.IsDST(), name: name}
}

// oracleTransition is one change of tuple, at an instant.
type oracleTransition struct {
	at   time.Time
	from int
	to   oracleTuple
}

// oracleNext returns the end of the zone period that contains at, or the
// zero time when the zone has no later change. Where a zone's rule takes over
// from its table, ZoneBounds reports pseudo-boundaries near year ends, and in
// leap years it can return a boundary that is not after at; there the zone is
// stepped an hour at a time, and a change found inside a step is located to
// the second.
func oracleNext(loc *time.Location, at time.Time) time.Time {
	for {
		_, end := at.In(loc).ZoneBounds()
		if end.IsZero() || end.After(at) {
			return end
		}
		probe := at.Add(time.Hour)
		if oracleAt(loc, probe) != oracleAt(loc, at) {
			lo, hi := at.Unix(), probe.Unix() // tuple at lo is at's, at hi it differs
			for hi-lo > 1 {
				mid := lo + (hi-lo)/2
				if oracleAt(loc, time.Unix(mid, 0)) == oracleAt(loc, at) {
					lo = mid
				} else {
					hi = mid
				}
			}
			return time.Unix(hi, 0).UTC()
		}
		at = probe
	}
}

// oracleHistory walks loc's zone bounds from the initial onset to the end of
// the window and returns the tuple in force at the initial onset and every
// later change of tuple.
func oracleHistory(loc *time.Location) (oracleTuple, []oracleTransition) {
	first := oracleAt(loc, oracleInitial)
	cur := first
	var out []oracleTransition
	for at := oracleInitial; ; {
		end := oracleNext(loc, at)
		if end.IsZero() || !end.Before(oracleEnd) {
			break
		}
		next := oracleAt(loc, end)
		if next != cur {
			out = append(out, oracleTransition{at: end, from: cur.offset, to: next})
			cur = next
		}
		at = end
	}
	return first, out
}

func oracleOffset(off int) string {
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	s := fmt.Sprintf("%s%02d%02d", sign, off/3600, off/60%60)
	if off%60 != 0 {
		s += fmt.Sprintf("%02d", off%60)
	}
	return s
}

// oracleVTimezone writes a VTIMEZONE for a history. The initial onset is a
// one-off observance; each later transition is an onset of the observance for
// its (TZOFFSETFROM, offset, DST flag, name): its DTSTART for the first, an
// RDATE for the rest. TZOFFSETFROM must be part of the grouping, since each
// onset is read in its observance's TZOFFSETFROM.
func oracleVTimezone(tzid string, first oracleTuple, trans []oracleTransition) string {
	type key struct {
		from int
		to   oracleTuple
	}
	var order []key
	onsets := map[key][]time.Time{}
	add := func(k key, at time.Time) {
		if _, ok := onsets[k]; !ok {
			order = append(order, k)
		}
		onsets[k] = append(onsets[k], at)
	}
	add(key{first.offset, first}, oracleInitial)
	for _, tr := range trans {
		add(key{tr.from, tr.to}, tr.at)
	}
	var b strings.Builder
	b.WriteString("BEGIN:VTIMEZONE\r\nTZID:" + tzid + "\r\n")
	for _, k := range order {
		kind := "STANDARD"
		if k.to.dst {
			kind = "DAYLIGHT"
		}
		local := func(at time.Time) string {
			return at.In(time.FixedZone("", k.from)).Format(LocalDateTimeFormat)
		}
		fmt.Fprintf(&b, "BEGIN:%s\r\nDTSTART:%s\r\nTZOFFSETFROM:%s\r\nTZOFFSETTO:%s\r\nTZNAME:%s\r\n",
			kind, local(onsets[k][0]), oracleOffset(k.from), oracleOffset(k.to.offset), k.to.name)
		for _, at := range onsets[k][1:] {
			fmt.Fprintf(&b, "RDATE:%s\r\n", local(at))
		}
		fmt.Fprintf(&b, "END:%s\r\n", kind)
	}
	b.WriteString("END:VTIMEZONE\r\n")
	return b.String()
}

// oracleCompile parses the VTIMEZONE with a DTSTART naming it and returns the
// DTSTART's location.
func oracleCompile(tzid, vtz string) (*time.Location, error) {
	set, err := StrToRRuleSet(vtz + "DTSTART;TZID=" + tzid + ":20000101T120000\r\nRRULE:FREQ=DAILY;COUNT=1")
	if err != nil {
		return nil, err
	}
	return set.GetDTStart().Location(), nil
}

// oracleSamples are the instants compared: before the first transition (from
// 1970), each transition and a second either side, and the midpoints between
// transitions, all inside the window.
func oracleSamples(trans []oracleTransition) []time.Time {
	out := []time.Time{oracleFrom}
	prev := oracleFrom
	for _, tr := range trans {
		out = append(out, prev.Add(tr.at.Sub(prev)/2), tr.at.Add(-time.Second), tr.at, tr.at.Add(time.Second))
		prev = tr.at
	}
	out = append(out, prev.Add(oracleEnd.Sub(prev)/2), oracleEnd.Add(-time.Second))
	var in []time.Time
	for _, s := range out {
		if !s.Before(oracleFrom) && s.Before(oracleEnd) {
			in = append(in, s)
		}
	}
	return in
}

func TestVTimezoneIANAOracle(t *testing.T) {
	data := oracleZoneData(t)
	var names []string
	for name := range data {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) < 300 {
		t.Fatalf("zoneinfo.zip has %d zones, want hundreds", len(names))
	}
	compiled, transitions, mismatches := 0, 0, 0
	for _, name := range names {
		ianaLoc, err := time.LoadLocationFromTZData(name, data[name])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		first, trans := oracleHistory(ianaLoc)
		vtz := oracleVTimezone(name, first, trans)
		loc, err := oracleCompile(name, vtz)
		if oracleBreakers[name] {
			if err == nil {
				t.Errorf("%s: compiled, but its history breaks the zone profile", name)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if loc.String() != name {
			t.Errorf("%s: location named %q", name, loc.String())
		}
		compiled++
		transitions += len(trans)
		zoneMismatches := 0
		for _, at := range oracleSamples(trans) {
			want, got := oracleAt(ianaLoc, at), oracleAt(loc, at)
			if want != got {
				mismatches++
				if zoneMismatches++; zoneMismatches <= 3 {
					t.Errorf("%s at %s: compiled %s %+d dst=%v, IANA %s %+d dst=%v", name, at.Format(time.RFC3339),
						got.name, got.offset, got.dst, want.name, want.offset, want.dst)
				}
			}
		}
	}
	for _, z := range oracleInitialOnsetZones {
		if _, ok := data[z]; !ok {
			t.Errorf("%s: not in zoneinfo.zip", z)
		}
	}
	t.Logf("%d zones compiled, %d transitions, %d mismatches", compiled, transitions, mismatches)
}

// TestVTimezoneIANAOracleInitialOnset checks the zones whose history, in
// older tzdata, had a transition at 1970-01-01 08:00 UTC: they compile, in
// short mode too. Current tzdata (Go 1.25 and later) no longer has that
// transition, so the old shape, PST to MST at 1970-01-01 08:00 UTC, is also
// checked as a constructed history.
func TestVTimezoneIANAOracleInitialOnset(t *testing.T) {
	data := oracleZoneData(t)
	for _, name := range oracleInitialOnsetZones {
		ianaLoc, err := time.LoadLocationFromTZData(name, data[name])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		first, trans := oracleHistory(ianaLoc)
		if _, err := oracleCompile(name, oracleVTimezone(name, first, trans)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	pst := oracleTuple{offset: -8 * 3600, name: "PST"}
	mst := oracleTuple{offset: -7 * 3600, name: "MST"}
	change := time.Date(1970, 1, 1, 8, 0, 0, 0, time.UTC)
	vtz := oracleVTimezone("Old/Hermosillo", pst, []oracleTransition{{at: change, from: pst.offset, to: mst}})
	loc, err := oracleCompile("Old/Hermosillo", vtz)
	if err != nil {
		t.Fatalf("constructed 1970 history: %v", err)
	}
	for _, c := range []struct {
		at   time.Time
		want oracleTuple
	}{
		{oracleFrom, pst},
		{change.Add(-time.Second), pst},
		{change, mst},
		{oracleEnd, mst},
	} {
		if got := oracleAt(loc, c.at); got != c.want {
			t.Errorf("constructed 1970 history at %s: %+v, want %+v", c.at.Format(time.RFC3339), got, c.want)
		}
	}
}
