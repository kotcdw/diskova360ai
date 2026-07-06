package diff

import (
	"strings"
	"testing"
)

func TestComputeNoDiff(t *testing.T) {
	text := "line1\nline2\nline3"
	result := Compute(text, text)
	if len(result.Hunks) != 0 {
		t.Errorf("expected 0 hunks for identical text, got %d", len(result.Hunks))
	}
	if result.Stats.Added != 0 || result.Stats.Removed != 0 {
		t.Errorf("expected 0 changes, got added=%d removed=%d", result.Stats.Added, result.Stats.Removed)
	}
}

func TestComputeAddLine(t *testing.T) {
	old := "line1\nline2"
	new := "line1\nline2\nline3"
	result := Compute(old, new)
	if result.Stats.Added != 1 {
		t.Errorf("expected 1 added, got %d", result.Stats.Added)
	}
}

func TestComputeRemoveLine(t *testing.T) {
	old := "line1\nline2\nline3"
	new := "line1\nline2"
	result := Compute(old, new)
	if result.Stats.Removed != 1 {
		t.Errorf("expected 1 removed, got %d", result.Stats.Removed)
	}
}

func TestComputeChangeLine(t *testing.T) {
	old := "line1\nold\nline3"
	new := "line1\nnew\nline3"
	result := Compute(old, new)
	if result.Stats.Added != 1 || result.Stats.Removed != 1 {
		t.Errorf("expected 1 added and 1 removed, got added=%d removed=%d", result.Stats.Added, result.Stats.Removed)
	}
}

func TestComputeEmptyOld(t *testing.T) {
	old := ""
	new := "line1\nline2"
	result := Compute(old, new)
	if result.Stats.Added != 2 {
		t.Errorf("expected 2 added, got %d", result.Stats.Added)
	}
}

func TestComputeEmptyNew(t *testing.T) {
	old := "line1\nline2"
	new := ""
	result := Compute(old, new)
	if result.Stats.Removed != 2 {
		t.Errorf("expected 2 removed, got %d", result.Stats.Removed)
	}
}

func TestRenderUnified(t *testing.T) {
	old := "aaa\nbbb\nccc"
	new := "aaa\nddd\nccc"
	result := Compute(old, new)
	rendered := result.RenderUnified()
	if !strings.Contains(rendered, "- bbb") {
		t.Error("expected '- bbb' in unified diff")
	}
	if !strings.Contains(rendered, "+ ddd") {
		t.Error("expected '+ ddd' in unified diff")
	}
	if !strings.Contains(rendered, "@@") {
		t.Error("expected @@ hunk header in unified diff")
	}
}

func TestRenderSideBySide(t *testing.T) {
	old := "aaa\nbbb\nccc"
	new := "aaa\nddd\nccc"
	result := Compute(old, new)
	rendered := result.RenderSideBySide(80)
	if len(rendered) == 0 {
		t.Error("expected non-empty side-by-side diff")
	}
}

func TestComputeLCS(t *testing.T) {
	a := []string{"a", "b", "c", "d"}
	b := []string{"a", "c", "e"}
	lcs := computeLCS(a, b)
	expected := []string{"a", "c"}
	if len(lcs) != len(expected) {
		t.Errorf("expected LCS length %d, got %d", len(expected), len(lcs))
	}
	for i, v := range expected {
		if lcs[i] != v {
			t.Errorf("expected LCS[%d] = %s, got %s", i, v, lcs[i])
		}
	}
}

func TestTruncate(t *testing.T) {
	if truncate("hello world", 5) != "he..." {
		t.Errorf("expected 'he...', got '%s'", truncate("hello world", 5))
	}
	if truncate("short", 10) != "short" {
		t.Errorf("expected 'short', got '%s'", truncate("short", 10))
	}
}
