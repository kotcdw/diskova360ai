package token

import (
	"strings"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func BenchmarkEstimateTokens(b *testing.B) {
	text := strings.Repeat("hello world foo bar baz qux ", 1000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		EstimateTokens(text)
	}
}

func BenchmarkEstimateTokensShort(b *testing.B) {
	text := "hello world"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		EstimateTokens(text)
	}
}

func BenchmarkEstimateMessageTokens(b *testing.B) {
	msgs := make([]types.Message, 20)
	for i := 0; i < 20; i++ {
		msgs[i] = types.Message{
			Role:    types.RoleUser,
			Content: strings.Repeat("message content with various words ", 50),
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		EstimateMessageTokens(msgs)
	}
}

func BenchmarkCounterTrackInput(b *testing.B) {
	c := NewCounter()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.TrackInput("sess-1", "gpt-4o", 100)
	}
}

func BenchmarkCounterTrackOutput(b *testing.B) {
	c := NewCounter()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.TrackOutput("sess-1", "gpt-4o", 100)
	}
}

func BenchmarkCounterTotalCost(b *testing.B) {
	c := NewCounter()
	for i := 0; i < 100; i++ {
		sid := "sess-" + strings.Repeat("x", 10)
		c.TrackInput(sid, "gpt-4o", 1000)
		c.TrackOutput(sid, "claude-sonnet-4", 500)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.TotalCost()
	}
}

func BenchmarkCounterGetUsage(b *testing.B) {
	c := NewCounter()
	for i := 0; i < 100; i++ {
		sid := "sess-" + strings.Repeat("x", 10)
		c.TrackInput(sid, "gpt-4o", 100)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.GetUsage("sess-1")
	}
}

func BenchmarkCounterFormatUsage(b *testing.B) {
	c := NewCounter()
	c.TrackInput("sess-1", "gpt-4o", 1000)
	c.TrackOutput("sess-1", "gpt-4o", 500)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.FormatUsage("sess-1")
	}
}

func BenchmarkCounterConcurrent(b *testing.B) {
	c := NewCounter()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			c.TrackInput("sess-1", "gpt-4o", 100)
			c.TrackOutput("sess-1", "gpt-4o", 50)
			c.GetUsage("sess-1")
		}
	})
}

func BenchmarkCounterManySessions(b *testing.B) {
	c := NewCounter()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sid := "sess-" + strings.Repeat("x", 10)
		c.TrackInput(sid, "gpt-4o", 100)
		c.TrackOutput(sid, "gpt-4o", 50)
	}
}
