package ollama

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
	config types.OllamaConfig
}

func New(cfg types.OllamaConfig) *Provider {
	return &Provider{config: cfg}
}

func (p *Provider) Name() string { return "ollama" }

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
		p.handleStreaming(body, ch)
	}()
	return ch, nil
}

func (p *Provider) buildPayload(req types.ChatRequest) map[string]interface{} {
	messages := make([]map[string]interface{}, 0)
	if req.System != "" {
		messages = append(messages, map[string]interface{}{
			"role":    "system",
			"content": req.System,
		})
	}
	for _, m := range req.Messages {
		msg := map[string]interface{}{
			"role": string(m.Role),
		}
		if m.ToolID != "" {
			msg["tool_call_id"] = m.ToolID
		}
		if len(m.ToolCalls) > 0 {
			var args map[string]interface{}
			json.Unmarshal(m.ToolCalls[0].Function.Arguments, &args)
			msg["content"] = ""
			msg["tool_calls"] = []map[string]interface{}{
				{
					"type": "function",
					"function": map[string]interface{}{
						"name":      m.ToolCalls[0].Function.Name,
						"arguments": args,
					},
				},
			}
		} else {
			msg["content"] = m.Content
		}
		messages = append(messages, msg)
	}
	model := p.config.Model
	if req.Model != "" {
		model = req.Model
	}
	payload := map[string]interface{}{
		"model":    model,
		"messages": messages,
		"stream":   req.Stream,
	}
	if len(req.Tools) > 0 {
		payload["tools"] = req.Tools
	}
	return payload
}

func (p *Provider) doRequest(payload map[string]interface{}) (io.ReadCloser, error) {
	body, _ := json.Marshal(payload)
	url := strings.TrimRight(p.config.BaseURL, "/") + "/api/chat"
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("ollama request: %w", err)
	}
	if resp.StatusCode != 200 {
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("ollama error %d: %s", resp.StatusCode, string(respBody))
	}
	return resp.Body, nil
}

func (p *Provider) handleStreaming(body io.ReadCloser, ch chan<- types.StreamEvent) {
	scanner := bufio.NewScanner(body)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		var chunk struct {
			Message struct {
				Role      string          `json:"role"`
				Content   string          `json:"content"`
				ToolCalls json.RawMessage `json:"tool_calls"`
			} `json:"message"`
			DoneReason string `json:"done_reason"`
			Done       bool   `json:"done"`
			Error      string `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			continue
		}
		if chunk.Error != "" {
			ch <- types.StreamEvent{Type: types.EventError, Error: chunk.Error}
			return
		}
		if chunk.Message.Content != "" {
			ch <- types.StreamEvent{Type: types.EventMessage, Content: chunk.Message.Content}
		}
		if chunk.Message.ToolCalls != nil && string(chunk.Message.ToolCalls) != "null" {
			var ollamaCalls []struct {
				Type     string `json:"type"`
				Function struct {
					Name      string          `json:"name"`
					Arguments json.RawMessage `json:"arguments"`
				} `json:"function"`
			}
			json.Unmarshal(chunk.Message.ToolCalls, &ollamaCalls)
			for _, oc := range ollamaCalls {
				tc := types.ToolCall{
					ID:   oc.Function.Name,
					Type: "function",
					Function: types.ToolCallFunction{
						Name:      oc.Function.Name,
						Arguments: oc.Function.Arguments,
					},
				}
				ch <- types.StreamEvent{Type: types.EventToolCall, Data: tc}
			}
		}
		if chunk.Done {
			ch <- types.StreamEvent{Type: types.EventDone}
			return
		}
	}
	ch <- types.StreamEvent{Type: types.EventDone}
}
