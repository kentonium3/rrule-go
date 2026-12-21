package main

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// roadmapBase is a minimal roadmap that matches the milestones in base.
const roadmapBase = `# Fixture roadmap

Intro with a [repository link](features.md).

## Milestones

| Milestone | Theme | Planned content | Status |
| --- | --- | --- | --- |
| [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6) | Calendar text | Fold lines. | Next |

## Feedback

Open an [issue](https://github.com/kentonium3/rrule-go/issues).
`

const repoRoot = "../.."

func committed(t *testing.T) (*Doc, []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot, "docs", "features.json"))
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(repoRoot, "ROADMAP.md"))
	if err != nil {
		t.Fatal(err)
	}
	return mustLoad(t, string(data)), src
}

func renderRoadmapSource(t *testing.T, doc *Doc, src []byte) string {
	t.Helper()
	rm, err := loadRoadmap(src, "ROADMAP.md", repoRoot, doc)
	if err != nil {
		t.Fatalf("loadRoadmap: %v", err)
	}
	page, err := renderRoadmapHTML(rm)
	if err != nil {
		t.Fatalf("renderRoadmapHTML: %v", err)
	}
	return string(page)
}

func TestRoadmapRender(t *testing.T) {
	doc, src := committed(t)
	page := renderRoadmapSource(t, doc, src)

	cards := regexp.MustCompile(`(?s)<article class="card".*?</article>`).FindAllString(page, -1)
	if len(cards) != 6 {
		t.Fatalf("got %d milestone cards, want 6", len(cards))
	}
	for i, want := range []struct{ key, num, status string }{
		{"2.0.0", "3", "Proposed"},
		{"2.1.0", "11", "Proposed"},
		{"2.2.0", "12", "Proposed"},
		{"2.3.0", "13", "Proposed"},
		{"2.4.0", "14", "Proposed"},
		{"2.5.0", "10", "Proposed"},
	} {
		link := `<a href="https://github.com/kentonium3/rrule-go/milestone/` + want.num + `">` + want.key + `</a>`
		if !strings.Contains(cards[i], link) {
			t.Errorf("card %d lacks %s", i, link)
		}
		if !strings.Contains(cards[i], `<span class="status">`+want.status+`</span>`) {
			t.Errorf("card %d lacks status %q", i, want.status)
		}
	}

	for _, m := range regexp.MustCompile(`(?m)^(##+) (.+)$`).FindAllStringSubmatch(string(src), -1) {
		tag := "h" + itoa(len(m[1]))
		if !strings.Contains(page, ">"+html.EscapeString(m[2])+"</"+tag+">") {
			t.Errorf("page lacks heading %s %q", tag, m[2])
		}
	}
	for _, h := range []string{"Needs design before scheduling", "Feedback", "Released"} {
		if !strings.Contains(page, ">"+h+"</h2>") {
			t.Errorf("page lacks section %q", h)
		}
	}
	if !strings.Contains(page, "<strong>Not planned:</strong>") {
		t.Error("the Not planned paragraph lost its bold label")
	}

	expl := regexp.MustCompile(`(?s)<section class="band" id="s-exploratory">.*?</section>`).FindString(page)
	if expl == "" {
		t.Fatal("no Exploratory section")
	}
	for _, c := range []string{"Calendar arithmetic like dateutil", "Standalone Easter calculations", "Broader ISO 8601 parsing"} {
		if !strings.Contains(expl, c) {
			t.Errorf("Exploratory table lost row %q", c)
		}
	}
	if n := strings.Count(expl, "<tr>"); n != 4 {
		t.Errorf("Exploratory table has %d rows with the header, want 4", n)
	}

	for _, want := range []string{
		`href="https://github.com/kentonium3/rrule-go/blob/main/docs/features.md"`,
		`<a href="https://dateutil.readthedocs.io/en/stable/relativedelta.html"><code>relativedelta</code></a>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if strings.Contains(page, "<script") {
		t.Error("the roadmap page carries a script")
	}

	t.Run("status follows the source", func(t *testing.T) {
		// The first milestone row's status, whatever it is, becomes In progress.
		row := regexp.MustCompile(`(?m)^(\| \[\d+\.\d+\.\d+\]\(.*\| )([^|]+?)( \|)$`)
		m := row.FindSubmatchIndex(src)
		if m == nil {
			t.Fatal("fixture has no milestone row")
		}
		old := string(src[m[4]:m[5]])
		changed := append(append(append([]byte{}, src[:m[4]]...), "In progress"...), src[m[5]:]...)
		p := renderRoadmapSource(t, doc, changed)
		first := regexp.MustCompile(`(?s)<article class="card".*?</article>`).FindString(p)
		if !strings.Contains(first, `<span class="status">In progress</span>`) || strings.Contains(first, `<span class="status">`+old+`</span>`) {
			t.Errorf("card status does not follow the source (was %q)", old)
		}
	})

	t.Run("code is text", func(t *testing.T) {
		evil := "\nCode `<script>\"q\" & 'a'</script>` and [`<b>&amp;`](https://www.rfc-editor.org/rfc/rfc5545.html) here.\n"
		p := renderRoadmapSource(t, doc, append(append([]byte{}, src...), evil...))
		for _, want := range []string{
			`<code>&lt;script&gt;&#34;q&#34; &amp; &#39;a&#39;&lt;/script&gt;</code>`,
			`<a href="https://www.rfc-editor.org/rfc/rfc5545.html"><code>&lt;b&gt;&amp;amp;</code></a>`,
		} {
			if !strings.Contains(p, want) {
				t.Errorf("page lacks %s", want)
			}
		}
		if strings.Contains(p, "<script>") || strings.Contains(p, "<b>") {
			t.Error("code rendered as markup")
		}
	})
}

