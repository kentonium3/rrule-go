package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const base = `{
  "compared": {"rfc": "RFC 5545", "dateutil": "python-dateutil 4.0.0", "rrulego": "rrule-go v1.11.1", "checked": "2026-12-08"},
  "milestones": [{"key": "1.12.0", "number": 6, "title": "Calendar text"}],
  "sections": [
    {"title": "Rule parts", "rows": [
      {"feature": "FREQ", "kind": "rfc", "rfc": "Required", "dateutil": {"status": "yes"}, "rrulego": {"status": "yes"}},
      {"feature": "Folded lines", "detail": "CRLF", "kind": "rfc", "rfc": "Required",
       "dateutil": {"status": "yes", "note": "unfold=True"}, "rrulego": {"status": "no", "note": "Rejected"}, "planned": "1.12.0", "planNote": "design decision pending"},
      {"feature": "Index access", "kind": "api", "rfc": "—", "dateutil": {"status": "yes", "basis": "source"}, "rrulego": {"status": "partial"}, "planned": "none"}
    ]}
  ]
}`

func mustLoad(t *testing.T, s string) *Doc {
	t.Helper()
	doc, err := load(strings.NewReader(s))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return doc
}

func TestLoadRejects(t *testing.T) {
	for _, tc := range []struct{ name, old, new, want string }{
		{"unknown field", `"kind": "api"`, `"kind": "api", "knd": "x"`, "unknown field"},
		{"unknown status", `"rrulego": {"status": "yes"}`, `"rrulego": {"status": "maybe"}`, "unknown \"maybe\""},
		{"unknown kind", `"kind": "api"`, `"kind": "misc"`, "kind: unknown"},
		{"bad date", `"2026-12-08"`, `"Dec 8"`, "YYYY-MM-DD"},
		{"impossible date", `"2026-12-08"`, `"2026-99-99"`, "a real date"},
		{"duplicate milestone number", `"milestones": [{"key": "1.12.0", "number": 6, "title": "Calendar text"}]`, `"milestones": [{"key": "1.12.0", "number": 6, "title": "Calendar text"}, {"key": "1.13.0", "number": 6, "title": "Queries"}]`, "duplicate 6"},
		{"duplicate milestone key", `"milestones": [{"key": "1.12.0", "number": 6, "title": "Calendar text"}]`, `"milestones": [{"key": "1.12.0", "number": 6, "title": "Calendar text"}, {"key": "1.12.0", "number": 7, "title": "Again"}]`, "duplicate \"1.12.0\""},
		{"unused milestone", `"milestones": [{"key": "1.12.0", "number": 6, "title": "Calendar text"}]`, `"milestones": [{"key": "1.12.0", "number": 6, "title": "Calendar text"}, {"key": "1.13.0", "number": 7, "title": "Queries"}]`, "1.13.0 is not used"},
		{"non-positive milestone number", `"number": 6`, `"number": 0`, "must be positive"},
		{"blank milestone title", `"title": "Calendar text"`, `"title": ""`, "title: must not be blank"},
		{"blank section title", `"title": "Rule parts"`, `"title": " "`, "title: must not be blank"},
		{"blank rfc", `"rfc": "Required", "dateutil": {"status": "yes"}`, `"rfc": "", "dateutil": {"status": "yes"}`, "rfc: must not be blank"},
		{"planNote without planned", `"rrulego": {"status": "yes"}}`, `"rrulego": {"status": "yes"}, "planNote": "later"}`, "planNote: set without planned"},
		{"na with planned", `"rrulego": {"status": "yes"}}`, `"rrulego": {"status": "na"}, "planned": "none"}`, "planned must be empty"},
		{"url in note", `"note": "Rejected"`, `"note": "see https://example.com"`, "must not contain a URL"},
		{"www in detail", `"detail": "CRLF"`, `"detail": "www.example.com"`, "must not contain a URL"},
		{"blank header", `"python-dateutil 4.0.0"`, `" "`, "must not be blank"},
		{"padded name", `"feature": "FREQ"`, `"feature": " FREQ"`, "leading or trailing space"},
		{"line break", `"note": "Rejected"`, `"note": "Re\njected"`, "must be one line"},
		{"duplicate feature", `"feature": "Index access"`, `"feature": "freq"`, "duplicate feature"},
		{"gap without plan", `, "planned": "none"`, ``, "planned is required"},
		{"plan without gap", `"rrulego": {"status": "yes"}}`, `"rrulego": {"status": "yes"}, "planned": "1.12.0"}`, "planned must be empty"},
		{"unknown milestone", `"planned": "1.12.0"`, `"planned": "1.99.0"`, "not a milestone key"},
		{"bad basis", `"basis": "source"`, `"basis": "guess"`, "only \"source\""},
		{"bad milestone key", `"key": "1.12.0"`, `"key": "next"`, "want X.Y.Z"},
		{"duplicate row id", `"feature": "Index access"`, `"feature": "Folded-lines"`, "same row id"},
		{"empty row id", `"feature": "Index access"`, `"feature": "—"`, "gives no row id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(base, tc.old) {
				t.Fatalf("fixture lacks %q", tc.old)
			}
			_, err := load(strings.NewReader(strings.Replace(base, tc.old, tc.new, 1)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error containing %q", err, tc.want)
			}
		})
	}
	t.Run("trailing data", func(t *testing.T) {
		if _, err := load(strings.NewReader(base + "{}")); err == nil {
			t.Fatal("accepted trailing data")
		}
	})
	t.Run("no sections", func(t *testing.T) {
		s := base[:strings.Index(base, `"sections"`)] + `"sections": []}`
		if _, err := load(strings.NewReader(s)); err == nil || !strings.Contains(err.Error(), "sections: none") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("section without rows", func(t *testing.T) {
		s := base[:strings.Index(base, `"sections"`)] + `"sections": [{"title": "Empty", "rows": []}]}`
		if _, err := load(strings.NewReader(s)); err == nil || !strings.Contains(err.Error(), "no rows") {
			t.Fatalf("got %v", err)
		}
	})
}

func TestMarkdown(t *testing.T) {
	md := string(renderMarkdown(mustLoad(t, base)))
	for _, want := range []string{
		"| Folded lines<br>CRLF | Required | Yes: unfold=True | No: Rejected | [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6), design decision pending |",
		"| Index access | — | Yes (from source, not run) | Partial | Not planned |",
		"- **[1.12.0: Calendar text](https://github.com/kentonium3/rrule-go/milestone/6):** Folded lines (design decision pending).",
		"- **Not planned: no milestone covers these:** Index access.",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q\n%s", want, md)
		}
	}
	if !bytes.Equal(renderMarkdown(mustLoad(t, base)), []byte(md)) {
		t.Error("markdown is not deterministic")
	}
}

