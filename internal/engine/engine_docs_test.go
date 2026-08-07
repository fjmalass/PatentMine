package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"patentmine/internal/proto"
	"patentmine/internal/store"
)

func TestDocsListAndGet(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "README.md"), "# Root Readme\nbody")
	mustWriteFile(t, filepath.Join(root, "CHANGELOG.md"), "# Changes\nbody")
	mustWriteFile(t, filepath.Join(root, "docs", "00_HOW_TO_TUI.md"), "# TUI Guide\nbody")
	mustWriteFile(t, filepath.Join(root, "docs", "nested", "ignore.md"), "# Ignore\nbody")
	mustWriteFile(t, filepath.Join(root, "docs", "ignore.txt"), "not markdown")

	eng := New(context.Background(), nil, nil, WithDocsDir(root))
	defer eng.Close()

	list, err := eng.ListDocs(context.Background())
	if err != nil {
		t.Fatalf("ListDocs: %v", err)
	}
	got := make([]string, 0, len(list.Docs))
	for _, doc := range list.Docs {
		got = append(got, doc.ID)
	}
	want := []string{"README.md", "CHANGELOG.md", "docs/00_HOW_TO_TUI.md"}
	if len(got) != len(want) {
		t.Fatalf("doc IDs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("doc IDs = %v, want %v", got, want)
		}
	}

	res, err := eng.GetDoc(context.Background(), proto.DocsGetParams{ID: "README"})
	if err != nil {
		t.Fatalf("GetDoc README: %v", err)
	}
	if res.Doc.ID != "README.md" || res.Doc.Title != "Root Readme" || res.Mode != "preview" {
		t.Fatalf("GetDoc README = %+v", res)
	}

	if _, err := eng.GetDoc(context.Background(), proto.DocsGetParams{ID: "docs/nested/ignore.md"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetDoc nested err = %v, want ErrNotFound", err)
	}
	if _, err := eng.GetDoc(context.Background(), proto.DocsGetParams{ID: "../README.md"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetDoc traversal err = %v, want ErrNotFound", err)
	}
}

func TestRenderDocHTML(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "README.md"), "# Root Readme\n\n- one\n- two\n\n```mermaid\nflowchart TD\n  A-->B\n```\n\n[Guide](docs/guide.md#intro)\n\n[Web](https://example.com)\n\n[Bad](javascript:alert(1))\n\n<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>")
	mustWriteFile(t, filepath.Join(root, "docs", "guide.md"), "# Guide\n")
	eng := New(context.Background(), nil, nil, WithDocsDir(root))
	defer eng.Close()

	res, err := eng.RenderDocHTML(context.Background(), proto.DocsRenderHTMLParams{
		ID: "README.md",
		Links: map[string]string{
			"README.md":     "README.md.html",
			"docs/guide.md": "docs_guide.md.html",
		},
	})
	if err != nil {
		t.Fatalf("RenderDocHTML: %v", err)
	}
	if res.Doc.ID != "README.md" {
		t.Fatalf("doc ID = %q, want README.md", res.Doc.ID)
	}
	for _, want := range []string{"<!doctype html>", "<title>Root Readme</title>", "<h1 id=\"root-readme\">Root Readme</h1>", "<li>one</li>", "language-mermaid", "https://cdn.jsdelivr.net/npm/mermaid@11.16.0/dist/mermaid.esm.min.mjs", "securityLevel: 'strict'", "flowchart: { htmlLabels: false }", "suppressErrorRendering: true", "href=\"docs_guide.md.html#intro\"", "href=\"https://example.com\""} {
		if !strings.Contains(res.HTML, want) {
			t.Fatalf("rendered HTML missing %q:\n%s", want, res.HTML)
		}
	}
	for _, forbidden := range []string{"onerror", "javascript:alert", "alert(1)"} {
		if strings.Contains(strings.ToLower(res.HTML), forbidden) {
			t.Fatalf("rendered HTML contains unsafe %q:\n%s", forbidden, res.HTML)
		}
	}
}

func TestRenderDocHTMLRejectsUnsafeLinkMapTargets(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "README.md"), "# Root\n\n[Guide](docs/guide.md)")
	mustWriteFile(t, filepath.Join(root, "docs", "guide.md"), "# Guide\n")
	eng := New(context.Background(), nil, nil, WithDocsDir(root))
	defer eng.Close()

	res, err := eng.RenderDocHTML(context.Background(), proto.DocsRenderHTMLParams{
		ID: "README.md",
		Links: map[string]string{
			"docs/guide.md": `guide.html" onclick="alert(1)`,
		},
	})
	if err != nil {
		t.Fatalf("RenderDocHTML: %v", err)
	}
	for _, forbidden := range []string{"onclick", "alert(1)", `guide.html"`} {
		if strings.Contains(strings.ToLower(res.HTML), strings.ToLower(forbidden)) {
			t.Fatalf("rendered HTML contains unsafe link-map target %q:\n%s", forbidden, res.HTML)
		}
	}
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}