func TestRoadmapLinks(t *testing.T) {
	_, src := committed(t)
	links := regexp.MustCompile(`\]\(([^()\s]+)\)`).FindAllStringSubmatch(string(src), -1)
	if len(links) < 20 {
		t.Fatalf("found only %d links in ROADMAP.md", len(links))
	}
	for _, l := range links {
		if _, err := checkLink(l[1], repoRoot); err != nil {
			t.Errorf("rejected %q: %v", l[1], err)
		}
	}
	for dest, want := range map[string]string{
		"CHANGELOG.md":                           repoBlob + "CHANGELOG.md",
		"docs/features.md#data-rules":            repoBlob + "docs/features.md#data-rules",
		"https://github.com/dateutil/dateutil":   "https://github.com/dateutil/dateutil",
		"https://kentonium3.github.io/rrule-go/": "https://kentonium3.github.io/rrule-go/",
	} {
		got, err := checkLink(dest, repoRoot)
		if err != nil || got != want {
			t.Errorf("checkLink(%q) = %q, %v; want %q", dest, got, err, want)
		}
	}
	for _, bad := range []string{
		"",
		"javascript:alert(1)",
		"JavaScript:alert(1)",
		"data:text/html,x",
		"mailto:x@example.com",
		"http://github.com/kentonium3/rrule-go",
		"HTTPS://github.com/kentonium3/rrule-go",
		"//github.com/kentonium3/rrule-go",
		"https://user@github.com/kentonium3/rrule-go",
		"https://github.com:443/kentonium3/rrule-go",
		"https://GitHub.com/kentonium3/rrule-go",
		"https://github.com.evil.example/kentonium3/rrule-go/",
		"https://evil.example/kentonium3/rrule-go/",
		"https://github.com/kentonium3/rrule-go/../../other/project",
		"https://github.com/kentonium3/rrule-go/./x",
		"https://github.com/kentonium3/rrule-go//x",
		"https://github.com/kentonium3/rrule-go/%2e%2e/%2e%2e/other",
		"https://github.com/kentonium3/rrule-go-evil",
		"https://github.com/dateutil/dateutil-evil",
		"https://github.com/other/project",
		"https://github.com/kentonium3/rrule-go?x=1",
		"https://github.com/kentonium3/rrule-go#a b",
		"https://kentonium3.github.io/other/",
		"https://kentonium3.github.io/rrule-goo",
		`https://github.com/kentonium3/rrule-go/"><script>`,
		"https://www.rfc-editor.org/<b>",
		"https://www.rfc-editor.org/rfc/rfc5545\\x",
		"https://www.rfc-editor.org/rfc/\x01x",
		"docs/features.md\"onmouseover=x",
		"docs/features.md'x",
		"docs/nope.md",
		"docs",
		"docs/features.md#",
		"docs/features.md#x/y",
		"docs/features.md#x%20y",
		"docs/%2e%2e/README.md",
		"../README.md",
		"docs/../README.md",
		"./README.md",
		"/README.md",
		"docs\\features.md",
		"docs//features.md",
		"docs/features.md?x",
		"docs/features.md\x00",
	} {
		if got, err := checkLink(bad, repoRoot); err == nil {
			t.Errorf("checkLink accepted %q as %q", bad, got)
		}
	}

	t.Run("a bad link fails the page", func(t *testing.T) {
		doc := mustLoad(t, base)
		for _, bad := range []string{"javascript:alert(1", "https://github.com/dateutil/dateutil-evil", "nope.md", "features.md#x/y"} {
			src := strings.Replace(roadmapBase, "(features.md)", "("+bad+")", 1)
			_, err := loadRoadmap([]byte(src), "ROADMAP.md", t.TempDir(), doc)
			if err == nil || !strings.Contains(err.Error(), "ROADMAP.md:3:") {
				t.Errorf("%q: got %v, want a link error on line 3", bad, err)
			}
		}
	})

	t.Run("every rendered href is valid", func(t *testing.T) {
		doc, src := committed(t)
		page := renderRoadmapSource(t, doc, src)
		internal := regexp.MustCompile(`^(index|roadmap)\.html(#[a-z0-9-]+)?$`)
		hrefs := regexp.MustCompile(`href="([^"]*)"`).FindAllStringSubmatch(page, -1)
		if len(hrefs) < len(links) {
			t.Fatalf("page has %d hrefs, source %d links", len(hrefs), len(links))
		}
		for _, h := range hrefs {
			if internal.MatchString(h[1]) {
				continue
			}
			if _, err := checkLink(h[1], repoRoot); err != nil {
				t.Errorf("page emits href %q that the validator rejects: %v", h[1], err)
			}
		}
	})
}