func TestEscaping(t *testing.T) {
	evil := `<script>alert(1)</script> | *x* [a](javascript:b) _y_ ` + "`z`" + ` # & \ ~~s~~ $m$ @name :smile:`
	doc := mustLoad(t, strings.Replace(base, `"Rejected"`, `"`+strings.ReplaceAll(evil, `\`, `\\`)+`"`, 1))

	md := string(renderMarkdown(doc))
	for _, raw := range []string{"~~s", "$m$", " @name", " :smile:"} {
		if strings.Contains(md, raw) {
			t.Errorf("markdown leaves %q unescaped", raw)
		}
	}
	if strings.Contains(md, "<script>") || regexp.MustCompile(`(^|[^\\])\]\(javascript:`).MatchString(md) {
		t.Errorf("markdown carries live markup:\n%s", md)
	}
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(line, "| Folded lines") {
			cells := regexp.MustCompile(`(^|[^\\])\|`).FindAllString(line, -1)
			if len(cells) != 6 {
				t.Errorf("escaped note changed the column count: %d separators in %q", len(cells), line)
			}
		}
	}

	page, err := renderHTML(doc)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(page, []byte("<script>alert")) || !bytes.Contains(page, []byte("&lt;script&gt;alert(1)&lt;/script&gt;")) {
		t.Error("html does not escape a note")
	}
}

func TestHTMLSelfContained(t *testing.T) {
	page, err := renderHTML(mustLoad(t, base))
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	for _, re := range []string{`\ssrc=`, `<link`, `url\(`, `@import`} {
		if regexp.MustCompile(re).MatchString(s) {
			t.Errorf("page makes an external request: matches %s", re)
		}
	}
	for _, want := range []string{
		`data-gap="true" data-rfcgap="true"`,  // Folded lines
		`data-gap="true" data-rfcgap="false"`, // Index access is api
		`data-l="rrule-go"`,
		`<div class="ctl" id="ctl" role="group" aria-label="Filter rows" hidden>`,
		`<b>1 of 2</b>`, // RFC rows, rrule-go
		`No rows match this filter.`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

func TestTally(t *testing.T) {
	ts := mustLoad(t, base).tallies()
	if got := ts[1]; got.Yes != 1 || got.No != 1 || got.Total != 2 || got.YesPct != 50 {
		t.Errorf("rrule-go RFC tally = %+v", got)
	}
	if got := ts[3]; got.Partial != 1 || got.Total != 1 {
		t.Errorf("rrule-go other tally = %+v", got)
	}
}

func TestCommands(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "features.json")
	mdPath := filepath.Join(dir, "features.md")
	rmPath := filepath.Join(dir, "ROADMAP.md")
	write := func(path, s string) {
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := func(args ...string) (int, string) {
		var out, errb bytes.Buffer
		code := run(append(args, "-data", data, "-md", mdPath, "-roadmap", rmPath), &out, &errb)
		return code, out.String() + errb.String()
	}
	write(data, base)
	write(rmPath, roadmapBase)
	if code, out := cmd("check"); code != 1 {
		t.Fatalf("check without markdown: %d %s", code, out)
	}
	if code, out := cmd("generate"); code != 0 {
		t.Fatalf("generate: %d %s", code, out)
	}
	if code, out := cmd("check"); code != 0 {
		t.Fatalf("check after generate: %d %s", code, out)
	} else if !strings.Contains(out, rmPath+": valid") {
		t.Errorf("check does not report the roadmap: %s", out)
	}
	write(data, strings.Replace(base, "\n", "\n\n  ", -1))
	if code, out := cmd("check"); code != 0 {
		t.Fatalf("whitespace-only edit made check fail: %d %s", code, out)
	}
	write(data, strings.Replace(base, "unfold=True", "unfold=true", 1))
	if code, out := cmd("check"); code != 1 || !strings.Contains(out, "stale") {
		t.Fatalf("one-character edit to a rendered field passed check: %d %s", code, out)
	}
	write(data, base)
	site := filepath.Join(dir, "site")
	if code, out := cmd("html", "-o", site); code != 0 {
		t.Fatalf("html: %d %s", code, out)
	}
	for _, name := range []string{"index.html", "roadmap.html"} {
		if _, err := os.Stat(filepath.Join(site, name)); err != nil {
			t.Error(err)
		}
	}
	for _, tc := range []struct{ name, old, new, want string }{
		{"unsupported Markdown", "## Feedback\n", "## Feedback\n\n<div>x</div>\n", ":13: unsupported Markdown: raw HTML"},
		{"rejected link", "(features.md)", "(javascript:alert)", `:3: link "javascript:alert"`},
		{"look-alike host", "https://github.com/kentonium3/rrule-go/issues", "https://github.com.evil.example/kentonium3/rrule-go/issues", `:13: link "https://github.com.evil.example/kentonium3/rrule-go/issues": host`},
		{"missing repository file", "(features.md)", "(missing.md)", `:3: link "missing.md": no such file`},
		{"missing milestone row", "| [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6) | Calendar text | Fold lines. | Next |\n", "", "1.12.0 (milestone 6) has no row"},
		{"mismatched milestone number", "milestone/6)", "milestone/7)", "1.12.0 (milestone 6) has no row"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(roadmapBase, tc.old) {
				t.Fatalf("fixture lacks %q", tc.old)
			}
			write(rmPath, strings.Replace(roadmapBase, tc.old, tc.new, 1))
			want := tc.want
			if strings.HasPrefix(want, ":") {
				want = rmPath + want
			}
			for _, args := range [][]string{{"check"}, {"html", "-o", filepath.Join(dir, "bad")}} {
				if code, out := cmd(args...); code != 1 || !strings.Contains(out, want) {
					t.Errorf("%s: got %d %q, want 1 and %q", args[0], code, out, want)
				}
			}
		})
	}
	write(rmPath, roadmapBase)
	if err := os.Remove(rmPath); err != nil {
		t.Fatal(err)
	}
	if code, out := cmd("check"); code != 1 || !strings.Contains(out, "ROADMAP.md") {
		t.Errorf("check without a roadmap: %d %s", code, out)
	}
	for _, bad := range [][]string{{}, {"publish"}, {"html"}, {"check", "-o", site}, {"check", "extra"}} {
		var out bytes.Buffer
		if code := run(bad, &out, &out); code != 2 {
			t.Errorf("run(%q) = %d, want 2", bad, code)
		}
	}
}

// The committed data must be valid and the committed markdown current.
func TestCommittedFiles(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"check", "-data", "../../docs/features.json", "-md", "../../docs/features.md", "-roadmap", "../../ROADMAP.md"}, &out, &out); code != 0 {
		t.Fatalf("check on committed files: %s", out.String())
	}
}
