package token

import (
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestEstimateTokens(t *testing.T) {
	tests := []struct {
		input string
		min   int
		max   int
	}{
		{"hello world", 1, 20},
		{"", 0, 5},
		{"a", 1, 10},
	}
	for _, tt := range tests {
		got := EstimateTokens(tt.input)
		if got < tt.min || got > tt.max {
			t.Errorf("EstimateTokens(%q) = %d, want between %d and %d", tt.input, got, tt.min, tt.max)
		}
	}
}

func TestEstimateMessageTokens(t *testing.T) {
	msgs := []types.Message{
		{Role: types.RoleUser, Content: "hello world"},
		{Role: types.RoleAssistant, Content: "hi there"},
	}
	got := EstimateMessageTokens(msgs)
	if got <= 0 {
		t.Errorf("expected > 0 tokens, got %d", got)
	}
}

func TestCounterTrackInput(t *testing.T) {
	c := NewCounter()
	c.TrackInput("sess-1", "gpt-4o", 100)
	usage := c.GetUsage("sess-1")
	if usage == nil {
		t.Fatal("expected usage for sess-1")
	}
	if usage.InputTokens != 100 {
		t.Errorf("expected 100 input tokens, got %d", usage.InputTokens)
	}
	if usage.Model != "gpt-4o" {
		t.Errorf("expected gpt-4o, got %s", usage.Model)
	}
}

func TestCounterTrackOutput(t *testing.T) {
	c := NewCounter()
	c.TrackOutput("sess-1", "gpt-4o", 50)
	usage := c.GetUsage("sess-1")
	if usage.OutputTokens != 50 {
		t.Errorf("expected 50 output tokens, got %d", usage.OutputTokens)
	}
}

func TestCounterTotalCost(t *testing.T) {
	c := NewCounter()
	c.TrackInput("sess-1", "gpt-4o", 1000000)
	c.TrackOutput("sess-1", "gpt-4o", 100000)
	cost := c.TotalCost()
	if cost <= 0 {
		t.Errorf("expected positive cost, got %f", cost)
	}
}

func TestCounterResetSession(t *testing.T) {
	c := NewCounter()
	c.TrackInput("sess-1", "gpt-4o", 100)
	c.ResetSession("sess-1")
	usage := c.GetUsage("sess-1")
	if usage != nil {
		t.Error("expected nil after reset")
	}
}

func TestCounterFormatUsage(t *testing.T) {
	c := NewCounter()
	result := c.FormatUsage("nonexistent")
	if result != "No usage data" {
		t.Errorf("expected 'No usage data', got %s", result)
	}
	c.TrackInput("sess-1", "gpt-4o", 100)
	result = c.FormatUsage("sess-1")
	if len(result) == 0 {
		t.Error("expected non-empty format")
	}
}

func TestModelCosts(t *testing.T) {
	if _, ok := modelCosts["gpt-4o"]; !ok {
		t.Error("expected gpt-4o in model costs")
	}
	if _, ok := modelCosts["claude-sonnet-4"]; !ok {
		t.Error("expected claude-sonnet-4 in model costs")
	}
}
