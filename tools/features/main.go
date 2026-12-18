// Command features validates docs/features.json and renders the feature
// comparison as markdown (docs/features.md) and as a static HTML page. It also
// checks the hand-written ROADMAP.md and renders it as a second page.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func itoa(n int) string { return strconv.Itoa(n) }

func run(args []string, stdout, stderr io.Writer) int {
	usage := "usage: go run ./tools/features {check|generate|html -o DIR} [-data docs/features.json] [-md docs/features.md] [-roadmap ROADMAP.md]"
	if len(args) == 0 || (args[0] != "check" && args[0] != "generate" && args[0] != "html") {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	dataPath := flags.String("data", "docs/features.json", "comparison data")
	mdPath := flags.String("md", "docs/features.md", "generated markdown")
	outDir := flags.String("o", "", "output directory for html")
	rmPath := flags.String("roadmap", "ROADMAP.md", "hand-written roadmap, rendered as roadmap.html")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if flags.NArg() != 0 || (args[0] == "html") != (*outDir != "") {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	f, err := os.Open(*dataPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	doc, err := load(f)
	f.Close()
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", *dataPath, err)
		return 1
	}
	var rm *roadmap
	if args[0] != "generate" {
		if rm, err = readRoadmap(*rmPath, doc); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	switch args[0] {
	case "check":
		want := renderMarkdown(doc)
		got, err := os.ReadFile(*mdPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if !bytes.Equal(got, want) {
			fmt.Fprintf(stderr, "%s is stale: run go run ./tools/features generate\n", *mdPath)
			return 1
		}
		if _, err := renderHTML(doc); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if _, err := renderRoadmapHTML(rm); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "%s: valid; %s: up to date; %s: valid\n", *dataPath, *mdPath, *rmPath)
	case "generate":
		if err := os.WriteFile(*mdPath, renderMarkdown(doc), 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "wrote %s\n", *mdPath)
	case "html":
		page, err := renderHTML(doc)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		rmPage, err := renderRoadmapHTML(rm)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := os.MkdirAll(*outDir, 0o755); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		for _, f := range []struct {
			name string
			b    []byte
		}{{"index.html", page}, {"roadmap.html", rmPage}} {
			out := filepath.Join(*outDir, f.name)
			if err := os.WriteFile(out, f.b, 0o644); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			fmt.Fprintf(stdout, "wrote %s\n", out)
		}
	}
	return 0
}
