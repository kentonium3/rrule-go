package rrule

import (
	"fmt"
	"strings"
)

// vtzSource is one VTIMEZONE block as read: its lines, from BEGIN:VTIMEZONE
// to END:VTIMEZONE inclusive (with its observances' BEGIN and END lines), and
// the 1-based line number of its BEGIN, for error text. lines is a subslice of
// the input given to splitComponents.
type vtzSource struct {
	lines []string
	line  int
}

// isDelimiter reports whether line is a component delimiter: after leading
// white space, a name that is BEGIN or END in any ASCII letter case,
// immediately followed by ':' or ';'. It allocates nothing and does not look
// past the name, so non-delimiter lines, malformed ones included, are left
// for the property parser.
func isDelimiter(line string) bool {
	if len(line) > 0 && (line[0] <= ' ' || line[0] >= 0x80) {
		// splitContentLine trims white space before reading the name.
		line = strings.TrimSpace(line)
	}
	var n int
	switch {
	case len(line) > 5 && foldEqual(line[:5], "BEGIN"):
		n = 5
	case len(line) > 3 && foldEqual(line[:3], "END"):
		n = 3
	default:
		return false
	}
	return line[n] == ':' || line[n] == ';'
}

// foldEqual reports whether s equals upper, an upper-case ASCII word, when
// ASCII letters in s are upper-cased.
func foldEqual(s, upper string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c != upper[i] {
			return false
		}
	}
	return true
}

// isEventComponent reports whether name is a component whose properties can
// form a rule or set: VEVENT, VTODO or VJOURNAL.
func isEventComponent(name string) bool {
	return name == "VEVENT" || name == "VTODO" || name == "VJOURNAL"
}

// isRuleProperty reports whether line is a DTSTART, RRULE, EXRULE, RDATE or
// EXDATE property. A malformed line is not.
func isRuleProperty(line string) (string, bool) {
	// Match the name first without copying, as isDelimiter does; only a line
	// that starts with a rule name is split, to check it is well formed.
	probe := line
	if len(probe) > 0 && (probe[0] <= ' ' || probe[0] >= 0x80) {
		probe = strings.TrimSpace(probe)
	}
	candidate := false
	for _, k := range [...]string{"DTSTART", "RRULE", "EXRULE", "RDATE", "EXDATE"} {
		if len(probe) > len(k) && foldEqual(probe[:len(k)], k) && (probe[len(k)] == ':' || probe[len(k)] == ';') {
			candidate = true
			break
		}
	}
	if !candidate {
		return "", false
	}
	name, _, err := splitContentLine(line)
	if err != nil {
		return "", false
	}
	switch name {
	case "DTSTART", "RRULE", "EXRULE", "RDATE", "EXDATE":
		return name, true
	}
	return "", false
}

// openComponent is one entry of the structural pass's stack.
type openComponent struct {
	name string
	line int // 1-based line number of its BEGIN
}

