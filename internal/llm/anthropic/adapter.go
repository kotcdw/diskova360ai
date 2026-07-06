package anthropic

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type Provider struct {
	config types.AnthropicConfig
}

func New(cfg types.AnthropicConfig) *Provider {
	return &Provider{config: cfg}
}

func (p *Provider) Name() string { return "anthropic" }

func (p *Provider) Chat(req types.ChatRequest) (<-chan types.StreamEvent, error) {
	ch := make(chan types.StreamEvent)
	go func() {
		defer close(ch)
		payload := p.buildPayload(req)
		body, err := p.doRequest(payload)
		if err != nil {
			ch <- types.StreamEvent{Type: types.EventError, Error: err.Error()}
			return
		}
		defer body.Close()
		if !req.Stream {
			p.handleNonStreaming(body, ch)
			return
		}
		p.handleStreaming(body, ch)
	}()
	return ch, nil
}

func (p *Provider) buildPayload(req types.ChatRequest) map[string]interface{} {
	messages := make([]map[string]interface{}, 0)
	for _, m := range req.Messages {
		if m.Role == types.RoleSystem {
			continue
		}
		msg := map[string]interface{}{
			"role": string(m.Role),
		}
		blocks := []map[string]interface{}{}
		if m.Content != "" {
			blocks = append(blocks, map[string]interface{}{
				"type": "text",
				"text": m.Content,
			})
		}
		if len(m.ToolCalls) > 0 {
			for _, tc := range m.ToolCalls {
				toolUse := map[string]interface{}{
					"type":  "tool_use",
					"id":    tc.ID,
					"name":  tc.Function.Name,
					"input": tc.Function.Arguments,
				}
				blocks = append(blocks, toolUse)
			}
		}
		if m.Role == types.RoleTool {
			blocks = []map[string]interface{}{
				{
					"type":        "tool_result",
					"tool_use_id": m.ToolID,
					"content":     m.Content,
				},
			}
		}
		msg["content"] = blocks
		messages = append(messages, msg)
	}
	payload := map[string]interface{}{
		"model":       req.Model,
		"messages":    messages,
		"stream":      req.Stream,
		"max_tokens":  req.MaxTokens,
		"temperature": req.Temperature,
	}
	if req.System != "" {
		payload["system"] = req.System
	}
	if len(req.Tools) > 0 {
		payload["tools"] = req.Tools
	}
	return payload
}

func (p *Provider) doRequest(payload map[string]interface{}) (io.ReadCloser, error) {
	body, _ := json.Marshal(payload)
	url := strings.TrimRight(p.config.BaseURL, "/") + "/v1/messages"
	req, _ := http.NewRequest("POST", url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.config.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("anthropic request: %w", err)
	}
	if resp.StatusCode != 200 {
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("anthropic error %d: %s", resp.StatusCode, string(respBody))
	}
	return resp.Body, nil
}

func (p *Provider) handleNonStreaming(body io.ReadCloser, ch chan<- types.StreamEvent) {
	var result struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
	}
	json.NewDecoder(body).Decode(&result)
	body.Close()
	for _, block := range result.Content {
		switch block.Type {
		case "text":
			ch <- types.StreamEvent{Type: types.EventMessage, Content: block.Text}
		case "tool_use":
			tc := types.ToolCall{
				ID:   block.ID,
				Type: "function",
				Function: types.ToolCallFunction{
					Name:      block.Name,
					Arguments: block.Input,
				},
			}
			ch <- types.StreamEvent{Type: types.EventToolCall, Data: tc}
		}
	}
	ch <- types.StreamEvent{Type: types.EventDone}
}

func (p *Provider) handleStreaming(body io.ReadCloser, ch chan<- types.StreamEvent) {
	scanner := bufio.NewScanner(body)
	var currentToolCall types.ToolCall
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		var event struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		json.Unmarshal([]byte(data), &event)
		switch event.Type {
		case "content_block_delta":
			var delta struct {
				Delta struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"delta"`
			}
			json.Unmarshal([]byte(data), &delta)
			if delta.Delta.Text != "" {
				ch <- types.StreamEvent{Type: types.EventMessage, Content: delta.Delta.Text}
			}
		case "content_block_start":
			var block struct {
				ContentBlock struct {
					Type  string          `json:"type"`
					ID    string          `json:"id"`
					Name  string          `json:"name"`
					Input json.RawMessage `json:"input"`
				} `json:"content_block"`
			}
			json.Unmarshal([]byte(data), &block)
			if block.ContentBlock.Type == "tool_use" {
				currentToolCall = types.ToolCall{
					ID:   block.ContentBlock.ID,
					Type: "function",
					Function: types.ToolCallFunction{
						Name:      block.ContentBlock.Name,
						Arguments: block.ContentBlock.Input,
					},
				}
			}
		case "content_block_stop":
			if currentToolCall.ID != "" {
				ch <- types.StreamEvent{Type: types.EventToolCall, Data: currentToolCall}
				currentToolCall = types.ToolCall{}
			}
		case "message_delta":
			var delta struct {
				Delta struct {
					StopReason string `json:"stop_reason"`
				} `json:"delta"`
			}
			json.Unmarshal([]byte(data), &delta)
			if delta.Delta.StopReason != "" {
				ch <- types.StreamEvent{Type: types.EventDone}
				return
			}
		case "message_stop":
			ch <- types.StreamEvent{Type: types.EventDone}
			return
		case "error":
			var errMsg struct {
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			json.Unmarshal([]byte(data), &errMsg)
			ch <- types.StreamEvent{Type: types.EventError, Error: errMsg.Error.Message}
			return
		}
	}
	ch <- types.StreamEvent{Type: types.EventDone}
}
