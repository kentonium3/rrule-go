package main

import (
	"bytes"
	"fmt"
	"strings"
)

const (
	pagesURL   = "https://kentonium3.github.io/rrule-go/"
	roadmapURL = "https://github.com/kentonium3/rrule-go/blob/main/ROADMAP.md"
	probesPath = "../tools/features/probe/"
)

var statusWord = map[string]string{"yes": "Yes", "partial": "Partial", "no": "No", "na": "n/a"}

// mdEscape makes data plain text inside a markdown table cell.
var mdEscaper = strings.NewReplacer(
	`\`, `\\`, "|", `\|`, "<", "&lt;", ">", "&gt;", "&", "&amp;",
	"*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "`", "\\`", "#", `\#`,
	"~", `\~`, "$", `\$`, "@", `\@`, ":", `\:`,
)

func md(s string) string { return mdEscaper.Replace(s) }

func mdCell(c Cell) string {
	s := statusWord[c.Status]
	if c.Note != "" {
		s += ": " + md(c.Note)
	}
	if c.Basis == "source" {
		s += " (from source, not run)"
	}
	return s
}

func mdPlan(doc *Doc, r Row) string {
	var s string
	switch r.Planned {
	case "":
		return ""
	case "exploratory":
		s = "Exploratory"
	case "none":
		s = "Not planned"
	default:
		m, _ := doc.milestone(r.Planned)
		s = fmt.Sprintf("[%s](%s%d)", m.Key, milestoneURL, m.Number)
	}
	if r.PlanNote != "" {
		s += ", " + md(r.PlanNote)
	}
	return s
}

func renderMarkdown(doc *Doc) []byte {
	var b bytes.Buffer
	c := doc.Compared
	fmt.Fprintf(&b, "<!-- Generated from docs/features.json by `go run ./tools/features generate`. Edit the JSON, not this file. -->\n\n")
	fmt.Fprintf(&b, "# Feature comparison\n\n")
	fmt.Fprintf(&b, "How rrule-go compares with %s and %s, feature by feature. rrule-go began as a partial port of the rrule module from python-dateutil, the popular Python library, so dateutil shows what many users expect; %s remains the authority on behavior. Each rrule-go gap names its milestone, or says it is exploratory or not planned; the [roadmap](%s) describes the milestones. An [interactive version](%s) adds filters and coverage counts.\n\n",
		md(c.RFC), md(c.Dateutil), md(c.RFC), roadmapURL, pagesURL)
	fmt.Fprintf(&b, "Compared: %s, %s and %s, checked on %s. Changes after %s are not reflected until the next check. The inputs used are in [tools/features/probe](%s).\n\n",
		md(c.RFC), md(c.Dateutil), md(c.RRuleGo), c.Checked, md(c.RRuleGo), probesPath)

	fmt.Fprintf(&b, "## Gaps in rrule-go by milestone\n\n")
	for _, g := range doc.plans() {
		label := md(g.Head) + ": " + md(g.Rest)
		if g.URL != "" {
			label = fmt.Sprintf("[%s](%s)", label, g.URL)
		}
		fmt.Fprintf(&b, "- **%s:** ", label)
		var names []string
		for _, r := range g.Rows {
			n := md(r.Feature)
			if r.PlanNote != "" {
				n += " (" + md(r.PlanNote) + ")"
			}
			names = append(names, n)
		}
		fmt.Fprintf(&b, "%s.\n", strings.Join(names, "; "))
	}
	if further := doc.further(); len(further) > 0 {
		fmt.Fprintf(&b, "\n## Where rrule-go goes further than python-dateutil\n\n")
		for _, r := range further {
			fmt.Fprintf(&b, "- %s", md(r.Feature))
			if r.Dateutil.Note != "" {
				fmt.Fprintf(&b, ". python-dateutil: %s", md(r.Dateutil.Note))
			}
			fmt.Fprintf(&b, ".\n")
		}
	}
	for _, s := range doc.Sections {
		fmt.Fprintf(&b, "\n## %s\n\n", md(s.Title))
		fmt.Fprintf(&b, "| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |\n| --- | --- | --- | --- | --- |\n")
		for _, r := range s.Rows {
			f := md(r.Feature)
			if r.Detail != "" {
				f += "<br>" + md(r.Detail)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", f, md(r.RFC), mdCell(r.Dateutil), mdCell(r.RRuleGo), mdPlan(doc, r))
		}
	}
	return b.Bytes()
}
