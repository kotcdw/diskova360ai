// Package diff provides LCS-based text diff computation with
// unified and side-by-side rendering for file edit visualization.
package diff

import (
	"bufio"
	"fmt"
	"strings"
)

type LineType int

const (
	LineEqual LineType = iota
	LineAdded
	LineRemoved
)

type DiffLine struct {
	Type    LineType
	Content string
	OldNum  int
	NewNum  int
}

type Hunk struct {
	Lines     []DiffLine
	OldStart  int
	OldCount  int
	NewStart  int
	NewCount  int
}

type Result struct {
	Hunks []Hunk
	Stats struct {
		Added   int
		Removed int
		Changed int
	}
}

func Compute(oldText, newText string) *Result {
	result := &Result{}
	oldLines := strings.Split(oldText, "\n")
	newLines := strings.Split(newText, "\n")
	if len(oldLines) > 0 && oldLines[len(oldLines)-1] == "" {
		oldLines = oldLines[:len(oldLines)-1]
	}
	if len(newLines) > 0 && newLines[len(newLines)-1] == "" {
		newLines = newLines[:len(newLines)-1]
	}

	lcs := computeLCS(oldLines, newLines)
	i, j := 0, 0
	var currentHunk Hunk
	inHunk := false

	for _, lcsLine := range lcs {
		for i < len(oldLines) && oldLines[i] != lcsLine {
			if !inHunk {
				currentHunk = Hunk{OldStart: i + 1, NewStart: j + 1}
				inHunk = true
			}
			currentHunk.Lines = append(currentHunk.Lines, DiffLine{
				Type:    LineRemoved,
				Content: oldLines[i],
				OldNum:  i + 1,
			})
			result.Stats.Removed++
			i++
		}
		for j < len(newLines) && newLines[j] != lcsLine {
			if !inHunk {
				currentHunk = Hunk{OldStart: i + 1, NewStart: j + 1}
				inHunk = true
			}
			currentHunk.Lines = append(currentHunk.Lines, DiffLine{
				Type:    LineAdded,
				Content: newLines[j],
				NewNum:  j + 1,
			})
			result.Stats.Added++
			j++
		}
		if i < len(oldLines) && j < len(newLines) {
			if inHunk {
				currentHunk.OldCount = i - currentHunk.OldStart + 1
				currentHunk.NewCount = j - currentHunk.NewStart + 1
				result.Hunks = append(result.Hunks, currentHunk)
				inHunk = false
			}
			i++
			j++
		}
	}

	for i < len(oldLines) {
		if !inHunk {
			currentHunk = Hunk{OldStart: i + 1, NewStart: j + 1}
			inHunk = true
		}
		currentHunk.Lines = append(currentHunk.Lines, DiffLine{
			Type:    LineRemoved,
			Content: oldLines[i],
			OldNum:  i + 1,
		})
		result.Stats.Removed++
		i++
	}
	for j < len(newLines) {
		if !inHunk {
			currentHunk = Hunk{OldStart: i + 1, NewStart: j + 1}
			inHunk = true
		}
		currentHunk.Lines = append(currentHunk.Lines, DiffLine{
			Type:    LineAdded,
			Content: newLines[j],
			NewNum:  j + 1,
		})
		result.Stats.Added++
		j++
	}
	if inHunk {
		currentHunk.OldCount = i - currentHunk.OldStart + 1
		currentHunk.NewCount = j - currentHunk.NewStart + 1
		result.Hunks = append(result.Hunks, currentHunk)
	}

	return result
}

func computeLCS(a, b []string) []string {
	m, n := len(a), len(b)
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] > dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}
	var result []string
	i, j := m, n
	for i > 0 && j > 0 {
		if a[i-1] == b[j-1] {
			result = append([]string{a[i-1]}, result...)
			i--
			j--
		} else if dp[i-1][j] > dp[i][j-1] {
			i--
		} else {
			j--
		}
	}
	return result
}

func (r *Result) RenderUnified() string {
	var b strings.Builder
	for _, hunk := range r.Hunks {
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", hunk.OldStart, hunk.OldCount, hunk.NewStart, hunk.NewCount)
		for _, line := range hunk.Lines {
			switch line.Type {
			case LineAdded:
				b.WriteString("+ ")
			case LineRemoved:
				b.WriteString("- ")
			default:
				b.WriteString("  ")
			}
			b.WriteString(line.Content)
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (r *Result) RenderSideBySide(width int) string {
	if width < 40 {
		width = 80
	}
	half := (width - 3) / 2
	var b strings.Builder
	for _, hunk := range r.Hunks {
		for _, line := range hunk.Lines {
			oldContent := ""
			newContent := ""
			prefix := " "
			switch line.Type {
			case LineAdded:
				newContent = line.Content
				oldContent = ""
				prefix = "+"
			case LineRemoved:
				oldContent = line.Content
				newContent = ""
				prefix = "-"
			}
			oldDisplay := truncate(oldContent, half)
			newDisplay := truncate(newContent, half)
			fmt.Fprintf(&b, "%s %-*s │ %s\n", prefix, half, oldDisplay, newDisplay)
		}
	}
	return b.String()
}

func truncate(s string, max int) string {
	if len(s) > max {
		return s[:max-3] + "..."
	}
	return s
}

func ReadFileContent(path string) (string, error) {
	return "", fmt.Errorf("not implemented: use filesystem tool")
}

type Scanner struct {
	scanner *bufio.Scanner
	line    int
}

func NewScanner(r *bufio.Scanner) *Scanner {
	return &Scanner{scanner: r, line: 0}
}
