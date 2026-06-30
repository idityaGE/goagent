package chat

import (
	"strings"
	"testing"
)

func TestMarkdownRenderer(t *testing.T) {
	r := NewMarkdownRenderer(80)

	// Test basic markdown
	md := "# Hello\nThis is **bold** text."
	rendered := r.Render(md)
	if rendered == "" {
		t.Error("expected non-empty output")
	}

	// Test diff block routing
	mdWithDiff := `Here is the diff:
` + "```diff" + `
--- a/file.txt
+++ b/file.txt
@@ -1,2 +1,2 @@
-old line
+new line
` + "```"
	renderedWithDiff := r.Render(mdWithDiff)
	if !strings.Contains(renderedWithDiff, "old line") || !strings.Contains(renderedWithDiff, "new line") {
		t.Errorf("expected rendered diff to contain 'old line' and 'new line', got:\n%s", renderedWithDiff)
	}
}
