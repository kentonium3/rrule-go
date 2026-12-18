package rrule

import (
	"time"
)

// civilFields is a wall-clock tuple, independent of Go's gap normalization.
type civilFields struct {
	year                      int
	month                     time.Month
	day, hour, minute, second int
}

func civilFromTime(t time.Time) civilFields {
	y, m, d := t.Date()
	h, n, s := t.Clock()
	return civilFields{y, m, d, h, n, s}
}
func (c civilFields) utc() time.Time {
	return time.Date(c.year, c.month, c.day, c.hour, c.minute, c.second, 0, time.UTC)
}
func (c civilFields) clock() int { return c.hour*3600 + c.minute*60 + c.second }

// readsBack reports whether local digits c, read in loc as RFC 5545 section
// 3.3.5 requires, give the instant t to the second. They do not when t is the
// second of two repeated local times, which local digits cannot name; a
// writer then writes t in UTC.
func (c civilFields) readsBack(loc *time.Location, t time.Time) bool {
	return c.explicit(loc).Equal(t.Truncate(time.Second))
}

// localReadsBack reports whether t's own local digits read back as t.
func localReadsBack(t time.Time) bool {
	return civilFromTime(t).readsBack(t.Location(), t)
}

// Parser descriptors are immutable. ROption copies can share them; replacing a
// part allocates a new container and never changes another copy's descriptor.
type timeForm uint8

const (
	timeFormDate timeForm = iota
	timeFormFloating
	timeFormUTC
	timeFormTZID
)

type parsedTime struct {
	form timeForm
	// hasTZID records that a TZID parameter was read; tzid is its value as
	// read, kept only when a TZIDResolver supplied the location. hasTZID is
	// declared next to form so that both share one word.
	hasTZID  bool
	nominal  civilFields
	location *time.Location
	snapshot time.Time
	tzid     string
	// period is the end of an RDATE value read as VALUE=PERIOD, and nil for
	// every other value (period.go).
	period *periodEnd
}
type parseMetadata struct{ dtstart, until *parsedTime }

func (p *parsedTime) valid(t time.Time) bool {
	return p != nil && t.Location() == p.location && t.Equal(p.snapshot)
}
func (o ROption) parsedStart() *parsedTime {
	if o.parse != nil && o.parse.dtstart.valid(o.Dtstart) {
		return o.parse.dtstart
	}
	return nil
}
func (o ROption) parsedUntil() *parsedTime {
	if o.parse != nil && o.parse.until.valid(o.Until) {
		return o.parse.until
	}
	return nil
}
func (o *ROption) setParsedStart(p *parsedTime) {
	until := o.parsedUntil()
	if p == nil && until == nil {
		o.parse = nil
		return
	}
	o.parse = &parseMetadata{dtstart: p, until: until}
}
func (o *ROption) setParsedUntil(p *parsedTime) {
	start := o.parsedStart()
	if start == nil && p == nil {
		o.parse = nil
		return
	}
	o.parse = &parseMetadata{dtstart: start, until: p}
}

// Modern DST transitions are separated by more than 72 hours, their offsets
// are within 24 hours of UTC, and their jumps are shorter than a day. Sampling
// the ends of this 72-hour window finds both offsets for any transition in the
// requested civil day. A binary search then locates its exact second. This is
// deliberately bounded, not a claim to handle every historical discontinuity.
// The profile belongs to an iterator/day, never a global timezone cache.
type civilDay struct {
	year             int
	month            time.Month
	day              int
	location         *time.Location
	midnight         int64
	before, after    int
	gapStart, gapEnd int
}

func newCivilDay(year int, month time.Month, day int, loc *time.Location) civilDay {
	midnight := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	year, month, day = midnight.Date()
	p := civilDay{year: year, month: month, day: day, location: loc, midnight: midnight.Unix()}
	if loc == time.UTC {
		return p
	}
	low, high := p.midnight-86400, p.midnight+2*86400
	_, p.before = time.Unix(low, 0).In(loc).Zone()
	_, p.after = time.Unix(high, 0).In(loc).Zone()
	if p.before == p.after {
		return p
	}
	for high-low > 1 {
		mid := low + (high-low)/2
		_, off := time.Unix(mid, 0).In(loc).Zone()
		if off == p.before {
			low = mid
		} else {
			high = mid
		}
	}
	if p.after > p.before {
		p.gapStart = int(high + int64(p.before) - p.midnight)
		p.gapEnd = int(high + int64(p.after) - p.midnight)
		if p.gapStart < 0 {
			p.gapStart = 0
		}
		if p.gapEnd > 86400 {
			p.gapEnd = 86400
		}
		if p.gapEnd < p.gapStart {
			p.gapEnd = p.gapStart
		}
	}
	return p
}
func (p civilDay) fields(clock int) civilFields {
	return civilFields{p.year, p.month, p.day, clock / 3600, clock / 60 % 60, clock % 60}
}

// resolve returns the instant of a civil clock on this day. A repeated clock
// is its first occurrence. A clock in a spring-forward gap does not exist; it
// uses the UTC offset before the gap and reports shifted (RFC 5545 section
// 3.3.5, Erratum 4271). A shifted instant can be later than nominal clocks
// that follow it, so callers must order it before emitting.
func (p civilDay) resolve(clock int) (t time.Time, shifted bool) {
	nominal := p.midnight + int64(clock)
	first := time.Unix(nominal-int64(p.before), 0).In(p.location)
	if p.before == p.after {
		return first, civilFromTime(first) != p.fields(clock)
	}
	second := time.Unix(nominal-int64(p.after), 0).In(p.location)
	want := p.fields(clock)
	validFirst, validSecond := civilFromTime(first) == want, civilFromTime(second) == want
	if validFirst && (!validSecond || first.Before(second)) {
		return first, false
	}
	if validSecond {
		return second, false
	}
	return first, true
}
func (c civilFields) explicit(loc *time.Location) time.Time {
	t, _ := newCivilDay(c.year, c.month, c.day, loc).resolve(c.clock())
	return t
}

// nominalClock is the clock of a timeset entry in seconds. Timeset entries are
// UTC times, so the clock is the Unix time modulo one day; this avoids the
// calendar decomposition of Time.Clock on dense timesets.
func nominalClock(t time.Time) int {
	s := t.Unix() % 86400
	if s < 0 {
		s += 86400
	}
	return int(s)
}

// rankSegment is one run of a BYSETPOS period's rank space, in instant order.
// A regular run maps ranks to timeset indexes [lo, hi) of one day. A gap
// window lists the distinct instants near a spring-forward gap explicitly.
type rankSegment struct {
	profile, next civilDay // next: the following day, when the window reaches it
	lo, hi        int
	window        []windowRank
}

// windowRank is one distinct instant in a gap window. virtual orders the
// window: midnight + virtual − before is the instant, for a gap clock and for
// the nominal clock that resolves to the same instant.
type windowRank struct {
	virtual, clock int32 // seconds; virtual < 2 days, so int32 keeps the list compact
	onNext         bool
}

func (s rankSegment) count() int {
	if s.window != nil {
		return len(s.window)
	}
	return s.hi - s.lo
}

// civilCandidate keeps an explicitly supplied DTSTART authoritative, including
// a later-fold instant; a gap anchor equals its resolved instant.
func (r *RRule) civilCandidate(p civilDay, clock int) (t time.Time, shifted bool) {
	if p.fields(clock) == r.anchor {
		return r.dtstart, clock >= p.gapStart && clock < p.gapEnd
	}
	return p.resolve(clock)
}