// splitComponents separates the candidate component's property lines from
// nested components, given content lines after unfolding.
//
// Without a BEGIN or END line (see isDelimiter) it returns lines itself, nil
// zones, an empty candidate and no error, allocating nothing; such text is
// read exactly as before.
//
// Otherwise it walks the lines once. BEGIN and END must match and nest;
// component names compare after ASCII upper-casing, and parameters on BEGIN
// and END are ignored. Zone-free nesting has no depth limit. It returns:
//
//   - props: the candidate component's property lines in source order,
//     without the candidate's own BEGIN and END and without any nested
//     component's lines. White-space-only lines outside the candidate are
//     dropped.
//   - zones: every VTIMEZONE block in source order. A VTIMEZONE may appear at
//     top level or directly inside the VCALENDAR; anywhere else it is an
//     error. Inside it only STANDARD and DAYLIGHT may nest, one level deep.
//     Its contents are not otherwise checked here.
//   - candidate: which component props come from. "" means bare properties
//     outside every component (or no properties at all); "VCALENDAR" means
//     the single VCALENDAR's own properties, when it holds no event
//     component; "VEVENT", "VTODO" or "VJOURNAL" means that event component,
//     at top level or directly inside the VCALENDAR.
//
// Lines of any other component (VALARM, X- components and so on) are skipped.
// Once an event component exists, the VCALENDAR's own properties are ignored,
// unless one is a DTSTART, RRULE, EXRULE, RDATE or EXDATE line.
//
// Errors, which name the lines involved, are: an unmatched END; a BEGIN with
// no END; an END whose name does not match its BEGIN; a BEGIN with no
// component name; a misplaced VTIMEZONE or a component nested in one other
// than STANDARD or DAYLIGHT; and more than one candidate component (two event
// components, two VCALENDARs, bare properties beside a VCALENDAR or an event
// component, or VCALENDAR rule properties beside an event component).
func splitComponents(lines []string) (props []string, zones []vtzSource, candidate string, err error) {
	found := false
	for _, line := range lines {
		if isDelimiter(line) {
			found = true
			break
		}
	}
	if !found {
		return lines, nil, "", nil
	}

	var (
		stack     []openComponent
		bare      []string
		bareLine  int // first non-blank bare line, or 0
		calLine   int // BEGIN:VCALENDAR, or 0
		calProps  []string
		calRule   string // first rule property in the VCALENDAR's own lines
		calRuleAt int
		event     openComponent // the event component, if event.line > 0
		eventDone bool          // true once the event component is closed
		evProps   []string
		zoneStart int // index of the open VTIMEZONE's BEGIN, or -1
		zoneDepth int // stack depth of the open VTIMEZONE
		zoneBytes int // bytes of the open VTIMEZONE's lines so far
	)
	zoneStart = -1
	twoCandidates := func(a, b string) error {
		return fmt.Errorf("components: more than one candidate component: %s and %s", a, b)
	}
	for i, line := range lines {
		lineNo := i + 1
		if zoneStart >= 0 {
			// An open VTIMEZONE's size limits apply as it is read, before any
			// of its delimiters is folded or copied.
			if err := zoneSizeCheck(zoneStart+1, lineNo, line, &zoneBytes); err != nil {
				return nil, nil, "", err
			}
		}
		if !isDelimiter(line) {
			blank := strings.TrimSpace(line) == ""
			switch {
			case zoneStart >= 0:
				// Kept in the zone block, which is a subslice.
			case len(stack) == 0:
				bare = append(bare, line)
				if !blank && bareLine == 0 {
					bareLine = lineNo
				}
			case event.line > 0 && !eventDone && len(stack) > 0 && stack[len(stack)-1] == event:
				evProps = append(evProps, line)
			case len(stack) == 1 && stack[0].name == "VCALENDAR":
				calProps = append(calProps, line)
				if name, ok := isRuleProperty(line); ok && calRuleAt == 0 {
					calRule, calRuleAt = name, lineNo
				}
			}
			continue
		}

		delim, rest, err := splitContentLine(line)
		if err != nil {
			return nil, nil, "", fmt.Errorf("components: line %d: %v", lineNo, err)
		}
		value, hasColon, err := propertyValue(rest)
		if err != nil {
			return nil, nil, "", fmt.Errorf("components: %s at line %d: %v", delim, lineNo, err)
		}
		trimmed := strings.TrimSpace(value)
		if len(trimmed) > maxZoneLine {
			// Checked before the name is copied or quoted in an error.
			return nil, nil, "", fmt.Errorf("components: %s at line %d: component name longer than %d bytes", delim, lineNo, maxZoneLine)
		}
		name := componentName(trimmed)
		if !hasColon || name == "" {
			return nil, nil, "", fmt.Errorf("components: %s at line %d has no component name", delim, lineNo)
		}

		if delim == "END" {
			if len(stack) == 0 {
				return nil, nil, "", fmt.Errorf("components: unmatched END:%s at line %d", name, lineNo)
			}
			top := stack[len(stack)-1]
			if !asciiEqualFold(top.name, name) {
				return nil, nil, "", fmt.Errorf("components: END:%s at line %d does not match BEGIN:%s at line %d",
					name, lineNo, top.name, top.line)
			}
			stack = stack[:len(stack)-1]
			if top == event {
				eventDone = true
			}
			if zoneStart >= 0 && len(stack) == zoneDepth {
				zones = append(zones, vtzSource{lines: lines[zoneStart : i+1], line: zoneStart + 1})
				zoneStart = -1
			}
			continue
		}

		// BEGIN.
		opened := openComponent{name: name, line: lineNo}
		var parent openComponent
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		atTop := len(stack) == 0 || (len(stack) == 1 && parent.name == "VCALENDAR")
		switch {
		case zoneStart >= 0:
			if len(stack) != zoneDepth+1 || (name != "STANDARD" && name != "DAYLIGHT") {
				return nil, nil, "", fmt.Errorf("components: BEGIN:%s at line %d is not allowed inside BEGIN:%s at line %d",
					name, lineNo, parent.name, parent.line)
			}
		case name == "VTIMEZONE":
			if len(zones) == maxVTimezones {
				// The count limit, enforced here so the zones are never all
				// collected; compileZones reports the same error.
				return nil, nil, "", tooManyZones(lineNo)
			}
			if !atTop {
				return nil, nil, "", fmt.Errorf("components: BEGIN:VTIMEZONE at line %d is not allowed inside BEGIN:%s at line %d",
					lineNo, parent.name, parent.line)
			}
			zoneStart, zoneDepth, zoneBytes = i, len(stack), 0
			if err := zoneSizeCheck(lineNo, lineNo, line, &zoneBytes); err != nil {
				return nil, nil, "", err
			}
		case name == "VCALENDAR" && len(stack) == 0:
			if calLine > 0 {
				return nil, nil, "", twoCandidates(
					fmt.Sprintf("BEGIN:VCALENDAR at line %d", calLine),
					fmt.Sprintf("BEGIN:VCALENDAR at line %d", lineNo))
			}
			calLine = lineNo
		case isEventComponent(name) && atTop:
			if event.line > 0 {
				return nil, nil, "", twoCandidates(
					fmt.Sprintf("BEGIN:%s at line %d", event.name, event.line),
					fmt.Sprintf("BEGIN:%s at line %d", name, lineNo))
			}
			event = opened
		}
		stack = append(stack, opened)
	}
	if len(stack) > 0 {
		top := stack[len(stack)-1]
		return nil, nil, "", fmt.Errorf("components: unbalanced: BEGIN:%s at line %d has no END", top.name, top.line)
	}

	bareAt := func() string { return fmt.Sprintf("bare property at line %d", bareLine) }
	switch {
	case event.line > 0:
		eventAt := fmt.Sprintf("BEGIN:%s at line %d", event.name, event.line)
		if bareLine > 0 {
			return nil, nil, "", twoCandidates(bareAt(), eventAt)
		}
		if calRuleAt > 0 {
			return nil, nil, "", twoCandidates(
				fmt.Sprintf("%s at line %d in BEGIN:VCALENDAR at line %d", calRule, calRuleAt, calLine), eventAt)
		}
		if evProps == nil {
			evProps = []string{}
		}
		return evProps, zones, event.name, nil
	case calLine > 0:
		if bareLine > 0 {
			return nil, nil, "", twoCandidates(bareAt(), fmt.Sprintf("BEGIN:VCALENDAR at line %d", calLine))
		}
		if calProps == nil {
			calProps = []string{}
		}
		return calProps, zones, "VCALENDAR", nil
	}
	if bareLine == 0 {
		bare = []string{}
	}
	return bare, zones, "", nil
}