func TestRoadmapUnsupported(t *testing.T) {
	doc := mustLoad(t, base)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "features.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadRoadmap([]byte(roadmapBase), "ROADMAP.md", dir, doc); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	for _, tc := range []struct{ name, line, want string }{
		{"nested list", "- a\n  - b", "ROADMAP.md:14: unsupported Markdown: indented"},
		{"raw HTML block", "<div>x</div>", "raw HTML"},
		{"raw HTML inline", "a <b>b</b>", "raw HTML"},
		{"image", "![alt](https://www.rfc-editor.org/x.png)", "image"},
		{"fenced block", "```\ncode\n```", "fenced code"},
		{"blockquote", "> quote", "blockquote"},
		{"reference link", "[a][b]", "reference link"},
		{"reference definition", "[b]: https://www.rfc-editor.org/", "reference"},
		{"ordered list", "1. one", "ordered list"},
		{"star list", "* one", "list marker"},
		{"emphasis", "an *emphasis* here", "emphasis"},
		{"strikethrough", "a ~~b~~", "strikethrough"},
		{"heading level 4", "#### Deep", "heading"},
		{"unclosed code", "a `b", "code span"},
		{"unclosed bold", "a **b", "**"},
		{"character reference", "a &amp; b", "character reference"},
		{"bare URL", "see https://www.rfc-editor.org/", "bare URL"},
		{"stray bracket", "a [b] c", "["},
		{"table header closed by a blank line", "| Orphan |\n\nOrdinary paragraph.", "table without a separator row"},
		{"table header closed by a heading", "| Orphan |\n### Next", "table without a separator row"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(roadmapBase, "## Feedback\n", "## Feedback\n\n"+tc.line+"\n", 1)
			_, err := loadRoadmap([]byte(src), "ROADMAP.md", dir, doc)
			at := "ROADMAP.md:13: unsupported Markdown"
			if strings.HasPrefix(tc.want, "ROADMAP.md:") {
				at = ""
			}
			if err == nil || !strings.Contains(err.Error(), at) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error on line 13 containing %q", err, tc.want)
			}
		})
	}
}

