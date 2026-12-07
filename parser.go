// 2017-2022, Teambition. All rights reserved.

package rrule

import (
	"errors"
	"strings"
	"time"
)

// ErrNonConformingRule is wrapped by errors from the conformance checks that
// Parser{Lenient: true} skips: rule text that RFC 5545 section 3.3.10 forbids
// and that earlier versions accepted. Errors earlier versions already returned
// keep their text and do not wrap it, and neither do the value-range errors
// that ROption and the StrToROption functions now report (they keep NewRRule's
// text). It reports the first such fault; other faults in the same text, such
// as a later invalid line in a set, can still make Parser{Lenient: true} fail.
// Test with errors.Is.
var ErrNonConformingRule = errors.New("rule does not conform to RFC 5545")

// Parser parses RFC 5545 rule text. The zero value rejects rule forms RFC 5545
// forbids, as the StrTo* parse functions do. A Parser holds no state and is safe for
// concurrent use.
type Parser struct {
	// Lenient accepts every rule form that v1.10.0 accepted and evaluates it
	// exactly as v1.10.0 did, so stored rules can be loaded and migrated.
	Lenient bool
}

// ROption parses rule text into options, as StrToROptionInLocation does. Local
// times in the text (such as UNTIL) are read in loc.
func (p Parser) ROption(rfcString string, loc *time.Location) (*ROption, error) {
	return strToROption(rfcString, loc, nil, p.Lenient)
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
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("empty string")
	}
	return p.RRuleSetFromLines(strings.Split(s, "\n"), time.UTC)
}

// RRuleSetFromLines parses a rule set given as lines, as StrSliceToRRuleSetInLoc
// does. Local times without a time zone are read in defaultLoc.
func (p Parser) RRuleSetFromLines(ss []string, defaultLoc *time.Location) (*Set, error) {
	return strSliceToRRuleSet(ss, defaultLoc, p.Lenient)
}

// conformanceError reports a rule form RFC 5545 section 3.3.10 forbids.
type conformanceError struct{ msg string }

func (e *conformanceError) Error() string { return e.msg + " (RFC 5545 section 3.3.10)" }
func (e *conformanceError) Unwrap() error { return ErrNonConformingRule }
