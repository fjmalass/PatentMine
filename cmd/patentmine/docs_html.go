package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"patentmine/internal/docshtml"
)

func runDocsHTML(args []string) int {
	cwd, err := os.Getwd()
	if err != nil {
		return fail(err)
	}

	docsRoot := strings.TrimSpace(os.Getenv("PATENTMINE_DOCS_DIR"))
	if docsRoot == "" {
		docsRoot = cwd
	}
	defaultSrc := filepath.Join(docsRoot, "docs")

	defaultOut := strings.TrimSpace(os.Getenv("PATENTMINE_DOCS_HTML_DIR"))
	if defaultOut == "" {
		defaultOut = filepath.Join(cwd, "docs-html")
	}

	fs := flag.NewFlagSet("docs-html", flag.ContinueOnError)
	srcDir := fs.String("src", defaultSrc, "source directory containing *.md files")
	outDir := fs.String("out", defaultOut, "output directory for generated HTML (also configurable via PATENTMINE_DOCS_HTML_DIR)")
	pageSearch := fs.Bool("page-search", true, "include global sidebar search and search-index.js")
	tableSearch := fs.Bool("table-search", true, "include per-table row filter boxes")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	n, err := docshtml.Generate(docshtml.Options{
		SrcDir:      *srcDir,
		DstDir:      *outDir,
		PageSearch:  *pageSearch,
		TableSearch: *tableSearch,
	})
	if err != nil {
		return fail(err)
	}
	fmt.Printf("rendered %d markdown pages -> %s/index.html\n", n, *outDir)
	return 0
}
