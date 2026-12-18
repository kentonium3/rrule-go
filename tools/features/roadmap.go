package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The roadmap page renders the hand-written ROADMAP.md. Only a strict subset of
// Markdown is accepted; anything else is an error naming the line, so the page
// can never silently differ from what GitHub shows for the file.

//go:embed roadmap.html.tmpl
var roadmapSource string

//go:embed site.html.tmpl
var siteSource string

// inline is one span of text. Kind is text, code, strong or link. Href is set
// only on links, to the destination checkLink returned.
type inline struct {
	Kind, Text, Href string
	Kids             []inline
}

// block is one block of the source. Kind is h1, h2, h3, p, ul, table, hr or cards.
type block struct {
	Kind     string
	Line     int
	Inl      []inline
	Items    [][]inline
	Head     [][]inline
	HeadText []string
	Rows     [][][]inline
	RowLines []int
	Cards    []card
}

type card struct {
	Version, Theme, Content, Status []inline
	Rows                            []Row
}

type rmSection struct {
	ID     string
	Title  []inline
	Blocks []block
}

type roadmap struct {
	Title    []inline
	Intro    []block
	Sections []rmSection
}

var milestoneCols = []string{"Milestone", "Theme", "Planned content", "Status"}

// unsupported is a tokenizer error.
func unsupported(name string, line int, format string, args ...interface{}) error {
	return fmt.Errorf("%s:%d: unsupported Markdown: %s", name, line, fmt.Sprintf(format, args...))
}

var (
	headingRE  = regexp.MustCompile(`^(#+) (\S.*)$`)
	orderedRE  = regexp.MustCompile(`^\d+[.)](\s|$)`)
	refDefRE   = regexp.MustCompile(`^\[[^\]]*\]:`)
	breakRE    = regexp.MustCompile(`^(=+|-+|[-*_]( *[-*_]){2,})$`)
	sepCellRE  = regexp.MustCompile(`^-{3,}$`)
	charRefRE  = regexp.MustCompile(`^&(#[0-9]+|#[xX][0-9a-fA-F]+|[A-Za-z][A-Za-z0-9]*);`)
	fragmentRE = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	repoPathRE = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	msLinkRE   = regexp.MustCompile(`^https://github\.com/kentonium3/rrule-go/milestone/([1-9][0-9]*)$`)
)

