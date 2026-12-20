package rrule

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// appendUint32 and appendUint64 append big-endian values (Go 1.16 has no
// binary.BigEndian.AppendUint32).
func appendUint32(b []byte, v uint32) []byte {
	var buf [4]byte
	binary.BigEndian.PutUint32(buf[:], v)
	return append(b, buf[:]...)
}

func appendUint64(b []byte, v uint64) []byte {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], v)
	return append(b, buf[:]...)
}

// zoneType is one TZif local time type: a UTC offset in seconds, the DST
// flag and the abbreviation.
type zoneType struct {
	offset int
	isDST  bool
	name   string
}

// transition is one TZif transition: a UTC instant in Unix seconds and the
// index of the type in force from it.
type transition struct {
	at  int64
	typ int
}

// TZif limits: the transition type index and the abbreviation index are one
// byte each (RFC 8536 section 3.2).
const (
	maxTZifTypes   = 256
	maxAbbrevBytes = 255
)

// encodeTZif writes TZif version 2 data (RFC 8536) for the types and
// transitions, which time.LoadLocationFromTZData loads.
//
//   - The version 1 block is minimal: no transitions, one type and one
//     abbreviation byte. Readers of version 2 data skip it.
//   - The version 2 block holds every transition with a 64-bit time, the
//     types and the abbreviations, each stored once and NUL-terminated.
//   - The footer is empty, so after the last transition its type stays in
//     force.
//
// Type 0 is reserved for the time before the first transition: Go uses type
// 0 there only when no transition refers to it. A transition that refers to
// type 0, or to a missing type, transitions that are not in strictly
// increasing order, more than 256 types (type 0 included), more than 255
// abbreviation bytes (NULs included) or a NUL inside an abbreviation are
// errors, so a wrong table is never encoded.
func encodeTZif(types []zoneType, trans []transition) ([]byte, error) {
	if len(types) == 0 {
		return nil, fmt.Errorf("TZif: no zone types")
	}
	if len(types) > maxTZifTypes {
		return nil, fmt.Errorf("TZif: %d zone types, over the limit of %d zone types (255 besides type 0)", len(types), maxTZifTypes)
	}
	var abbrev []byte
	index := make([]byte, len(types))
	seen := make(map[string]int, len(types))
	for i, zt := range types {
		if strings.IndexByte(zt.name, 0) >= 0 {
			return nil, fmt.Errorf("TZif: abbreviation %q contains a NUL", zt.name)
		}
		at, ok := seen[zt.name]
		if !ok {
			at = len(abbrev)
			seen[zt.name] = at
			abbrev = append(abbrev, zt.name...)
			abbrev = append(abbrev, 0)
			if len(abbrev) > maxAbbrevBytes {
				return nil, fmt.Errorf("TZif: abbreviations need more than %d abbreviation bytes", maxAbbrevBytes)
			}
		}
		index[i] = byte(at)
	}
	for i, tr := range trans {
		switch {
		case tr.typ == 0:
			return nil, fmt.Errorf("TZif: the transition at %d refers to type 0, which is reserved for the time before the first transition", tr.at)
		case tr.typ < 0 || tr.typ >= len(types):
			return nil, fmt.Errorf("TZif: the transition at %d refers to type %d of %d", tr.at, tr.typ, len(types))
		case i > 0 && tr.at <= trans[i-1].at:
			return nil, fmt.Errorf("TZif: transitions not in increasing order at %d", tr.at)
		}
	}

	header := func(b []byte, timecnt, typecnt, charcnt int) []byte {
		b = append(b, "TZif2"...)
		b = append(b, make([]byte, 15)...)
		// isutcnt, isstdcnt, leapcnt, timecnt, typecnt, charcnt.
		for _, n := range []int{0, 0, 0, timecnt, typecnt, charcnt} {
			b = appendUint32(b, uint32(n))
		}
		return b
	}
	size := 2*44 + 6 + 1 + len(trans)*9 + len(types)*6 + len(abbrev) + 2
	b := make([]byte, 0, size)
	// Version 1 block: one type (offset 0, standard time, abbreviation "").
	b = header(b, 0, 1, 1)
	b = append(b, 0, 0, 0, 0, 0, 0, 0)
	// Version 2 block.
	b = header(b, len(trans), len(types), len(abbrev))
	for _, tr := range trans {
		b = appendUint64(b, uint64(tr.at))
	}
	for _, tr := range trans {
		b = append(b, byte(tr.typ))
	}
	for i, zt := range types {
		b = appendUint32(b, uint32(int32(zt.offset)))
		dst := byte(0)
		if zt.isDST {
			dst = 1
		}
		b = append(b, dst, index[i])
	}
	b = append(b, abbrev...)
	// An empty footer.
	return append(b, '\n', '\n'), nil
}
