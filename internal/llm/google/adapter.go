package google

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type Provider struct {
	config types.GoogleConfig
}

func New(cfg types.GoogleConfig) *Provider {
	return &Provider{config: cfg}
}

func (p *Provider) Name() string { return "google" }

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
		p.handleResponse(body, ch)
	}()
	return ch, nil
}

func (p *Provider) buildPayload(req types.ChatRequest) map[string]interface{} {
	contents := make([]map[string]interface{}, 0)
	systemContent := req.System
	for _, m := range req.Messages {
		if m.Role == types.RoleSystem {
			if m.Content != "" {
				systemContent = m.Content
			}
			continue
		}
		role := "user"
		if m.Role == types.RoleAssistant {
			role = "model"
		}
		parts := []map[string]interface{}{}
		if m.Content != "" {
			parts = append(parts, map[string]interface{}{"text": m.Content})
		}
		if len(m.ToolCalls) > 0 {
			for _, tc := range m.ToolCalls {
				parts = append(parts, map[string]interface{}{
					"functionCall": map[string]interface{}{
						"name": tc.Function.Name,
						"args": tc.Function.Arguments,
					},
				})
			}
		}
		if m.Role == types.RoleTool {
			parts = append(parts, map[string]interface{}{
				"functionResponse": map[string]interface{}{
					"name": m.ToolName,
					"response": map[string]interface{}{
						"content": m.Content,
					},
				},
			})
		}
		contents = append(contents, map[string]interface{}{
			"role":  role,
			"parts": parts,
		})
	}
	payload := map[string]interface{}{
		"contents": contents,
		"generationConfig": map[string]interface{}{
			"maxOutputTokens": req.MaxTokens,
			"temperature":     req.Temperature,
		},
	}
	if systemContent != "" {
		payload["systemInstruction"] = map[string]interface{}{
			"parts": []map[string]interface{}{{"text": systemContent}},
		}
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]interface{}, 0)
		for _, t := range req.Tools {
			tools = append(tools, map[string]interface{}{
				"functionDeclarations": []map[string]interface{}{
					{
						"name":        t.Name,
						"description": t.Description,
						"parameters":  t.Parameters,
					},
				},
			})
		}
		payload["tools"] = tools
	}
	return payload
}

func (p *Provider) doRequest(payload map[string]interface{}) (io.ReadCloser, error) {
	body, _ := json.Marshal(payload)
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", p.config.Model, p.config.APIKey)
	if !strings.Contains(p.config.Model, "gemini") {
		url = fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", p.config.Model, p.config.APIKey)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("google request: %w", err)
	}
	if resp.StatusCode != 200 {
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("google error %d: %s", resp.StatusCode, string(respBody))
	}
	return resp.Body, nil
}

func (p *Provider) handleResponse(body io.ReadCloser, ch chan<- types.StreamEvent) {
	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text     string `json:"text"`
					FuncCall struct {
						Name  string          `json:"name"`
						Args  json.RawMessage `json:"args"`
					} `json:"functionCall"`
				} `json:"parts"`
				Role string `json:"role"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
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
	if len(result.Candidates) == 0 {
		ch <- types.StreamEvent{Type: types.EventDone}
		return
	}
	for _, part := range result.Candidates[0].Content.Parts {
		if part.Text != "" {
			ch <- types.StreamEvent{Type: types.EventMessage, Content: part.Text}
		}
		if part.FuncCall.Name != "" {
			tc := types.ToolCall{
				ID:   part.FuncCall.Name,
				Type: "function",
				Function: types.ToolCallFunction{
					Name:      part.FuncCall.Name,
					Arguments: part.FuncCall.Args,
				},
			}
			ch <- types.StreamEvent{Type: types.EventToolCall, Data: tc}
		}
	}
	ch <- types.StreamEvent{Type: types.EventDone}
}