// parseMarkdown splits the source into blocks. resolve checks each link
// destination and returns the href to render.
func parseMarkdown(src []byte, name string, resolve func(string) (string, error)) ([]block, error) {
	text := string(src)
	if strings.Contains(text, "\r") {
		return nil, fmt.Errorf("%s: use LF line endings", name)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	var blocks []block
	var open *block
	closeOpen := func() error {
		if open != nil {
			if open.Kind == "table" && open.RowLines == nil {
				return unsupported(name, open.Line, "table without a separator row")
			}
			blocks = append(blocks, *open)
			open = nil
		}
		return nil
	}
	inl := func(s string, n int) ([]inline, error) { return parseInline(s, name, n, resolve) }
	for i, raw := range lines {
		n := i + 1
		line := strings.TrimRight(raw, " ")
		switch {
		case line == "":
			if strings.Contains(raw, "\t") {
				return nil, unsupported(name, n, "tab")
			}
			if err := closeOpen(); err != nil {
				return nil, err
			}
			continue
		case strings.ContainsRune(raw, '\t'):
			return nil, unsupported(name, n, "tab")
		case line != raw && len(raw)-len(line) >= 2:
			return nil, unsupported(name, n, "hard line break (trailing spaces)")
		case line[0] == ' ':
			return nil, unsupported(name, n, "indented line (nested list or indented code)")
		case strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~"):
			return nil, unsupported(name, n, "fenced code block")
		case line[0] == '>':
			return nil, unsupported(name, n, "blockquote")
		case line[0] == '<':
			return nil, unsupported(name, n, "raw HTML")
		case refDefRE.MatchString(line):
			return nil, unsupported(name, n, "reference link definition")
		case orderedRE.MatchString(line):
			return nil, unsupported(name, n, "ordered list")
		}
		switch {
		case line[0] == '#':
			m := headingRE.FindStringSubmatch(line)
			if m == nil || len(m[1]) > 3 {
				return nil, unsupported(name, n, "heading (only #, ## and ### followed by a space)")
			}
			if err := closeOpen(); err != nil {
				return nil, err
			}
			h, err := inl(m[2], n)
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, block{Kind: "h" + strconv.Itoa(len(m[1])), Line: n, Inl: h})
		case line == "---":
			if open != nil {
				return nil, unsupported(name, n, "--- under text (setext heading); leave a blank line before a rule")
			}
			blocks = append(blocks, block{Kind: "hr", Line: n})
		case breakRE.MatchString(line):
			return nil, unsupported(name, n, "rule or setext underline other than --- after a blank line")
		case strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "+ "):
			return nil, unsupported(name, n, "list marker other than -")
		case strings.HasPrefix(line, "- "):
			if open != nil && open.Kind != "ul" {
				return nil, unsupported(name, n, "list without a blank line before it")
			}
			if open == nil {
				open = &block{Kind: "ul", Line: n}
			}
			item, err := inl(line[2:], n)
			if err != nil {
				return nil, err
			}
			open.Items = append(open.Items, item)
		case line[0] == '|':
			cells, err := splitRow(line, name, n)
			if err != nil {
				return nil, err
			}
			switch {
			case open == nil:
				open = &block{Kind: "table", Line: n}
				for _, c := range cells {
					h, err := inl(c, n)
					if err != nil {
						return nil, err
					}
					open.Head = append(open.Head, h)
					open.HeadText = append(open.HeadText, plain(h))
				}
			case open.Kind != "table":
				return nil, unsupported(name, n, "table without a blank line before it")
			case len(cells) != len(open.Head):
				return nil, unsupported(name, n, "table row has %d cells, header has %d", len(cells), len(open.Head))
			case open.Rows == nil && open.RowLines == nil:
				for _, c := range cells {
					if !sepCellRE.MatchString(c) {
						return nil, unsupported(name, n, "table separator must be --- in every cell, without alignment")
					}
				}
				open.RowLines = []int{}
			default:
				var row [][]inline
				for _, c := range cells {
					v, err := inl(c, n)
					if err != nil {
						return nil, err
					}
					row = append(row, v)
				}
				open.Rows = append(open.Rows, row)
				open.RowLines = append(open.RowLines, n)
			}
		default:
			if open != nil && open.Kind != "p" {
				return nil, unsupported(name, n, "text continuing a %s; leave a blank line", map[string]string{"ul": "list", "table": "table"}[open.Kind])
			}
			v, err := inl(line, n)
			if err != nil {
				return nil, err
			}
			if open == nil {
				open = &block{Kind: "p", Line: n}
			} else {
				open.Inl = appendText(open.Inl, " ")
			}
			open.Inl = append(open.Inl, v...)
		}
		if open != nil && open.Kind == "table" && open.RowLines == nil && n != open.Line {
			return nil, unsupported(name, n, "table without a separator row")
		}
	}
	if open != nil && open.Kind == "table" && open.RowLines == nil {
		return nil, unsupported(name, open.Line, "table without a separator row")
	}
	if err := closeOpen(); err != nil {
		return nil, err
	}
	return blocks, nil
}

// splitRow splits a table line on unescaped pipes.
func splitRow(line, name string, n int) ([]string, error) {
	if len(line) < 2 || !strings.HasSuffix(line, "|") || strings.HasSuffix(line, `\|`) {
		return nil, unsupported(name, n, "table row must start and end with |")
	}
	var cells []string
	var cur strings.Builder
	body := line[1 : len(line)-1]
	for i := 0; i < len(body); i++ {
		switch {
		case body[i] == '\\' && i+1 < len(body) && body[i+1] == '|':
			cur.WriteByte('|')
			i++
		case body[i] == '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(body[i])
		}
	}
	return append(cells, strings.TrimSpace(cur.String())), nil
}

func appendText(in []inline, s string) []inline {
	if k := len(in); k > 0 && in[k-1].Kind == "text" {
		in[k-1].Text += s
		return in
	}
	return append(in, inline{Kind: "text", Text: s})
}

// plain is the text of inlines without markup.
func plain(in []inline) string {
	var b strings.Builder
	for _, x := range in {
		b.WriteString(x.Text)
		b.WriteString(plain(x.Kids))
	}
	return b.String()
}

type inlineParser struct {
	s       string
	i       int
	name    string
	line    int
	inLink  bool
	resolve func(string) (string, error)
}

