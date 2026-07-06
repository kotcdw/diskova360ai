package diff

import (
	"strings"
	"testing"
)

func BenchmarkComputeSmall(b *testing.B) {
	old := "line1\nline2\nline3\nline4\nline5"
	new := "line1\nmodified\nline3\nline4\nnewline"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Compute(old, new)
	}
}

func BenchmarkComputeMedium(b *testing.B) {
	var oldLines, newLines []string
	for i := 0; i < 100; i++ {
		oldLines = append(oldLines, "line "+strings.Repeat("x", 50))
		if i%3 == 0 {
			newLines = append(newLines, "modified "+strings.Repeat("x", 50))
		} else {
			newLines = append(newLines, "line "+strings.Repeat("x", 50))
		}
	}
	old := strings.Join(oldLines, "\n")
	new := strings.Join(newLines, "\n")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Compute(old, new)
	}
}

func BenchmarkComputeLarge(b *testing.B) {
	var oldLines, newLines []string
	for i := 0; i < 1000; i++ {
		oldLines = append(oldLines, "line "+strings.Repeat("x", 80))
		if i%5 == 0 {
			newLines = append(newLines, "modified "+strings.Repeat("x", 80))
		} else {
			newLines = append(newLines, "line "+strings.Repeat("x", 80))
		}
	}
	old := strings.Join(oldLines, "\n")
	new := strings.Join(newLines, "\n")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Compute(old, new)
	}
}

func BenchmarkComputeLCSSmall(b *testing.B) {
	a := []string{"a", "b", "c", "d", "e"}
	bb := []string{"a", "c", "e", "f"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		computeLCS(a, bb)
	}
}

func BenchmarkComputeLCSLarge(b *testing.B) {
	a := make([]string, 500)
	bb := make([]string, 500)
	for i := 0; i < 500; i++ {
		a[i] = "str-" + strings.Repeat("x", 20)
		if i%2 == 0 {
			bb[i] = a[i]
		} else {
			bb[i] = "diff-" + strings.Repeat("x", 20)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		computeLCS(a, bb)
	}
}

func BenchmarkRenderUnified(b *testing.B) {
	var oldLines, newLines []string
	for i := 0; i < 100; i++ {
		oldLines = append(oldLines, "line "+strings.Repeat("data", 10))
		if i%2 == 0 {
			newLines = append(newLines, "modified "+strings.Repeat("data", 10))
		} else {
			newLines = append(newLines, "line "+strings.Repeat("data", 10))
		}
	}
	result := Compute(strings.Join(oldLines, "\n"), strings.Join(newLines, "\n"))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result.RenderUnified()
	}
}

func BenchmarkRenderSideBySide(b *testing.B) {
	var oldLines, newLines []string
	for i := 0; i < 50; i++ {
		oldLines = append(oldLines, "line "+strings.Repeat("data", 10))
		if i%2 == 0 {
			newLines = append(newLines, "modified "+strings.Repeat("data", 10))
		} else {
			newLines = append(newLines, "line "+strings.Repeat("data", 10))
		}
	}
	result := Compute(strings.Join(oldLines, "\n"), strings.Join(newLines, "\n"))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result.RenderSideBySide(120)
	}
}

func BenchmarkComputeIdentical(b *testing.B) {
	var lines []string
	for i := 0; i < 100; i++ {
		lines = append(lines, "line "+strings.Repeat("data", 10))
	}
	text := strings.Join(lines, "\n")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Compute(text, text)
	}
}

func BenchmarkComputeEmptyInput(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Compute("", "")
	}
}
