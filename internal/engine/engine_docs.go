package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	gmtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"patentmine/internal/proto"
	"patentmine/internal/store"
)

// ListDocs returns the project-level markdown documents visible to clients.
func (e *Engine) ListDocs(ctx context.Context) (proto.DocsListResult, error) {
	if strings.TrimSpace(e.docsDir) == "" {
		return proto.DocsListResult{}, errors.New("engine: docs directory not configured")
	}
	if err := ctx.Err(); err != nil {
		return proto.DocsListResult{}, err
	}

	var docs []proto.DocSummary
	for _, name := range []string{"README.md", "CHANGELOG.md"} {
		path := filepath.Join(e.docsDir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			docs = append(docs, proto.DocSummary{ID: name, Title: markdownTitle(path, name)})
		}
	}

	docsDir := filepath.Join(e.docsDir, "docs")
	entries, err := os.ReadDir(docsDir)
	if err != nil && !os.IsNotExist(err) {
		return proto.DocsListResult{}, fmt.Errorf("engine: list docs: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			continue
		}
		id := filepath.ToSlash(filepath.Join("docs", entry.Name()))
		docs = append(docs, proto.DocSummary{ID: id, Title: markdownTitle(filepath.Join(docsDir, entry.Name()), entry.Name())})
	}
	slices.SortStableFunc(docs, func(a, b proto.DocSummary) int {
		return strings.Compare(docSortKey(a.ID), docSortKey(b.ID))
	})
	return proto.DocsListResult{Docs: docs}, nil
}

// GetDoc returns one project-level markdown document by ID.
func (e *Engine) GetDoc(ctx context.Context, params proto.DocsGetParams) (proto.DocsGetResult, error) {
	if strings.TrimSpace(e.docsDir) == "" {
		return proto.DocsGetResult{}, errors.New("engine: docs directory not configured")
	}
	if err := ctx.Err(); err != nil {
		return proto.DocsGetResult{}, err
	}
	id := cleanDocID(params.ID)
	path, ok := e.docPath(id)
	if !ok {
		return proto.DocsGetResult{}, store.ErrNotFound
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return proto.DocsGetResult{}, store.ErrNotFound
		}
		return proto.DocsGetResult{}, fmt.Errorf("engine: read doc: %w", err)
	}
	mode := strings.ToLower(strings.TrimSpace(params.Mode))
	if mode == "" {
		mode = "preview"
	}
	if mode != "preview" && mode != "raw" {
		return proto.DocsGetResult{}, fmt.Errorf("engine: unsupported docs mode %q", params.Mode)
	}
	return proto.DocsGetResult{
		Doc:     proto.DocSummary{ID: id, Title: markdownTitle(path, filepath.Base(id))},
		Content: string(data),
		Mode:    mode,
	}, nil
}

// RenderDocHTML returns a complete browser-ready HTML preview for one doc.
func (e *Engine) RenderDocHTML(ctx context.Context, params proto.DocsRenderHTMLParams) (proto.DocsRenderHTMLResult, error) {
	res, err := e.GetDoc(ctx, proto.DocsGetParams{ID: params.ID, Mode: "raw"})
	if err != nil {
		return proto.DocsRenderHTMLResult{}, err
	}

	var body bytes.Buffer
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
			parser.WithASTTransformers(util.Prioritized(docLinkRewriter{baseID: res.Doc.ID, links: params.Links}, 100)),
		),
		goldmark.WithRendererOptions(gmhtml.WithXHTML()),
	)
	if err := md.Convert([]byte(res.Content), &body); err != nil {
		return proto.DocsRenderHTMLResult{}, fmt.Errorf("engine: render doc html: %w", err)
	}

	page := docHTMLPage(res.Doc, body.String())
	return proto.DocsRenderHTMLResult{Doc: res.Doc, HTML: page}, nil
}

type docLinkRewriter struct {
	baseID string
	links  map[string]string
}

func (r docLinkRewriter) Transform(node *ast.Document, _ gmtext.Reader, _ parser.Context) {
	if len(r.links) == 0 {
		return
	}
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		link, ok := n.(*ast.Link)
		if !ok {
			return ast.WalkContinue, nil
		}
		rewritten := r.rewrite(string(link.Destination))
		if rewritten != "" {
			link.Destination = []byte(rewritten)
		}
		return ast.WalkContinue, nil
	})
}

func (r docLinkRewriter) rewrite(raw string) string {
	if strings.TrimSpace(raw) == "" || strings.HasPrefix(raw, "#") || strings.HasPrefix(raw, "//") {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err == nil && parsed.Scheme != "" {
		return ""
	}
	href, frag, hasFrag := strings.Cut(raw, "#")
	if href == "" {
		return ""
	}
	if decoded, err := url.PathUnescape(href); err == nil {
		href = decoded
	}
	candidate := resolveDocLinkID(r.baseID, href)
	if candidate == "" {
		return ""
	}
	rewritten, ok := r.links[candidate]
	if !ok {
		return ""
	}
	if !safeDocHTMLLinkTarget(rewritten) {
		return ""
	}
	if hasFrag {
		return rewritten + "#" + frag
	}
	return rewritten
}

func safeDocHTMLLinkTarget(target string) bool {
	target = strings.TrimSpace(target)
	if !strings.HasSuffix(target, ".html") || target == ".html" || strings.Contains(target, "..") {
		return false
	}
	for _, r := range target {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			continue
		}
		switch r {
		case '.', '_', '-':
			continue
		default:
			return false
		}
	}
	return true
}

