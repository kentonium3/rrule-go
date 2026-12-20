package rrule

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"
)

// decodedTZif is the version 2 block of TZif data, decoded independently of
// time.LoadLocationFromTZData so tests can see type 0 and the DST flags.
type decodedTZif struct {
	version byte
	trans   []transition
	types   []zoneType
	abbrev  string
	footer  string
}

// decodeTZif reads TZif data as encodeTZif writes it: a version 2 header and
// a v1 block, then the v2 block and its footer.
func decodeTZif(t testing.TB, data []byte) decodedTZif {
	t.Helper()
	counts := func(b []byte) (isut, isstd, leap, timecnt, typecnt, charcnt int) {
		if len(b) < 44 || string(b[:4]) != "TZif" {
			t.Fatalf("TZif: bad header %q", b[:minInt(len(b), 5)])
		}
		c := func(i int) int { return int(binary.BigEndian.Uint32(b[20+4*i:])) }
		return c(0), c(1), c(2), c(3), c(4), c(5)
	}
	isut, isstd, leap, timecnt, typecnt, charcnt := counts(data)
	v1 := 44 + timecnt*5 + typecnt*6 + charcnt + leap*8 + isstd + isut
	if len(data) < v1 {
		t.Fatalf("TZif: v1 block truncated")
	}
	d := decodedTZif{version: data[4]}
	b := data[v1:]
	isut, isstd, leap, timecnt, typecnt, charcnt = counts(b)
	if isut != 0 || isstd != 0 || leap != 0 {
		t.Fatalf("TZif v2: isut=%d isstd=%d leap=%d, want 0", isut, isstd, leap)
	}
	p := b[44:]
	need := timecnt*9 + typecnt*6 + charcnt
	if len(p) < need {
		t.Fatalf("TZif v2: data truncated")
	}
	for i := 0; i < timecnt; i++ {
		d.trans = append(d.trans, transition{at: int64(binary.BigEndian.Uint64(p[8*i:]))})
	}
	idx := p[8*timecnt:]
	for i := 0; i < timecnt; i++ {
		d.trans[i].typ = int(idx[i])
	}
	tt := idx[timecnt:]
	ab := tt[6*typecnt:]
	d.abbrev = string(ab[:charcnt])
	for i := 0; i < typecnt; i++ {
		e := tt[6*i:]
		ai := int(e[5])
		if ai >= charcnt {
			t.Fatalf("TZif v2: abbreviation index %d out of %d bytes", ai, charcnt)
		}
		name := d.abbrev[ai:]
		name = name[:strings.IndexByte(name, 0)]
		d.types = append(d.types, zoneType{offset: int(int32(binary.BigEndian.Uint32(e))), isDST: e[4] != 0, name: name})
	}
	d.footer = string(ab[charcnt:])
	return d
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// lookup returns the type in force at unix second at, as RFC 8536 defines it
// with type 0 unused by transitions: type 0 before the first transition.
func (d decodedTZif) lookup(at int64) zoneType {
	typ := 0
	for _, tr := range d.trans {
		if tr.at > at {
			break
		}
		typ = tr.typ
	}
	return d.types[typ]
}

func TestEncodeTZifLoads(t *testing.T) {
	types := []zoneType{
		{offset: -5 * 3600, isDST: true, name: "-0500"},
		{offset: -4 * 3600, isDST: true, name: "EDT"},
		{offset: -5 * 3600, isDST: false, name: "EST"},
		{offset: 5*3600 + 33*60 + 28, isDST: false, name: "+053328"},
	}
	var trans []transition
	start := time.Date(1970, 3, 8, 7, 0, 0, 0, time.UTC).Unix()
	for i := 0; i < 40; i++ {
		trans = append(trans, transition{at: start + int64(i)*100*86400, typ: 1 + i%3})
	}
	data, err := encodeTZif(types, trans)
	if err != nil {
		t.Fatal(err)
	}
	d := decodeTZif(t, data)
	if d.version != '2' || d.footer != "\n\n" {
		t.Fatalf("version %q footer %q", d.version, d.footer)
	}
	if fmt.Sprint(d.types) != fmt.Sprint(types) {
		t.Fatalf("types %v, want %v", d.types, types)
	}
	loc, err := time.LoadLocationFromTZData("Test/Zone", data)
	if err != nil {
		t.Fatal(err)
	}
	check := func(at int64) {
		t.Helper()
		want := d.lookup(at)
		name, off := time.Unix(at, 0).In(loc).Zone()
		if name != want.name || off != want.offset {
			t.Fatalf("at %v: %s %d, want %s %d", time.Unix(at, 0).UTC(), name, off, want.name, want.offset)
		}
	}
	for i, tr := range trans {
		check(tr.at)
		check(tr.at - 1)
		check(tr.at + 1)
		if i+1 < len(trans) {
			check((tr.at + trans[i+1].at) / 2)
		}
	}
	// The ends of the range resolve: type 0 before, the last type after.
	early := time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC)
	if name, off := early.In(loc).Zone(); name != "-0500" || off != -5*3600 {
		t.Fatalf("1960-01-01: %s %d", name, off)
	}
	late := time.Date(9999, 12, 31, 12, 0, 0, 0, time.UTC)
	if name, off := late.In(loc).Zone(); name != types[trans[len(trans)-1].typ].name || off != types[trans[len(trans)-1].typ].offset {
		t.Fatalf("9999-12-31: %s %d", name, off)
	}
}