func TestRoadmapMilestones(t *testing.T) {
	doc, src := committed(t)
	if _, err := loadRoadmap(src, "ROADMAP.md", repoRoot, doc); err != nil {
		t.Fatalf("current files: %v", err)
	}
	row20 := regexp.MustCompile(`(?m)^\| \[2\.0\.0\].*\n`)
	firstMilestoneLink := regexp.MustCompile(`(?m)^\| (\[(\d+\.\d+\.\d+)\]\(https://github\.com/kentonium3/rrule-go/milestone/\d+\))`)
	for _, tc := range []struct {
		name string
		edit func(string) string
		want []string
	}{
		{"missing row", func(s string) string { return row20.ReplaceAllString(s, "") }, []string{"2.0.0 (milestone 3)", "no row"}},
		{"mismatched number", func(s string) string {
			// A row that names another release links milestone 10.
			return strings.Replace(s, "[2.5.0](https://github.com/kentonium3/rrule-go/milestone/10)", "[1.17.0](https://github.com/kentonium3/rrule-go/milestone/10)", 1)
		}, []string{"1.17.0 links milestone 10", "milestone 10 is 2.5.0"}},
		{"not a milestone link", func(s string) string {
			// The first milestone row, whichever release it is, loses its link.
			link := firstMilestoneLink.FindStringSubmatchIndex(s)
			if link == nil {
				return s
			}
			return s[:link[2]] + s[link[4]:link[5]] + s[link[3]:]
		}, []string{"ROADMAP.md:15:", "Milestone cell"}},
		{"renamed column", func(s string) string {
			return strings.Replace(s, "| Milestone | Theme | Planned content | Status |", "| Milestone | Theme | Content | Status |", 1)
		}, []string{"ROADMAP.md:13:", "header"}},
		{"no Milestones section", func(s string) string { return strings.Replace(s, "## Milestones", "## Plans", 1) }, []string{"Milestones"}},
		{"escaped pipes in one header cell", func(s string) string {
			i := strings.Index(s, "| Milestone | Theme | Planned content | Status |")
			j := strings.Index(s[i:], "\n\n") + i
			return s[:i] + "| Milestone\\|Theme\\|Planned content\\|Status |\n| --- |\n| [1.14.0](https://github.com/kentonium3/rrule-go/milestone/8) |" + s[j:]
		}, []string{"ROADMAP.md:13:", "header"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edited := tc.edit(string(src))
			if edited == string(src) {
				t.Fatal("edit changed nothing")
			}
			_, err := loadRoadmap([]byte(edited), "ROADMAP.md", repoRoot, doc)
			if err == nil {
				t.Fatal("accepted")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
		})
	}
}

func TestComparisonRowIDs(t *testing.T) {
	doc, src := committed(t)
	index, err := renderHTML(doc)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	rows := 0
	for _, s := range doc.Sections {
		rows += len(s.Rows)
	}
	for _, m := range regexp.MustCompile(`<tr id="(f-[a-z0-9-]+)" class="row`).FindAllStringSubmatch(string(index), -1) {
		if ids[m[1]] {
			t.Errorf("duplicate row id %q", m[1])
		}
		ids[m[1]] = true
	}
	if len(ids) != rows {
		t.Fatalf("comparison page has %d row ids, data has %d rows", len(ids), rows)
	}
	if got := (Row{Feature: "Leap second BYSECOND=60"}).ID(); got != "f-leap-second-bysecond-60" {
		t.Errorf("ID = %q", got)
	}

	page := renderRoadmapSource(t, doc, src)
	cards := regexp.MustCompile(`href="index\.html#([^"]+)"`).FindAllStringSubmatch(page, -1)
	planned := 0
	for _, m := range doc.Milestones {
		for _, g := range doc.plans() {
			if g.Key == m.Key {
				planned += len(g.Rows)
			}
		}
	}
	if len(cards) != planned || planned == 0 {
		t.Errorf("roadmap links %d comparison rows, data plans %d for milestones", len(cards), planned)
	}
	for _, c := range cards {
		if !ids[c[1]] {
			t.Errorf("roadmap links missing comparison row %q", c[1])
		}
	}

	nav := regexp.MustCompile(`<nav class="site" aria-label="Site"><a href="index\.html"( aria-current="page")?>Feature comparison</a><a href="roadmap\.html"( aria-current="page")?>Roadmap</a></nav>`)
	if m := nav.FindStringSubmatch(string(index)); m == nil || m[1] == "" || m[2] != "" {
		t.Errorf("comparison page nav: %q", m)
	}
	if m := nav.FindStringSubmatch(page); m == nil || m[1] != "" || m[2] == "" {
		t.Errorf("roadmap page nav: %q", m)
	}
}
