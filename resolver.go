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

// loadTZID returns the location a TZID value names. time.LoadLocation comes
// first; only a name it cannot load goes to the resolver, and nothing is
// cached. fromResolver reports that the resolver supplied the location. With
// no resolver, the error is time.LoadLocation's, as in earlier versions.
func loadTZID(name string, resolver TZIDResolver) (loc *time.Location, fromResolver bool, err error) {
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
