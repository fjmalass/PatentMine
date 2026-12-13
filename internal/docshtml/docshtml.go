// Package docshtml renders PatentMine's markdown documentation (docs/*.md plus
// root README.md / CHANGELOG.md) into linked, searchable HTML pages in a
// configurable gitignored output directory (default: ./docs-html), reusing the
// FlipVideo docs-html layout, search index, and PatentMine dark theme.
package docshtml

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	goldrenderer "github.com/yuin/goldmark/renderer/html"

	appversion "patentmine/internal/version"
)

//go:embed assets/docs.css assets/docs.js assets/patent_mine.svg
var embeddedAssets embed.FS

const (
	CSSFile         = "docs.css"
	JSFile          = "docs.js"
	FaviconFile     = "patent_mine.svg"
	SearchIndexFile = "search-index.js"
	BuildStampFile  = "build-stamp.js"
	ImagesDir       = "images"

	mdExtension      = ".md"
	htmlExtension    = ".html"
	docsFooterOpen   = `<footer class="docs-footer">`
	tableIDInfix     = "-table-"
	tableIntroAnchor = "intro"
	columnSeparator  = " · "
)

var extraDocPages = []string{
	"README.md",
	"CHANGELOG.md",
}

var (
	linkRe           = regexp.MustCompile(`\]\(([^)]+)\)`)
	headingRe        = regexp.MustCompile(`<h([1-6])([^>]*)>(.*?)</h[1-6]>`)
	tagRe            = regexp.MustCompile(`<[^>]+>`)
	alertRe          = regexp.MustCompile(`(?m)^> \[!(?:NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*\n`)
	headingOrTableRe = regexp.MustCompile(`<h[1-6] id="([^"]*)"|<table\b`)
	anyIDRe          = regexp.MustCompile(`\bid="([^"]*)"`)
	headingIDRe      = regexp.MustCompile(`id="([^"]*)"`)
	tableRe          = regexp.MustCompile(`(?s)<table id="([^"]*)"[^>]*>(.*?)</table>`)
	tableHeadRe      = regexp.MustCompile(`(?s)<thead>(.*?)</thead>`)
	headerCellRe     = regexp.MustCompile(`(?s)<th[^>]*>(.*?)</th>`)
	mermaidCodeRe    = regexp.MustCompile(`(?s)<pre><code class="language-mermaid">.*?</code></pre>`)
)

const (
	tableFilterDiv = `<div class="table-filter"><input type="search" placeholder="Filter rows…" aria-label="Filter table rows"></div>`
	pageSearchDiv  = `<div class="page-search"><input type="search" id="page-search" placeholder="Search all docs…" aria-label="Search all docs"><label><input type="checkbox" id="page-search-this-file"> this file only</label><label><input type="checkbox" id="page-search-titles"> titles and table headers</label><label><input type="checkbox" id="page-search-regex"> regex</label><div class="page-search-status" aria-live="polite"></div><div class="page-search-results" aria-live="polite"></div></div>`
)

// Options controls one Generate run.
type Options struct {
	SrcDir      string
	DstDir      string
	TableSearch bool
	PageSearch  bool
}

type pageJob struct {
	srcPath  string
	pageName string
}

type renderedPage struct {
	job  pageJob
	body string
}

type searchSection struct {
	Page    string        `json:"p"`
	Title   string        `json:"t"`
	Heading string        `json:"h"`
	Anchor  string        `json:"a"`
	Text    string        `json:"x"`
	Tables  []searchTable `json:"tb,omitempty"`
}

type searchTable struct {
	Anchor  string `json:"a"`
	Columns string `json:"c"`
}

type buildStamp struct {
	Version  string `json:"version"`
	Rendered string `json:"rendered"`
}

