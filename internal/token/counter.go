// Package token provides token counting and cost estimation for
// LLM responses, with per-session tracking and model-specific rates.
package token

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type CostRates struct {
	Input  float64 `json:"input"`  // per 1M tokens
	Output float64 `json:"output"` // per 1M tokens
}

var modelCosts = map[string]CostRates{
	"gpt-4o":          {Input: 2.50, Output: 10.00},
	"gpt-4o-mini":     {Input: 0.15, Output: 0.60},
	"gpt-4-turbo":     {Input: 10.00, Output: 30.00},
	"claude-sonnet-4": {Input: 3.00, Output: 15.00},
	"claude-opus-4":   {Input: 15.00, Output: 75.00},
	"claude-3-haiku":  {Input: 0.25, Output: 1.25},
	"gemini-2.0-flash":  {Input: 0.10, Output: 0.40},
	"gemini-2.0-pro":    {Input: 2.00, Output: 8.00},
	"llama3":           {Input: 0.00, Output: 0.00},
	"mixtral":          {Input: 0.00, Output: 0.00},
}

type Counter struct {
	mu          sync.Mutex
	sessions    map[string]*SessionUsage
}

type SessionUsage struct {
	SessionID    string  `json:"session_id"`
	InputTokens  int     `json:"input_tokens"`
	OutputTokens int     `json:"output_tokens"`
	Cost         float64 `json:"cost"`
	Model        string  `json:"model"`
}

func NewCounter() *Counter {
	return &Counter{
		sessions: make(map[string]*SessionUsage),
	}
}

func EstimateTokens(text string) int {
	tokens := 0
	words := strings.Fields(text)
	tokens += len(words)
	tokens += int(float64(len(text)) * 0.25)
	return tokens
}

func EstimateMessageTokens(msgs []types.Message) int {
	total := 0
	for _, m := range msgs {
		total += EstimateTokens(m.Content)
		for _, tc := range m.ToolCalls {
			total += EstimateTokens(tc.Function.Name)
			total += len(tc.Function.Arguments) / 2
		}
	}
	return total
}

func (c *Counter) TrackInput(sessionID, model string, tokens int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	usage, ok := c.sessions[sessionID]
	if !ok {
		usage = &SessionUsage{SessionID: sessionID, Model: model}
		c.sessions[sessionID] = usage
	}
	usage.InputTokens += tokens
	usage.updateCost()
}

func (c *Counter) TrackOutput(sessionID, model string, tokens int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	usage, ok := c.sessions[sessionID]
	if !ok {
		usage = &SessionUsage{SessionID: sessionID, Model: model}
		c.sessions[sessionID] = usage
	}
	usage.OutputTokens += tokens
	usage.updateCost()
}

func (u *SessionUsage) updateCost() {
	rates, ok := modelCosts[u.Model]
	if !ok {
		rates = CostRates{Input: 1.00, Output: 3.00}
	}
	inputCost := float64(u.InputTokens) / 1000000.0 * rates.Input
	outputCost := float64(u.OutputTokens) / 1000000.0 * rates.Output
	u.Cost = math.Round((inputCost+outputCost)*1000) / 1000
}

func (c *Counter) GetUsage(sessionID string) *SessionUsage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessions[sessionID]
}

func (c *Counter) TotalCost() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var total float64
	for _, u := range c.sessions {
		total += u.Cost
	}
	return math.Round(total*1000) / 1000
}

func (c *Counter) FormatUsage(sessionID string) string {
	usage := c.GetUsage(sessionID)
	if usage == nil {
		return "No usage data"
	}
	return fmt.Sprintf("Model: %s | Input: %d tok | Output: %d tok | Cost: $%.4f",
		usage.Model, usage.InputTokens, usage.OutputTokens, usage.Cost)
}

func (c *Counter) ResetSession(sessionID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sessions, sessionID)
}
