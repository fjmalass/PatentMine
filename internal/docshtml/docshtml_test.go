package docshtml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateLinksSearchIconAndCleanup(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "docs")
	dstDir := filepath.Join(root, "docs-html")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatalf("mkdir src: %v", err)
	}

	doc1 := "# Intro\n\n> [!NOTE]\n> Important note.\n\nSee [Architecture](./02_ARCH.md#section-one) and [Root README](../README.md).\n\n| Col A | Col B |\n| --- | --- |\n| 1 | 2 |\n"
	doc2 := "# Architecture\n\n## Section One\n\n```mermaid\nflowchart LR\n  A --> B\n```\n"
	readme := "# PatentMine\n\nStart with [Intro](./docs/01_README.md).\n"

	_ = os.WriteFile(filepath.Join(srcDir, "01_README.md"), []byte(doc1), 0o644)
	_ = os.WriteFile(filepath.Join(srcDir, "02_ARCH.md"), []byte(doc2), 0o644)
	_ = os.WriteFile(filepath.Join(root, "README.md"), []byte(readme), 0o644)

	// Pre-populate a stale generated page and an unrelated user HTML file.
	_ = os.MkdirAll(dstDir, 0o755)
	_ = os.WriteFile(filepath.Join(dstDir, "stale.html"), []byte("<html>"+docsFooterOpen+"old</footer></html>"), 0o644)
	_ = os.WriteFile(filepath.Join(dstDir, "custom.html"), []byte("<html>keep me</html>"), 0o644)

	count, err := Generate(Options{
		SrcDir:      srcDir,
		DstDir:      dstDir,
		TableSearch: true,
		PageSearch:  true,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if count != 3 {
		t.Fatalf("Generate count = %d, want 3 (2 docs + README.md)", count)
	}

	// Verify assets + icon + index + search index + build stamp exist.
	for _, name := range []string{CSSFile, JSFile, FaviconFile, SearchIndexFile, BuildStampFile, "index.html", "01_README.html", "02_ARCH.html", "README.html"} {
		if _, err := os.Stat(filepath.Join(dstDir, name)); err != nil {
			t.Errorf("expected output file %s: %v", name, err)
		}
	}

	// Verify link rewriting, GitHub alert stripping, favicon, and table filter.
	raw1, _ := os.ReadFile(filepath.Join(dstDir, "01_README.html"))
	html1 := string(raw1)
	if !strings.Contains(html1, `href="02_ARCH.html#section-one"`) {
		t.Errorf("expected rewritten sibling link to 02_ARCH.html#section-one")
	}
	if !strings.Contains(html1, `href="README.html"`) {
		t.Errorf("expected rewritten link to README.html")
	}
	if strings.Contains(html1, "[!NOTE]") {
		t.Errorf("expected GitHub alert marker [!NOTE] to be stripped")
	}
	if !strings.Contains(html1, `href="patent_mine.svg"`) {
		t.Errorf("expected patent_mine.svg link in page head")
	}
	if !strings.Contains(html1, `class="table-filter"`) {
		t.Errorf("expected table filter box before table")
	}

	// Verify stale generated page was removed and unrelated custom.html kept.
	if _, err := os.Stat(filepath.Join(dstDir, "stale.html")); !os.IsNotExist(err) {
		t.Errorf("expected stale.html to be removed")
	}
	if _, err := os.Stat(filepath.Join(dstDir, "custom.html")); err != nil {
		t.Errorf("expected custom.html to be preserved")
	}

	// Verify search index excludes mermaid source but includes prose.
	idxBytes, _ := os.ReadFile(filepath.Join(dstDir, SearchIndexFile))
	idx := string(idxBytes)
	if strings.Contains(idx, "flowchart LR") {
		t.Errorf("expected mermaid source to be excluded from search index")
	}
	if !strings.Contains(idx, "Important note.") {
		t.Errorf("expected prose in search index")
	}
}