// Generate renders every *.md in opts.SrcDir (plus root README.md/CHANGELOG.md
// if present) into linked HTML pages in opts.DstDir, copying the embedded CSS,
// JS, and SVG favicon. Returns the number of pages written.
func Generate(opts Options) (int, error) {
	if strings.TrimSpace(opts.SrcDir) == "" {
		return 0, fmt.Errorf("docshtml: source directory is required")
	}
	if strings.TrimSpace(opts.DstDir) == "" {
		return 0, fmt.Errorf("docshtml: destination directory is required")
	}

	entries, err := os.ReadDir(opts.SrcDir)
	if err != nil {
		return 0, fmt.Errorf("docshtml: read source dir %s: %w", opts.SrcDir, err)
	}
	var mdNames []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), mdExtension) {
			continue
		}
		mdNames = append(mdNames, e.Name())
	}
	sort.Strings(mdNames)
	if len(mdNames) == 0 {
		return 0, fmt.Errorf("docshtml: no %s files found in %s", mdExtension, opts.SrcDir)
	}

	docs := make(map[string]bool, len(mdNames))
	var jobs []pageJob
	for _, name := range mdNames {
		stem := strings.TrimSuffix(name, mdExtension)
		docs[stem] = true
		jobs = append(jobs, pageJob{
			srcPath:  filepath.Join(opts.SrcDir, name),
			pageName: stem + htmlExtension,
		})
	}

	rootDir := filepath.Dir(filepath.Clean(opts.SrcDir))
	extras := make(map[string]string)
	var extraNames []string
	for _, rel := range extraDocPages {
		full := filepath.Join(rootDir, rel)
		if st, err := os.Stat(full); err != nil || st.IsDir() {
			continue
		}
		pageName := strings.ReplaceAll(strings.TrimSuffix(rel, mdExtension), "/", "-") + htmlExtension
		extras[filepath.ToSlash(filepath.Clean(rel))] = pageName
		extraNames = append(extraNames, rel)
		jobs = append(jobs, pageJob{srcPath: full, pageName: pageName})
	}

	if err := os.MkdirAll(opts.DstDir, 0o755); err != nil {
		return 0, fmt.Errorf("docshtml: create %s: %w", opts.DstDir, err)
	}

	for _, asset := range []string{CSSFile, JSFile, FaviconFile} {
		data, err := embeddedAssets.ReadFile("assets/" + asset)
		if err != nil {
			return 0, fmt.Errorf("docshtml: read embedded %s: %w", asset, err)
		}
		if err := writeIfChanged(filepath.Join(opts.DstDir, asset), data, 0o644); err != nil {
			return 0, err
		}
	}
	if err := copyImages(opts.SrcDir, opts.DstDir); err != nil {
		return 0, err
	}

	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(goldrenderer.WithUnsafe()),
	)

	var rendered []renderedPage
	for _, job := range jobs {
		src, err := os.ReadFile(job.srcPath)
		if err != nil {
			return 0, fmt.Errorf("docshtml: read %s: %w", job.srcPath, err)
		}
		src = alertRe.ReplaceAll(src, nil)
		src = rewriteLinks(opts.SrcDir, job.srcPath, src, docs, extras)
		var buf bytes.Buffer
		if err := md.Convert(src, &buf); err != nil {
			return 0, fmt.Errorf("docshtml: render %s: %w", job.srcPath, err)
		}
		body := assignTableIDs(assignHeadingIDs(buf.String()))
		if opts.TableSearch {
			body = addTableFilters(body)
		}
		rendered = append(rendered, renderedPage{job: job, body: body})
	}

	if err := writeSearchIndex(opts.DstDir, rendered, opts.PageSearch); err != nil {
		return 0, err
	}
	if err := writeBuildStamp(opts.DstDir); err != nil {
		return 0, err
	}

	navItems := make([]string, 0, len(mdNames)+len(extraNames))
	navItems = append(navItems, mdNames...)
	navItems = append(navItems, extraNames...)

	written := make(map[string]bool, len(rendered)+1)
	for _, r := range rendered {
		stem := strings.TrimSuffix(filepath.Base(r.job.pageName), htmlExtension)
		page := pageShell(stem, r.body, navItems, opts.PageSearch)
		if err := writeIfChanged(filepath.Join(opts.DstDir, r.job.pageName), []byte(page), 0o644); err != nil {
			return 0, err
		}
		written[r.job.pageName] = true
	}

	// Write index.html redirecting to 01_README.html (or first doc).
	landing := strings.TrimSuffix(mdNames[0], mdExtension) + htmlExtension
	if docs["01_README"] {
		landing = "01_README.html"
	}
	indexHTML := fmt.Sprintf("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n  <meta charset=\"UTF-8\">\n  <meta http-equiv=\"refresh\" content=\"0; url=%s\">\n  <link rel=\"icon\" type=\"image/svg+xml\" href=\"%s\">\n  <title>PatentMine docs</title>\n</head>\n<body>\n  <p>Redirecting to <a href=\"%s\">%s</a>…</p>\n  %sGenerated index</footer>\n</body>\n</html>\n",
		html.EscapeString(landing), FaviconFile, html.EscapeString(landing), html.EscapeString(landing), docsFooterOpen)
	if err := writeIfChanged(filepath.Join(opts.DstDir, "index.html"), []byte(indexHTML), 0o644); err != nil {
		return 0, err
	}
	written["index.html"] = true

	if err := removeOldPages(opts.DstDir, written); err != nil {
		return 0, err
	}
	return len(rendered), nil
}

func githubSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '_' || r == '-':
			b.WriteRune(r)
		case r == ' ' || r == '\t':
			b.WriteByte('-')
		}
	}
	return b.String()
}

func assignHeadingIDs(body string) string {
	used := map[string]int{}
	idAttrRe := regexp.MustCompile(`\s*id="[^"]*"`)
	return headingRe.ReplaceAllStringFunc(body, func(el string) string {
		m := headingRe.FindStringSubmatch(el)
		level, attrs, content := m[1], m[2], m[3]
		text := html.UnescapeString(tagRe.ReplaceAllString(content, ""))
		slug := githubSlug(text)
		if slug == "" {
			return el
		}
		n := used[slug]
		used[slug] = n + 1
		if n > 0 {
			slug = fmt.Sprintf("%s-%d", slug, n)
		}
		attrs = idAttrRe.ReplaceAllString(attrs, "")
		return fmt.Sprintf("<h%s id=%q%s>%s</h%s>", level, slug, attrs, content, level)
	})
}

func assignTableIDs(body string) string {
	used := map[string]bool{}
	for _, m := range anyIDRe.FindAllStringSubmatch(body, -1) {
		used[m[1]] = true
	}
	var out strings.Builder
	anchor, n, last := tableIntroAnchor, 0, 0
	for _, loc := range headingOrTableRe.FindAllStringSubmatchIndex(body, -1) {
		if loc[2] >= 0 {
			anchor, n = body[loc[2]:loc[3]], 0
			continue
		}
		n++
		id := anchor + tableIDInfix + strconv.Itoa(n)
		for k := 2; used[id]; k++ {
			id = anchor + tableIDInfix + strconv.Itoa(n) + "-" + strconv.Itoa(k)
		}
		used[id] = true
		out.WriteString(body[last:loc[1]])
		out.WriteString(` id="` + id + `"`)
		last = loc[1]
	}
	out.WriteString(body[last:])
	return out.String()
}

func addTableFilters(body string) string {
	const open = "<table"
	var out strings.Builder
	rest := body
	for {
		i := strings.Index(rest, open)
		if i < 0 {
			out.WriteString(rest)
			return out.String()
		}
		after := rest[i+len(open):]
		if after == "" || (after[0] != ' ' && after[0] != '>' && after[0] != '\n' && after[0] != '\t') {
			out.WriteString(rest[:i+len(open)])
			rest = after
			continue
		}
		end := strings.Index(after, ">")
		if end < 0 {
			out.WriteString(rest[i:])
			return out.String()
		}
		out.WriteString(rest[:i])
		out.WriteString(tableFilterDiv + "\n")
		out.WriteString(rest[i : i+len(open)+end+1])
		rest = after[end+1:]
	}
}

