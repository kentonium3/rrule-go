// 2017-2022, Teambition. All rights reserved.

package rrule

import (
	"errors"
	"time"
)

// ErrNonConformingRule is wrapped by errors from the conformance checks that
// Parser{Lenient: true} skips: rule text that RFC 5545 section 3.3.10 forbids
// and that earlier versions accepted, and an RRULE line in set text with no
// colon before its value (section 3.1). Errors earlier versions already returned
// keep their text and do not wrap it, and neither do the value-range errors
// that ROption and the StrToROption functions now report (they keep NewRRule's
// text). It reports the first such fault; other faults in the same text, such
// as a later invalid line in a set, can still make Parser{Lenient: true} fail.
// Test with errors.Is.
var ErrNonConformingRule = errors.New("rule does not conform to RFC 5545")

// Parser parses RFC 5545 rule text. The zero value rejects rule forms RFC 5545
// forbids, as the StrTo* parse functions do. A Parser holds no state and is safe for
// concurrent use if its Resolver is.
//
// Since v1.12.0, Parser has a Resolver field, so unkeyed literals such as
// Parser{true} no longer compile; keyed literals such as Parser{Lenient: true}
// are unaffected.
type Parser struct {
	// Lenient accepts every rule form that v1.10.0 accepted and evaluates it
	// as v1.10.0 did, so stored rules can be loaded and migrated. Since
	// v1.12.0 three RFC 5545 rules apply in both modes: with a DATE DTSTART,
	// BYHOUR, BYMINUTE and BYSECOND have no effect; a DATE EXDATE without a
	// TZID excludes every occurrence on its date; and a line that starts with a
	// space or tab continues the line before, even one the parser ignores.
	// RDATE and EXDATE date-times in a daylight-saving gap or fold resolve as
	// RFC 5545 section 3.3.5 requires, as DTSTART does.
	Lenient bool

	// Resolver, if set, maps TZID values that time.LoadLocation cannot load.
	// Values that load are never passed to it, and neither are values that a
	// VTIMEZONE component in the parsed text defines: the text's definition
	// comes first. Output writes the TZID as read,
	// so text printed from a resolved set parses back with the same resolver.
	// Comparing two Parsers whose Resolvers hold a non-comparable type (such as
	// a TZIDResolverFunc) panics, as for any interface comparison.
	Resolver TZIDResolver
}

// ROption parses rule text into options, as StrToROptionInLocation does. Local
// times in the text (such as UNTIL) are read in loc.
func (p Parser) ROption(rfcString string, loc *time.Location) (*ROption, error) {
	return strToROption(rfcString, loc, nil, p.config())
}

// RRule parses rule text into an RRule, as StrToRRule does.
func (p Parser) RRule(rfcString string) (*RRule, error) {
	option, err := p.ROption(rfcString, time.UTC)
	if err != nil {
		return nil, err
	}
	return NewRRule(*option)
}

// RRuleSet parses a newline-separated rule set, as StrToRRuleSet does.
func (p Parser) RRuleSet(s string) (*Set, error) {
	lines := trimmedLines(s)
	if len(lines) == 1 && lines[0] == "" {
		return nil, errors.New("empty string")
	}
	return strSliceToRRuleSet(lines, time.UTC, p.config())
}

// RRuleSetFromLines parses a rule set given as lines, as StrSliceToRRuleSetInLoc
// does. Local times without a time zone are read in defaultLoc.
func (p Parser) RRuleSetFromLines(ss []string, defaultLoc *time.Location) (*Set, error) {
	return strSliceToRRuleSet(elementLines(ss), defaultLoc, p.config())
}

// config is the Parser's settings as the parse functions take them.
func (p Parser) config() parseConfig {
	return parseConfig{lenient: p.Lenient, resolver: p.Resolver}
}

// conformanceError reports a rule form RFC 5545 section 3.3.10 forbids.
// conformanceError names the RFC 5545 section a rule breaks: 3.3.10 unless
// section is set.
type conformanceError struct{ msg, section string }

func (e *conformanceError) Error() string {
	section := e.section
	if section == "" {
		section = "3.3.10"
	}
	return e.msg + " (RFC 5545 section " + section + ")"
}
func (e *conformanceError) Unwrap() error { return ErrNonConformingRule }
