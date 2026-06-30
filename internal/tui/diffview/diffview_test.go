package diffview

import (
	"strings"
	"testing"
)

func TestParseUnifiedDiff(t *testing.T) {
	diffStr := `--- old.txt
+++ new.txt
@@ -1,4 +1,4 @@
 unchanged line 1
-deleted line 2
+added line 2
 unchanged line 3
`
	parsed := ParseUnifiedDiff(diffStr)
	if parsed.FileA != "old.txt" {
		t.Errorf("expected FileA old.txt, got %s", parsed.FileA)
	}
	if parsed.FileB != "new.txt" {
		t.Errorf("expected FileB new.txt, got %s", parsed.FileB)
	}
	if len(parsed.Hunks) != 1 {
		t.Fatalf("expected 1 hunk, got %d", len(parsed.Hunks))
	}
	h := parsed.Hunks[0]
	if len(h.Lines) != 4 {
		t.Fatalf("expected 4 lines in hunk, got %d", len(h.Lines))
	}
	if h.Lines[0].Kind != LineEqual || h.Lines[0].Text != "unchanged line 1" || h.Lines[0].LineNoA != 1 || h.Lines[0].LineNoB != 1 {
		t.Errorf("unexpected line 0: %+v", h.Lines[0])
	}
	if h.Lines[1].Kind != LineDelete || h.Lines[1].Text != "deleted line 2" || h.Lines[1].LineNoA != 2 || h.Lines[1].LineNoB != 0 {
		t.Errorf("unexpected line 1: %+v", h.Lines[1])
	}
	if h.Lines[2].Kind != LineInsert || h.Lines[2].Text != "added line 2" || h.Lines[2].LineNoA != 0 || h.Lines[2].LineNoB != 2 {
		t.Errorf("unexpected line 2: %+v", h.Lines[2])
	}
}

func TestRenderUnified(t *testing.T) {
	diffStr := `--- old.txt
+++ new.txt
@@ -1,4 +1,4 @@
 unchanged line 1
-deleted line 2
+added line 2
 unchanged line 3
`
	opts := Options{
		Width:        80,
		ShowLineNums: true,
	}
	rendered := RenderUnified(diffStr, opts)
	if !strings.Contains(rendered, "unchanged line 1") {
		t.Errorf("expected rendered to contain 'unchanged line 1', got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "deleted line 2") {
		t.Errorf("expected rendered to contain 'deleted line 2', got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "added line 2") {
		t.Errorf("expected rendered to contain 'added line 2', got:\n%s", rendered)
	}
}

func TestRenderSplit(t *testing.T) {
	diffStr := `--- old.txt
+++ new.txt
@@ -1,4 +1,4 @@
 unchanged line 1
-deleted line 2
+added line 2
 unchanged line 3
`
	opts := Options{
		Width:        140,
		Split:        true,
		ShowLineNums: true,
	}
	rendered := RenderUnified(diffStr, opts)
	if !strings.Contains(rendered, "Split Diff") {
		t.Errorf("expected split header, got:\n%s", rendered)
	}
	// Check that we have a left side and right side separated by "│"
	lines := strings.Split(rendered, "\n")
	foundSplitLine := false
	for _, line := range lines {
		if strings.Contains(line, "deleted line 2") && strings.Contains(line, "added line 2") {
			foundSplitLine = true
		}
	}
	if !foundSplitLine {
		t.Errorf("expected to find a line with deleted line 2 and added line 2 aligned side-by-side, got:\n%s", rendered)
	}
}