func parseInline(s, name string, line int, resolve func(string) (string, error)) ([]inline, error) {
	p := &inlineParser{s: s, name: name, line: line, resolve: resolve}
	out, err := p.parse("")
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (p *inlineParser) fail(format string, args ...interface{}) error {
	return unsupported(p.name, p.line, format, args...)
}

func isPunct(c byte) bool {
	return c < 0x80 && strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

func isAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// parse reads inlines until stop ("" for the end of the line, "**" or "]").
func (p *inlineParser) parse(stop string) ([]inline, error) {
	var out []inline
	for p.i < len(p.s) {
		rest := p.s[p.i:]
		if stop != "" && strings.HasPrefix(rest, stop) {
			return out, nil
		}
		c := p.s[p.i]
		switch {
		case c == '\\':
			if p.i+1 == len(p.s) {
				return nil, p.fail("hard line break (trailing backslash)")
			}
			if isPunct(p.s[p.i+1]) {
				out = appendText(out, p.s[p.i+1:p.i+2])
				p.i += 2
			} else {
				out = appendText(out, `\`)
				p.i++
			}
		case c == '`':
			n := len(rest) - len(strings.TrimLeft(rest, "`"))
			fence := rest[:n]
			j := p.i + n
			end := -1
			for j < len(p.s) {
				k := strings.Index(p.s[j:], fence)
				if k < 0 {
					break
				}
				k += j
				m := k
				for m < len(p.s) && p.s[m] == '`' {
					m++
				}
				if m-k == n {
					end = k
					break
				}
				j = m
			}
			if end < 0 {
				return nil, p.fail("unclosed code span")
			}
			code := p.s[p.i+n : end]
			if len(code) >= 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.TrimSpace(code) != "" {
				code = code[1 : len(code)-1]
			}
			out = append(out, inline{Kind: "code", Text: code})
			p.i = end + n
		case strings.HasPrefix(rest, "**"):
			if stop == "**" {
				return out, nil
			}
			if len(rest) == 2 || rest[2] == ' ' {
				return nil, p.fail("** not followed by text")
			}
			p.i += 2
			kids, err := p.parse("**")
			if err != nil {
				return nil, err
			}
			if !strings.HasPrefix(p.s[p.i:], "**") {
				return nil, p.fail("unclosed **")
			}
			if len(kids) == 0 || p.s[p.i-1] == ' ' {
				return nil, p.fail("** must close right after text")
			}
			p.i += 2
			out = append(out, inline{Kind: "strong", Kids: kids})
		case c == '*':
			return nil, p.fail("single * emphasis; escape a literal * as \\*")
		case c == '_':
			if p.i == 0 || p.i+1 == len(p.s) || !isAlnum(p.s[p.i-1]) || !isAlnum(p.s[p.i+1]) {
				return nil, p.fail("_ emphasis; escape a literal _ as \\_")
			}
			out = appendText(out, "_")
			p.i++
		case c == '~':
			return nil, p.fail("strikethrough (~); escape a literal ~ as \\~")
		case c == '<':
			return nil, p.fail("raw HTML or autolink (<); escape a literal < as \\<")
		case c == '!' && strings.HasPrefix(rest, "!["):
			return nil, p.fail("image")
		case c == '&' && charRefRE.MatchString(rest):
			return nil, p.fail("character reference %s", charRefRE.FindString(rest))
		case strings.HasPrefix(rest, "http://") || strings.HasPrefix(rest, "https://") || strings.HasPrefix(rest, "www."):
			return nil, p.fail("bare URL; write it as [label](url)")
		case c == ']':
			return nil, p.fail("stray ]; escape it as \\]")
		case c == '[':
			if p.inLink {
				return nil, p.fail("[ inside a link label; escape it as \\[")
			}
			start := p.i
			p.i++
			p.inLink = true
			kids, err := p.parse("]")
			p.inLink = false
			if err != nil {
				return nil, err
			}
			if p.i >= len(p.s) {
				return nil, p.fail("unclosed [; escape a literal [ as \\[")
			}
			p.i++
			switch {
			case strings.HasPrefix(p.s[p.i:], "["):
				return nil, p.fail("reference link")
			case !strings.HasPrefix(p.s[p.i:], "("):
				return nil, p.fail("[%s] is not a link (shortcut reference links are not supported); escape a literal [ as \\[", p.s[start+1:p.i-1])
			}
			k := strings.IndexByte(p.s[p.i:], ')')
			if k < 0 {
				return nil, p.fail("unclosed link destination")
			}
			dest := p.s[p.i+1 : p.i+k]
			p.i += k + 1
			if len(kids) == 0 {
				return nil, p.fail("empty link label")
			}
			if strings.ContainsAny(dest, " (<") {
				return nil, fmt.Errorf("%s:%d: link %q: a destination must be a plain URL without spaces, titles or parentheses", p.name, p.line, dest)
			}
			href, err := p.resolve(dest)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: link %q: %v", p.name, p.line, dest, err)
			}
			out = append(out, inline{Kind: "link", Href: href, Kids: kids})
		default:
			out = appendText(out, rest[:1])
			p.i++
		}
	}
	if stop == "]" {
		return nil, p.fail("unclosed [; escape a literal [ as \\[")
	}
	return out, nil
}

// allowedHosts maps each absolute link host to the path prefixes it may use;
// an empty list allows any path.
var allowedHosts = map[string][]string{
	"github.com":              {"/kentonium3/rrule-go", "/dateutil/dateutil"},
	"dateutil.readthedocs.io": nil,
	"www.rfc-editor.org":      nil,
	"kentonium3.github.io":    {"/rrule-go"},
}

// checkLink validates a link destination from ROADMAP.md and returns the href
// to render: an absolute link unchanged, a repository path as its blob URL.
func checkLink(dest, root string) (string, error) {
	for i := 0; i < len(dest); i++ {
		c := dest[i]
		if c < 0x21 || c > 0x7e {
			return "", errors.New("control, space or non-ASCII character")
		}
		if strings.IndexByte(`\"'<>%`+"`", c) >= 0 {
			return "", fmt.Errorf("character %q is not allowed", c)
		}
	}
	if dest == "" {
		return "", errors.New("empty")
	}
	if strings.HasPrefix(dest, "https://") {
		return checkAbsolute(dest)
	}
	if strings.ContainsAny(dest, ":?") || strings.HasPrefix(dest, "/") {
		return "", errors.New("not an allowed https link or a relative repository path")
	}
	path, frag := dest, ""
	if k := strings.IndexByte(dest, '#'); k >= 0 {
		path, frag = dest[:k], dest[k+1:]
		if !fragmentRE.MatchString(frag) {
			return "", errors.New("fragment must be [A-Za-z0-9._-]+")
		}
	}
	if !repoPathRE.MatchString(path) {
		return "", errors.New("repository path has a character outside [A-Za-z0-9._/-]")
	}
	if err := checkSegments(path, false); err != nil {
		return "", err
	}
	fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return "", fmt.Errorf("no such file in the repository")
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("not a file")
	}
	href := repoBlob + path
	if frag != "" {
		href += "#" + frag
	}
	return href, nil
}

func checkAbsolute(dest string) (string, error) {
	u, err := url.Parse(dest)
	if err != nil {
		return "", err
	}
	switch {
	case u.Scheme != "https" || u.Opaque != "":
		return "", errors.New("not an https URL")
	case u.User != nil:
		return "", errors.New("userinfo is not allowed")
	case u.Port() != "" || strings.Contains(u.Host, ":"):
		return "", errors.New("a port is not allowed")
	case u.RawQuery != "" || u.ForceQuery:
		return "", errors.New("a query is not allowed")
	case u.RawPath != "":
		return "", errors.New("an encoded path is not allowed")
	case u.Fragment != "" && !fragmentRE.MatchString(u.Fragment):
		return "", errors.New("fragment must be [A-Za-z0-9._-]+")
	case strings.HasSuffix(dest, "#"):
		return "", errors.New("empty fragment")
	case u.String() != dest:
		return "", errors.New("not in canonical form")
	}
	prefixes, ok := allowedHosts[u.Host]
	if !ok {
		return "", fmt.Errorf("host %q is not on the allowed list", u.Host)
	}
	if u.Path != "" {
		if err := checkSegments(strings.TrimPrefix(u.Path, "/"), true); err != nil {
			return "", err
		}
	}
	if prefixes != nil {
		under := false
		for _, pre := range prefixes {
			if u.Path == pre || strings.HasPrefix(u.Path, pre+"/") {
				under = true
			}
		}
		if !under {
			return "", fmt.Errorf("path %q is not under an allowed path for %s", u.Path, u.Host)
		}
	}
	return dest, nil
}

// checkSegments rejects empty, . and .. path segments. trailingSlash allows
// one empty final segment.
func checkSegments(path string, trailingSlash bool) error {
	segs := strings.Split(path, "/")
	for i, s := range segs {
		switch {
		case s == "" && trailingSlash && i == len(segs)-1 && i > 0:
		case s == "":
			return errors.New("empty path segment")
		case s == "." || s == "..":
			return errors.New(". and .. path segments are not allowed")
		}
	}
	return nil
}

// loadRoadmap parses ROADMAP.md, checks its links against the repository at
// root and its Milestones table against the comparison's milestones.
func loadRoadmap(src []byte, name, root string, doc *Doc) (*roadmap, error) {
	blocks, err := parseMarkdown(src, name, func(dest string) (string, error) { return checkLink(dest, root) })
	if err != nil {
		return nil, err
	}
	if len(blocks) == 0 || blocks[0].Kind != "h1" {
		return nil, fmt.Errorf("%s:1: the file must start with a # title", name)
	}
	rm := &roadmap{Title: blocks[0].Inl}
	ids := map[string]bool{}
	var cur *rmSection
	for _, b := range blocks[1:] {
		switch b.Kind {
		case "h1":
			return nil, fmt.Errorf("%s:%d: only one # title is allowed", name, b.Line)
		case "h2":
			id := "s-" + slug(plain(b.Inl))
			if id == "s-" || ids[id] {
				return nil, fmt.Errorf("%s:%d: section %q has an empty or duplicate id", name, b.Line, plain(b.Inl))
			}
			ids[id] = true
			rm.Sections = append(rm.Sections, rmSection{ID: id, Title: b.Inl})
			cur = &rm.Sections[len(rm.Sections)-1]
		default:
			if cur == nil {
				rm.Intro = append(rm.Intro, b)
			} else {
				cur.Blocks = append(cur.Blocks, b)
			}
		}
	}
	var ms *rmSection
	for i := range rm.Sections {
		if plain(rm.Sections[i].Title) == "Milestones" {
			ms = &rm.Sections[i]
		}
	}
	if ms == nil {
		return nil, fmt.Errorf("%s: no ## Milestones section", name)
	}
	ti := -1
	for i, b := range ms.Blocks {
		if b.Kind == "table" {
			ti = i
			break
		}
	}
	if ti < 0 {
		return nil, fmt.Errorf("%s: the Milestones section has no table", name)
	}
	t := ms.Blocks[ti]
	if !equalStrings(t.HeadText, milestoneCols) {
		return nil, fmt.Errorf("%s:%d: Milestones table header must be %q, got %q", name, t.Line, strings.Join(milestoneCols, " | "), strings.Join(t.HeadText, " | "))
	}
	groups := map[string][]Row{}
	for _, g := range doc.plans() {
		groups[g.Key] = g.Rows
	}
	byNumber := map[int]Milestone{}
	for _, m := range doc.Milestones {
		byNumber[m.Number] = m
	}
	type rowRef struct {
		key    string
		number int
	}
	var refs []rowRef
	var errs []string
	cards := block{Kind: "cards", Line: t.Line}
	for i, row := range t.Rows {
		line := t.RowLines[i]
		v := row[0]
		var m []string
		if len(v) == 1 && v[0].Kind == "link" && len(v[0].Kids) == 1 && v[0].Kids[0].Kind == "text" {
			m = msLinkRE.FindStringSubmatch(v[0].Href)
		}
		if m == nil || !keyRE.MatchString(plain(v)) {
			return nil, fmt.Errorf("%s:%d: the Milestone cell must be a single [X.Y.Z](https://github.com/kentonium3/rrule-go/milestone/N) link", name, line)
		}
		n, _ := strconv.Atoi(m[1])
		key := plain(v)
		refs = append(refs, rowRef{key, n})
		if dm, ok := byNumber[n]; ok && dm.Key != key {
			errs = append(errs, fmt.Sprintf("%s:%d: %s links milestone %d, but docs/features.json says milestone %d is %s", name, line, key, n, n, dm.Key))
		}
		cards.Cards = append(cards.Cards, card{Version: v, Theme: row[1], Content: row[2], Status: row[3], Rows: groups[key]})
	}
	for _, dm := range doc.Milestones {
		found := false
		for _, r := range refs {
			if r.key == dm.Key && r.number == dm.Number {
				found = true
			}
		}
		if !found {
			errs = append(errs, fmt.Sprintf("%s: docs/features.json milestone %s (milestone %d) has no row in the Milestones table", name, dm.Key, dm.Number))
		}
	}
	if len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "\n"))
	}
	ms.Blocks[ti] = cards
	return rm, nil
}

// readRoadmap loads the roadmap file; repository links resolve against its directory.
func readRoadmap(path string, doc *Doc) (*roadmap, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return loadRoadmap(src, path, filepath.Dir(path), doc)
}

func renderRoadmapHTML(rm *roadmap) ([]byte, error) {
	t, err := template.New("roadmap").Funcs(template.FuncMap{"plain": plain}).Parse(roadmapSource)
	if err != nil {
		return nil, err
	}
	if _, err := t.Parse(siteSource); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, rm); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// slug lowercases s and joins its ASCII letters and digits with hyphens.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteByte(c)
			dash = false
		} else {
			dash = true
		}
	}
	return b.String()
}

// ID is the row's anchor on the comparison page. validate checks it is
// non-empty and unique.
func (r Row) ID() string { return "f-" + slug(r.Feature) }

// equalStrings compares two string slices element by element, so an
// escaped pipe inside a header cell cannot stand in for a column boundary.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
