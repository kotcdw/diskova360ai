package bedrock

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type Provider struct {
	region   string
	modelID  string
	accessKey string
	secretKey string
}

func New(region, modelID, accessKey, secretKey string) *Provider {
	return &Provider{
		region:    region,
		modelID:   modelID,
		accessKey: accessKey,
		secretKey: secretKey,
	}
}

func (p *Provider) Name() string { return "bedrock" }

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
	messages := make([]map[string]interface{}, 0)
	for _, m := range req.Messages {
		role := string(m.Role)
		if role == "assistant" {
			content := []map[string]interface{}{}
			if m.Content != "" {
				content = append(content, map[string]interface{}{"text": m.Content})
			}
			for _, tc := range m.ToolCalls {
				content = append(content, map[string]interface{}{
					"toolUse": map[string]interface{}{
						"toolUseId": tc.ID,
						"name":      tc.Function.Name,
						"input":     tc.Function.Arguments,
					},
				})
			}
			messages = append(messages, map[string]interface{}{"role": role, "content": content})
			continue
		}
		if role == "tool" {
			messages = append(messages, map[string]interface{}{
				"role": "user",
				"content": []map[string]interface{}{
					{
						"toolResult": map[string]interface{}{
							"toolUseId": m.ToolID,
							"content":   []map[string]interface{}{{"text": m.Content}},
						},
					},
				},
			})
			continue
		}
		messages = append(messages, map[string]interface{}{
			"role":    role,
			"content": []map[string]interface{}{{"text": m.Content}},
		})
	}
	payload := map[string]interface{}{
		"anthropicVersion": "bedrock-2023-05-31",
		"messages":         messages,
		"max_tokens":       req.MaxTokens,
		"temperature":      req.Temperature,
	}
	if req.System != "" {
		payload["system"] = []map[string]interface{}{{"text": req.System}}
	}
	if len(req.Tools) > 0 {
		payload["tools"] = req.Tools
	}
	return payload
}

func (p *Provider) doRequest(payload map[string]interface{}) (io.ReadCloser, error) {
	modelID := p.modelID
	body, _ := json.Marshal(payload)
	url := fmt.Sprintf("https://bedrock-runtime.%s.amazonaws.com/model/%s/converse",
		p.region, modelID)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if p.accessKey != "" && p.secretKey != "" {
		req.Header.Set("X-Amz-Access-Key", p.accessKey)
		req.Header.Set("X-Amz-Secret-Key", p.secretKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("bedrock request: %w", err)
	}
	if resp.StatusCode != 200 {
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("bedrock error %d: %s", resp.StatusCode, string(respBody))
	}
	return resp.Body, nil
}

func (p *Provider) handleResponse(body io.ReadCloser, ch chan<- types.StreamEvent) {
	var result struct {
		Output struct {
			Message struct {
				Content []struct {
					Type    string          `json:"type"`
					Text    string          `json:"text"`
					ToolUse *struct {
						ToolUseID string          `json:"toolUseId"`
						Name      string          `json:"name"`
						Input     json.RawMessage `json:"input"`
					} `json:"toolUse"`
				} `json:"content"`
			} `json:"message"`
		} `json:"output"`
		StopReason string `json:"stopReason"`
	}
	json.NewDecoder(body).Decode(&result)
	for _, c := range result.Output.Message.Content {
		if c.Text != "" {
			ch <- types.StreamEvent{Type: types.EventMessage, Content: c.Text}
		}
		if c.ToolUse != nil {
			tc := types.ToolCall{
				ID:   c.ToolUse.ToolUseID,
				Type: "function",
				Function: types.ToolCallFunction{
					Name:      c.ToolUse.Name,
					Arguments: c.ToolUse.Input,
				},
			}
			ch <- types.StreamEvent{Type: types.EventToolCall, Data: tc}
		}
	}
	ch <- types.StreamEvent{Type: types.EventDone}
}