// zoneSizeCheck adds one line of the VTIMEZONE that begins at line begin to
// its byte count, and applies the per-line and per-VTIMEZONE size limits with
// the errors readVTimezone gives.
func zoneSizeCheck(begin, lineNo int, line string, total *int) error {
	if len(line) > maxZoneLine {
		return fmt.Errorf("VTIMEZONE (line %d): line %d is %d bytes, over the limit of %d bytes per line", begin, lineNo, len(line), maxZoneLine)
	}
	*total += len(line)
	if *total > maxZoneBytes {
		return fmt.Errorf("VTIMEZONE (line %d): more than %d bytes by line %d, over the limit of %d bytes per VTIMEZONE", begin, maxZoneBytes, lineNo, maxZoneBytes)
	}
	return nil
}

// knownComponents are the component names RFC 5545 and its extensions define.
// componentName returns these in upper case.
var knownComponents = []string{
	"VCALENDAR", "VEVENT", "VTODO", "VJOURNAL", "VFREEBUSY", "VTIMEZONE",
	"STANDARD", "DAYLIGHT", "VALARM", "VAVAILABILITY", "AVAILABLE",
	"VLOCATION", "VRESOURCE", "PARTICIPANT",
}

// componentName returns a component name for comparison without copying it:
// a known name in upper case, and any other name as written, which END
// matches with asciiEqualFold. Only known names are compared with constants.
func componentName(s string) string {
	for _, k := range knownComponents {
		if asciiEqualFold(s, k) {
			return k
		}
	}
	return s
}

// asciiEqualFold reports whether a and b are equal when ASCII letters are
// folded to one case; other bytes must match exactly.
func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'a' <= x && x <= 'z' {
			x -= 'a' - 'A'
		}
		if 'a' <= y && y <= 'z' {
			y -= 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}
