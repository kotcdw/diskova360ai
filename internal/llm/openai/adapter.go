package openai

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
	config types.OpenAIConfig
}

func New(cfg types.OpenAIConfig) *Provider {
	return &Provider{config: cfg}
}

func (p *Provider) Name() string { return "openai" }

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
			msg["content"] = ""
			msg["tool_calls"] = m.ToolCalls
		} else {
			msg["content"] = m.Content
		}
		messages = append(messages, msg)
	}
	payload := map[string]interface{}{
		"model":       req.Model,
		"messages":    messages,
		"stream":      req.Stream,
		"max_tokens":  req.MaxTokens,
		"temperature": req.Temperature,
	}
	if len(req.Tools) > 0 {
		payload["tools"] = req.Tools
	}
	return payload
}

func (p *Provider) doRequest(payload map[string]interface{}) (io.ReadCloser, error) {
	body, _ := json.Marshal(payload)
	url := strings.TrimRight(p.config.BaseURL, "/") + "/chat/completions"
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("openai request: %w", err)
	}
	if resp.StatusCode != 200 {
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("openai error %d: %s", resp.StatusCode, string(respBody))
	}
	return resp.Body, nil
}

func (p *Provider) handleNonStreaming(body io.ReadCloser, ch chan<- types.StreamEvent) {
	var result struct {
		Choices []struct {
			Delta struct {
				Content   string          `json:"content"`
				ToolCalls json.RawMessage `json:"tool_calls"`
			} `json:"delta"`
			Message struct {
				Content   string          `json:"content"`
				ToolCalls []types.ToolCall `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	json.NewDecoder(body).Decode(&result)
	body.Close()
	if result.Error.Message != "" {
		ch <- types.StreamEvent{Type: types.EventError, Error: result.Error.Message}
		return
	}
	if len(result.Choices) == 0 {
		ch <- types.StreamEvent{Type: types.EventDone}
		return
	}
	choice := result.Choices[0]
	if choice.Message.Content != "" {
		ch <- types.StreamEvent{
			Type:    types.EventMessage,
			Content: choice.Message.Content,
		}
	}
	if len(choice.Message.ToolCalls) > 0 {
		ch <- types.StreamEvent{
			Type: types.EventToolCall,
			Data: choice.Message.ToolCalls,
		}
	}
	ch <- types.StreamEvent{Type: types.EventDone}
}

func (p *Provider) handleStreaming(body io.ReadCloser, ch chan<- types.StreamEvent) {
	scanner := bufio.NewScanner(body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			ch <- types.StreamEvent{Type: types.EventDone}
			return
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   string          `json:"content"`
					ToolCalls json.RawMessage `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		if choice.Delta.Content != "" {
			ch <- types.StreamEvent{
				Type:    types.EventMessage,
				Content: choice.Delta.Content,
			}
		}
		if choice.Delta.ToolCalls != nil {
			ch <- types.StreamEvent{
				Type: types.EventToolCall,
				Data: choice.Delta.ToolCalls,
			}
		}
		if choice.FinishReason == "stop" || choice.FinishReason == "tool_calls" {
			ch <- types.StreamEvent{Type: types.EventDone}
			return
		}
	}
	ch <- types.StreamEvent{Type: types.EventDone}
}
