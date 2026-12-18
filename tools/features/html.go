package main

import (
	"bytes"
	_ "embed"
	"html/template"
)

const (
	repoBlob      = "https://github.com/kentonium3/rrule-go/blob/main/"
	repoTree      = "https://github.com/kentonium3/rrule-go/tree/main/"
	dataURL       = repoBlob + "docs/features.json"
	probesTreeURL = repoTree + "tools/features/probe"
)

//go:embed page.html.tmpl
var pageSource string

type planView struct{ URL, Label, Note string }

func renderHTML(doc *Doc) ([]byte, error) {
	funcs := template.FuncMap{
		"word": func(s string) string { return statusWord[s] },
		"plan": func(r Row) *planView {
			v := &planView{Note: r.PlanNote}
			switch r.Planned {
			case "":
				return nil
			case "exploratory":
				v.Label = "Exploratory"
			case "none":
				v.Label = "Not planned"
			default:
				m, _ := doc.milestone(r.Planned)
				v.Label, v.URL = m.Key, milestoneURL+itoa(m.Number)
			}
			return v
		},
	}
	t, err := template.New("page").Funcs(funcs).Parse(pageSource)
	if err != nil {
		return nil, err
	}
	if _, err := t.Parse(siteSource); err != nil {
		return nil, err
	}
	data := struct {
		*Doc
		Tallies                        []tally
		Plans                          []planGroup
		Further                        []Row
		RoadmapURL, ProbesURL, DataURL string
	}{doc, doc.tallies(), doc.plans(), doc.further(), roadmapURL, probesTreeURL, dataURL}
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