func resolveDocLinkID(baseID, href string) string {
	href = filepath.ToSlash(strings.TrimSpace(href))
	if href == "" {
		return ""
	}
	if strings.Contains(href, "?") {
		return ""
	}
	if strings.HasPrefix(href, "/") {
		href = strings.TrimLeft(href, "/")
		return cleanDocID(path.Clean(href))
	}
	baseDir := path.Dir(filepath.ToSlash(baseID))
	if baseDir == "." {
		baseDir = ""
	}
	return cleanDocID(path.Clean(path.Join(baseDir, href)))
}

func (e *Engine) docPath(id string) (string, bool) {
	if id == "README.md" || id == "CHANGELOG.md" {
		return filepath.Join(e.docsDir, id), true
	}
	if strings.HasPrefix(id, "docs/") && strings.Count(id, "/") == 1 && strings.EqualFold(filepath.Ext(id), ".md") {
		return filepath.Join(e.docsDir, filepath.FromSlash(id)), true
	}
	return "", false
}

func cleanDocID(id string) string {
	id = filepath.ToSlash(strings.TrimSpace(id))
	id = strings.TrimPrefix(id, "/")
	if id == "README" || id == "CHANGELOG" {
		id += ".md"
	}
	return id
}

func markdownTitle(path, fallback string) string {
	data, err := os.ReadFile(path)
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "# ") {
				return strings.TrimSpace(strings.TrimPrefix(line, "# "))
			}
		}
	}
	fallback = strings.TrimSuffix(filepath.Base(fallback), filepath.Ext(fallback))
	fallback = strings.ReplaceAll(fallback, "_", " ")
	fallback = strings.ReplaceAll(fallback, "-", " ")
	return fallback
}

func docSortKey(id string) string {
	switch id {
	case "README.md":
		return "00"
	case "CHANGELOG.md":
		return "01"
	default:
		return "02/" + id
	}
}

func docHTMLPage(doc proto.DocSummary, body string) string {
	title := doc.Title
	if strings.TrimSpace(title) == "" {
		title = doc.ID
	}
	return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' https://cdn.jsdelivr.net; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; object-src 'none'">
<title>` + html.EscapeString(title) + `</title>
<style>
:root { color-scheme: light dark; --bg: #f7f2ea; --fg: #25201a; --muted: #6f6256; --card: #fffaf2; --line: #dfd1bf; --link: #855a17; }
@media (prefers-color-scheme: dark) { :root { --bg: #171411; --fg: #efe6d8; --muted: #b9aa98; --card: #211c17; --line: #3b3128; --link: #f0b35b; } }
body { margin: 0; background: var(--bg); color: var(--fg); font: 16px/1.65 ui-serif, Georgia, Cambria, "Times New Roman", serif; }
main { box-sizing: border-box; max-width: 920px; margin: 0 auto; padding: 48px 28px 72px; }
article { background: var(--card); border: 1px solid var(--line); border-radius: 18px; padding: 32px; box-shadow: 0 18px 60px rgba(0,0,0,.08); }
h1, h2, h3 { line-height: 1.18; margin-top: 1.7em; }
h1:first-child, h2:first-child, h3:first-child { margin-top: 0; }
a { color: var(--link); }
code, pre { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
pre { overflow-x: auto; padding: 16px; border-radius: 12px; background: rgba(127, 102, 74, .12); }
blockquote { margin-left: 0; padding-left: 18px; border-left: 4px solid var(--line); color: var(--muted); }
table { border-collapse: collapse; width: 100%; display: block; overflow-x: auto; }
th, td { border: 1px solid var(--line); padding: 6px 10px; }
.mermaid { margin: 18px 0; padding: 18px; border-radius: 14px; background: rgba(127, 102, 74, .08); text-align: center; }
.diagram-warning { color: #9f312d; font: 13px/1.4 ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
.doc-meta { color: var(--muted); font: 13px/1.4 ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; margin-bottom: 20px; }
</style>
</head>
<body><main><article><div class="doc-meta">PatentMine docs: ` + html.EscapeString(doc.ID) + `</div>
` + body + `
<script type="module">
const mermaidBlocks = [...document.querySelectorAll('pre > code.language-mermaid, pre > code.language-mmd')];
if (mermaidBlocks.length > 0) {
  try {
    const module = await import('https://cdn.jsdelivr.net/npm/mermaid@11.16.0/dist/mermaid.esm.min.mjs');
    const mermaid = module.default;
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: 'strict',
      theme: matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'default',
      flowchart: { htmlLabels: false },
      suppressErrorRendering: true
    });
    let rendered = 0;
    for (const [index, code] of mermaidBlocks.entries()) {
      const source = code.textContent.trim();
      if (!source) continue;
      try {
        const out = await mermaid.render('doc-mermaid-' + index, source);
        const container = document.createElement('div');
        container.className = 'mermaid';
        container.innerHTML = out.svg;
        code.parentElement.replaceWith(container);
        rendered++;
      } catch (err) {
        const warning = document.createElement('p');
        warning.className = 'diagram-warning';
        warning.textContent = 'Mermaid could not render this diagram: ' + (err?.str || err?.message || 'syntax error');
        code.parentElement.before(warning);
      }
    }
    if (rendered === 0) throw new Error('no Mermaid diagrams rendered');
  } catch (err) {
    const warning = document.createElement('p');
    warning.className = 'diagram-warning';
    warning.textContent = 'Mermaid diagrams could not be rendered; showing source blocks instead.';
    document.querySelector('.doc-meta').after(warning);
  }
}
</script>
</article></main></body>
</html>
`
}
