package rrule

import (
	"fmt"
	"time"
)

// TZIDResolver maps a TZID parameter value that time.LoadLocation cannot load
// to a location. ResolveTZID is called only after time.LoadLocation(name) fails,
// once for each TZID value read, possibly from several goroutines at once if the
// Parser is shared. The name is the TZID value as read, unquoted, in its
// original case.
type TZIDResolver interface {
	ResolveTZID(name string) (*time.Location, error)
}

// TZIDResolverFunc adapts a function to TZIDResolver.
type TZIDResolverFunc func(name string) (*time.Location, error)

// ResolveTZID calls f(name).
func (f TZIDResolverFunc) ResolveTZID(name string) (*time.Location, error) { return f(name) }

// zoneTable is the resolver a parse uses when its text defines zones in
// VTIMEZONE components: the parse's own compiled locations, keyed by exact
// TZID, then the Parser's resolver. It lives for one parse and is never
// shared, so concurrent parses that define one name differently never mix.
type zoneTable struct {
	zones map[string]*time.Location
	next  TZIDResolver
}

// ResolveTZID satisfies TZIDResolver, so a zoneTable can travel where the
// Parser's resolver does. loadTZID reads the table itself and never calls it.
func (z zoneTable) ResolveTZID(name string) (*time.Location, error) {
	loc, _, err := loadTZID(name, z)
	return loc, err
}

// withZones returns the resolver for a parse whose text defines zones: the
// compiled zones first, then resolver. With no zones it returns resolver.
func withZones(zones map[string]*time.Location, resolver TZIDResolver) TZIDResolver {
	if len(zones) == 0 {
		return resolver
	}
	return zoneTable{zones: zones, next: resolver}
}

// loadTZID returns the location a TZID value names. A name the parsed text
// defines in a VTIMEZONE (a zoneTable) comes first, even one that
// time.LoadLocation can load (RFC 5545 section 3.2.19), and is reported as
// fromResolver so output writes the TZID as read. Otherwise
// time.LoadLocation comes first; only a name it cannot load goes to the
// resolver, and nothing is cached. fromResolver reports that the resolver
// supplied the location. With no resolver, the error is time.LoadLocation's,
// as in earlier versions.
func loadTZID(name string, resolver TZIDResolver) (loc *time.Location, fromResolver bool, err error) {
	if table, ok := resolver.(zoneTable); ok {
		if loc := table.zones[name]; loc != nil {
			return loc, true, nil
		}
		resolver = table.next
	}
	loc, err = parseTZID(name)
	if err == nil || resolver == nil || name == "" {
		return loc, false, err
	}
	resolved, rerr := resolver.ResolveTZID(name)
	if rerr != nil {
		return nil, false, fmt.Errorf("TZID %q: %v; resolver: %v", name, err, rerr)
	}
	if resolved == nil {
		return nil, false, fmt.Errorf("TZID %q: resolver returned no location", name)
	}
	return resolved, true, nil
}

// tzidParam writes a TZID parameter value, quoted when it contains a
// character that would otherwise end the parameter or the value list.
func tzidParam(name string) string {
	for i := 0; i < len(name); i++ {
		switch name[i] {
		case ';', ':', ',':
			return `"` + name + `"`
		}
	}
	return name
}
