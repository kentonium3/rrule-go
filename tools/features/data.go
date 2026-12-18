package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const milestoneURL = "https://github.com/kentonium3/rrule-go/milestone/"

// Doc is the feature comparison in docs/features.json.
type Doc struct {
	Compared   Compared    `json:"compared"`
	Milestones []Milestone `json:"milestones"`
	Sections   []Section   `json:"sections"`
}

// Compared names what each column describes and when the rows were checked.
type Compared struct {
	RFC      string `json:"rfc"`
	Dateutil string `json:"dateutil"`
	RRuleGo  string `json:"rrulego"`
	Checked  string `json:"checked"`
}

// Milestone is a public milestone that a gap can be planned for.
type Milestone struct {
	Key    string `json:"key"`
	Number int    `json:"number"`
	Title  string `json:"title"`
}

// Section groups related rows.
type Section struct {
	Title string `json:"title"`
	Rows  []Row  `json:"rows"`
}

// Row is one feature.
type Row struct {
	Feature  string `json:"feature"`
	Detail   string `json:"detail,omitempty"`
	Kind     string `json:"kind"`
	RFC      string `json:"rfc"`
	Dateutil Cell   `json:"dateutil"`
	RRuleGo  Cell   `json:"rrulego"`
	Planned  string `json:"planned,omitempty"`
	PlanNote string `json:"planNote,omitempty"`
}

// Cell is one library's support for a feature.
type Cell struct {
	Status string `json:"status"`
	Note   string `json:"note,omitempty"`
	Basis  string `json:"basis,omitempty"`
}