func rewriteLinks(srcDir, srcPath string, src []byte, docs map[string]bool, extras map[string]string) []byte {
	rootDir := filepath.Dir(filepath.Clean(srcDir))
	srcFileDir := filepath.Dir(srcPath)
	return linkRe.ReplaceAllFunc(src, func(m []byte) []byte {
		target := string(m[2 : len(m)-1])
		path, frag, _ := strings.Cut(target, "#")
		if !strings.HasSuffix(path, mdExtension) || strings.Contains(path, "://") {
			return m
		}
		abs := filepath.Join(srcFileDir, path)
		if filepath.Dir(abs) == filepath.Clean(srcDir) {
			if base := strings.TrimSuffix(filepath.Base(abs), mdExtension); docs[base] {
				return rewriteTarget(base+htmlExtension, frag)
			}
			return m
		}
		rel, err := filepath.Rel(rootDir, abs)
		if err != nil {
			return m
		}
		if page, ok := extras[filepath.ToSlash(filepath.Clean(rel))]; ok {
			return rewriteTarget(page, frag)
		}
		return m
	})
}

func rewriteTarget(page, frag string) []byte {
	out := "](" + page
	if frag != "" {
		out += "#" + frag
	}
	return []byte(out + ")")
}

func sectionTables(s string) []searchTable {
	var tables []searchTable
	for _, t := range tableRe.FindAllStringSubmatch(s, -1) {
		head := tableHeadRe.FindStringSubmatch(t[2])
		if head == nil {
			continue
		}
		var names []string
		for _, cell := range headerCellRe.FindAllStringSubmatch(head[1], -1) {
			if name := sectionText(cell[1]); name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			tables = append(tables, searchTable{Anchor: t[1], Columns: strings.Join(names, columnSeparator)})
		}
	}
	return tables
}

func sectionText(s string) string {
	s = mermaidCodeRe.ReplaceAllString(s, " ")
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

func buildSearchIndex(pages []renderedPage) []searchSection {
	var out []searchSection
	for _, p := range pages {
		title := strings.TrimSuffix(filepath.Base(p.job.pageName), htmlExtension)
		starts := []int{0}
		var heads []string
		for _, loc := range headingRe.FindAllStringSubmatchIndex(p.body, -1) {
			starts = append(starts, loc[0])
			heads = append(heads, p.body[loc[0]:loc[1]])
		}
		starts = append(starts, len(p.body))
		for i := 0; i+1 < len(starts); i++ {
			chunk := p.body[starts[i]:starts[i+1]]
			heading, anchor := "", ""
			if i > 0 && i-1 < len(heads) {
				if m := headingRe.FindStringSubmatch(heads[i-1]); len(m) == 4 {
					heading = strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(m[3], "")))
					if id := headingIDRe.FindStringSubmatch(m[2]); len(id) == 2 {
						anchor = id[1]
					}
				}
			}
			if text := sectionText(chunk); text != "" {
				out = append(out, searchSection{
					Page:    p.job.pageName,
					Title:   title,
					Heading: heading,
					Anchor:  anchor,
					Text:    text,
					Tables:  sectionTables(chunk),
				})
			}
		}
	}
	return out
}