func TestEncodeTZifNoTransitions(t *testing.T) {
	data, err := encodeTZif([]zoneType{{offset: 3600, name: "+0100"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocationFromTZData("Fixed", data)
	if err != nil {
		t.Fatal(err)
	}
	if name, off := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC).In(loc).Zone(); name != "+0100" || off != 3600 {
		t.Fatalf("%s %d", name, off)
	}
}

// Type 0 is reserved for the time before the first transition: the encoder
// refuses a transition that refers to it.
func TestEncodeTZifRejectsTypeZero(t *testing.T) {
	types := []zoneType{{name: "A"}, {offset: 3600, name: "B"}}
	_, err := encodeTZif(types, []transition{{at: 0, typ: 1}, {at: 86400 * 10, typ: 0}})
	if err == nil || !strings.Contains(err.Error(), "type 0") {
		t.Fatalf("err = %v, want a type 0 error", err)
	}
	if _, err := encodeTZif(types, []transition{{at: 0, typ: 2}}); err == nil {
		t.Fatal("a transition to a missing type was encoded")
	}
	if _, err := encodeTZif(types, []transition{{at: 10, typ: 1}, {at: 10, typ: 1}}); err == nil {
		t.Fatal("transitions out of order were encoded")
	}
	if _, err := encodeTZif(nil, nil); err == nil {
		t.Fatal("no types were encoded")
	}
	if _, err := encodeTZif([]zoneType{{name: "A\x00B"}}, nil); err == nil {
		t.Fatal("a NUL in an abbreviation was encoded")
	}
}

// The type index is one byte: 256 types in all (type 0 and 255 others) are
// accepted, 257 rejected.
func TestEncodeTZifTypeLimit(t *testing.T) {
	build := func(n int) ([]zoneType, []transition) {
		types := []zoneType{{name: "Z"}}
		var trans []transition
		for i := 1; i < n; i++ {
			types = append(types, zoneType{offset: i, name: "Z"})
			trans = append(trans, transition{at: int64(i) * 4 * 86400, typ: i})
		}
		return types, trans
	}
	types, trans := build(256)
	data, err := encodeTZif(types, trans)
	if err != nil {
		t.Fatalf("256 types: %v", err)
	}
	if _, err := time.LoadLocationFromTZData("T", data); err != nil {
		t.Fatal(err)
	}
	types, trans = build(257)
	if _, err := encodeTZif(types, trans); err == nil || !strings.Contains(err.Error(), "zone types") {
		t.Fatalf("257 types: err = %v", err)
	}
}

// The abbreviation index is one byte: at most 255 bytes of abbreviations,
// NUL terminators included, and equal names are stored once.
func TestEncodeTZifAbbreviationLimit(t *testing.T) {
	build := func(total int) []zoneType {
		// n names of 4 letters plus NUL, then one name filling the rest.
		var types []zoneType
		used := 0
		for i := 0; used+5 <= total-5; i++ {
			types = append(types, zoneType{offset: i, name: fmt.Sprintf("N%03d", i)})
			used += 5
		}
		types = append(types, zoneType{offset: -1, name: strings.Repeat("x", total-used-1)})
		// A repeated name costs nothing.
		types = append(types, zoneType{offset: -2, name: types[0].name})
		return types
	}
	if _, err := encodeTZif(build(255), nil); err != nil {
		t.Fatalf("255 bytes: %v", err)
	}
	if _, err := encodeTZif(build(256), nil); err == nil || !strings.Contains(err.Error(), "abbreviation bytes") {
		t.Fatalf("256 bytes: err = %v", err)
	}
}