var (
	kinds    = map[string]bool{"rfc": true, "rfc-other": true, "extension": true, "api": true}
	statuses = map[string]bool{"yes": true, "partial": true, "no": true, "na": true}
	dateRE   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	linkRE   = regexp.MustCompile(`(?i)://|\bwww\.`)
	keyRE    = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

// Gap reports whether rrule-go lacks the feature in whole or part.
func (r Row) Gap() bool { return r.RRuleGo.Status == "no" || r.RRuleGo.Status == "partial" }

// RFCGap reports a gap in a feature RFC 5545 requires or allows.
func (r Row) RFCGap() bool { return r.Gap() && r.Kind == "rfc" }

// load decodes and validates a comparison. Unknown fields and trailing data are errors.
func load(r io.Reader) (*Doc, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var doc Doc
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after the JSON object")
	}
	if err := validate(&doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

func validate(doc *Doc) error {
	var errs []string
	bad := func(format string, args ...interface{}) { errs = append(errs, fmt.Sprintf(format, args...)) }
	text := func(where, v string, required bool) {
		switch {
		case required && strings.TrimSpace(v) == "":
			bad("%s: must not be blank", where)
		case v != strings.TrimSpace(v):
			bad("%s: has leading or trailing space", where)
		case strings.ContainsAny(v, "\r\n"):
			bad("%s: must be one line", where)
		case linkRE.MatchString(v):
			bad("%s: must not contain a URL; GitHub would turn it into a link", where)
		}
	}
	c := doc.Compared
	text("compared.rfc", c.RFC, true)
	text("compared.dateutil", c.Dateutil, true)
	text("compared.rrulego", c.RRuleGo, true)
	if _, err := time.Parse("2006-01-02", c.Checked); err != nil || !dateRE.MatchString(c.Checked) {
		bad("compared.checked: want a real date as YYYY-MM-DD, got %q", c.Checked)
	}
	keys := map[string]bool{}
	numbers := map[int]bool{}
	used := map[string]bool{}
	for i, m := range doc.Milestones {
		where := fmt.Sprintf("milestones[%d]", i)
		if !keyRE.MatchString(m.Key) {
			bad("%s.key: want X.Y.Z, got %q", where, m.Key)
		}
		if keys[m.Key] {
			bad("%s.key: duplicate %q", where, m.Key)
		}
		keys[m.Key] = true
		if m.Number <= 0 {
			bad("%s.number: must be positive", where)
		}
		if numbers[m.Number] {
			bad("%s.number: duplicate %d", where, m.Number)
		}
		numbers[m.Number] = true
		text(where+".title", m.Title, true)
	}
	if len(doc.Sections) == 0 {
		bad("sections: none")
	}
	names := map[string]bool{}
	ids := map[string]string{}
	for i, s := range doc.Sections {
		where := fmt.Sprintf("sections[%d]", i)
		text(where+".title", s.Title, true)
		if len(s.Rows) == 0 {
			bad("%s: no rows", where)
		}
		for j, r := range s.Rows {
			rw := fmt.Sprintf("%s.rows[%d] (%s)", where, j, r.Feature)
			text(rw+".feature", r.Feature, true)
			if names[strings.ToLower(r.Feature)] {
				bad("%s: duplicate feature name", rw)
			}
			names[strings.ToLower(r.Feature)] = true
			switch id := r.ID(); {
			case id == "f-":
				bad("%s: feature name gives no row id; it needs a letter or digit", rw)
			case ids[id] != "":
				bad("%s: same row id %q as %q", rw, id, ids[id])
			default:
				ids[id] = r.Feature
			}
			text(rw+".detail", r.Detail, false)
			text(rw+".rfc", r.RFC, true)
			if !kinds[r.Kind] {
				bad("%s.kind: unknown %q", rw, r.Kind)
			}
			for _, lc := range []struct {
				name string
				c    Cell
			}{{"dateutil", r.Dateutil}, {"rrulego", r.RRuleGo}} {
				if !statuses[lc.c.Status] {
					bad("%s.%s.status: unknown %q", rw, lc.name, lc.c.Status)
				}
				text(rw+"."+lc.name+".note", lc.c.Note, false)
				if lc.c.Basis != "" && lc.c.Basis != "source" {
					bad("%s.%s.basis: only \"source\" is allowed, got %q", rw, lc.name, lc.c.Basis)
				}
			}
			text(rw+".planNote", r.PlanNote, false)
			switch {
			case r.Gap() && r.Planned == "":
				bad("%s: rrule-go is %s, so planned is required (a milestone, exploratory or none)", rw, r.RRuleGo.Status)
			case !r.Gap() && r.Planned != "":
				bad("%s: rrule-go is %s, so planned must be empty", rw, r.RRuleGo.Status)
			case r.Planned != "" && r.Planned != "exploratory" && r.Planned != "none" && !keys[r.Planned]:
				bad("%s.planned: %q is not a milestone key, exploratory or none", rw, r.Planned)
			}
			used[r.Planned] = true
			if r.PlanNote != "" && r.Planned == "" {
				bad("%s.planNote: set without planned", rw)
			}
		}
	}
	for _, m := range doc.Milestones {
		if keys[m.Key] && !used[m.Key] {
			bad("milestones: %s is not used by any row", m.Key)
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "\n"))
	}
	return nil
}

func (doc *Doc) milestone(key string) (Milestone, bool) {
	for _, m := range doc.Milestones {
		if m.Key == key {
			return m, true
		}
	}
	return Milestone{}, false
}

// planGroup is the gaps planned for one milestone, or exploratory, or none.
type planGroup struct {
	Key, Head, Rest, URL string
	Rows                 []Row
}

// Label is the group's heading as plain text.
func (g planGroup) Label() string { return g.Head + ": " + g.Rest }

// plans groups the gaps in milestone order, then exploratory, then none.
func (doc *Doc) plans() []planGroup {
	var groups []planGroup
	add := func(key, head, rest, url string) {
		g := planGroup{Key: key, Head: head, Rest: rest, URL: url}
		for _, s := range doc.Sections {
			for _, r := range s.Rows {
				if r.Gap() && r.Planned == key {
					g.Rows = append(g.Rows, r)
				}
			}
		}
		if len(g.Rows) > 0 {
			groups = append(groups, g)
		}
	}
	for _, m := range doc.Milestones {
		add(m.Key, m.Key, m.Title, milestoneURL+fmt.Sprint(m.Number))
	}
	add("exploratory", "Exploratory", "listed on the roadmap for feedback, not scheduled", "")
	add("none", "Not planned", "no milestone covers these", "")
	return groups
}

// further lists rows where rrule-go is supported and python-dateutil is not.
func (doc *Doc) further() []Row {
	var out []Row
	for _, s := range doc.Sections {
		for _, r := range s.Rows {
			if r.RRuleGo.Status == "yes" && (r.Dateutil.Status == "no" || r.Dateutil.Status == "partial") {
				out = append(out, r)
			}
		}
	}
	return out
}

// tally counts statuses for one library over the rows a predicate selects.
type tally struct {
	Label                  string
	Yes, Partial, No, NA   int
	Total                  int
	YesPct, PartPct, NoPct float64
	NAPct                  float64
}

func (doc *Doc) tally(label string, pick func(Row) bool, cell func(Row) Cell) tally {
	t := tally{Label: label}
	for _, s := range doc.Sections {
		for _, r := range s.Rows {
			if !pick(r) {
				continue
			}
			t.Total++
			switch cell(r).Status {
			case "yes":
				t.Yes++
			case "partial":
				t.Partial++
			case "no":
				t.No++
			case "na":
				t.NA++
			}
		}
	}
	if t.Total > 0 {
		pct := func(n int) float64 { return float64(n) * 100 / float64(t.Total) }
		t.YesPct, t.PartPct, t.NoPct, t.NAPct = pct(t.Yes), pct(t.Partial), pct(t.No), pct(t.NA)
	}
	return t
}

func (doc *Doc) tallies() []tally {
	rfc := func(r Row) bool { return r.Kind == "rfc" }
	other := func(r Row) bool { return r.Kind != "rfc" }
	du := func(r Row) Cell { return r.Dateutil }
	rg := func(r Row) Cell { return r.RRuleGo }
	return []tally{
		doc.tally("RFC 5545 features: python-dateutil", rfc, du),
		doc.tally("RFC 5545 features: rrule-go", rfc, rg),
		doc.tally("Other features: python-dateutil", other, du),
		doc.tally("Other features: rrule-go", other, rg),
	}
}