func writeSearchIndex(dstDir string, pages []renderedPage, pageSearch bool) error {
	path := filepath.Join(dstDir, SearchIndexFile)
	if !pageSearch {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	index := buildSearchIndex(pages)
	if index == nil {
		index = []searchSection{}
	}
	raw, err := json.Marshal(index)
	if err != nil {
		return fmt.Errorf("docshtml: encode search index: %w", err)
	}
	return writeIfChanged(path, append([]byte("window.docsSearchIndex = "), append(raw, ';', '\n')...), 0o644)
}

func writeBuildStamp(dstDir string) error {
	raw, err := json.Marshal(buildStamp{
		Version:  appversion.String(),
		Rendered: time.Now().UTC().Format("2006-01-02 15:04 UTC"),
	})
	if err != nil {
		return fmt.Errorf("docshtml: encode build stamp: %w", err)
	}
	return writeIfChanged(filepath.Join(dstDir, BuildStampFile), append([]byte("window.docsBuild = "), append(raw, ';', '\n')...), 0o644)
}

func pageShell(name, body string, navItems []string, pageSearch bool) string {
	var nav strings.Builder
	for _, mdName := range navItems {
		pageName := strings.TrimSuffix(mdName, mdExtension)
		active := ""
		if pageName == name {
			active = ` class="active"`
		}
		nav.WriteString(`        <a href="` + html.EscapeString(pageName) + `.html"` + active + `>` + html.EscapeString(pageName) + "</a>\n")
	}
	searchBox := ""
	indexScript := ""
	if pageSearch {
		searchBox = "      " + pageSearchDiv + "\n"
		indexScript = `  <script src="` + SearchIndexFile + `" defer></script>` + "\n"
	}
	return "<!DOCTYPE html>\n" +
		`<html lang="en">` + "\n" +
		"<head>\n" +
		`  <meta charset="UTF-8">` + "\n" +
		`  <meta name="viewport" content="width=device-width, initial-scale=1">` + "\n" +
		`  <link rel="icon" type="image/svg+xml" href="` + FaviconFile + `">` + "\n" +
		"  <title>PatentMine docs — " + html.EscapeString(name) + "</title>\n" +
		`  <link rel="stylesheet" href="` + CSSFile + `">` + "\n" +
		"</head>\n" +
		"<body>\n" +
		`  <div class="app-shell">` + "\n" +
		`    <aside class="sidebar">` + "\n" +
		`      <a class="sidebar-brand" href="index.html"><img src="` + FaviconFile + `" alt="PatentMine"><h1>PatentMine docs</h1></a>` + "\n" +
		searchBox +
		`      <div class="sidebar-version" id="docs-build"></div>` + "\n" +
		"      <nav>\n" + nav.String() + "      </nav>\n" +
		"    </aside>\n" +
		`    <main class="main">` + "\n" +
		"      <article>\n" + body + "\n      </article>\n" +
		"      " + docsFooterOpen + "Generated from docs/*.md — the markdown is the source of truth; this rendering is disposable (just docs-html).</footer>\n" +
		"    </main>\n" +
		"  </div>\n" +
		indexScript +
		`  <script src="` + BuildStampFile + `" defer></script>` + "\n" +
		`  <script src="` + JSFile + `" defer></script>` + "\n" +
		`  <script type="module">import mermaid from "https://cdn.jsdelivr.net/npm/mermaid@10/dist/mermaid.esm.min.mjs"; mermaid.initialize({startOnLoad:true, theme:"dark"});</script>` + "\n" +
		"</body>\n" +
		"</html>\n"
}

func copyImages(srcDir, dstDir string) error {
	from := filepath.Join(srcDir, ImagesDir)
	if _, err := os.Stat(from); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		dst := filepath.Join(dstDir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return writeIfChanged(dst, data, 0o644)
	})
}

func removeOldPages(dstDir string, written map[string]bool) error {
	entries, err := os.ReadDir(dstDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), htmlExtension) || written[e.Name()] {
			continue
		}
		p := filepath.Join(dstDir, e.Name())
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if !bytes.Contains(raw, []byte(docsFooterOpen)) {
			continue
		}
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return nil
}

func writeIfChanged(path string, content []byte, perm os.FileMode) error {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, content) {
		return nil
	}
	return os.WriteFile(path, content, perm)
}
