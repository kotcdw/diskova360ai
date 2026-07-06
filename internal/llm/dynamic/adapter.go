package dynamic

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type Provider struct {
	providerName string
	baseURL      string
	apiKey       string
	model        string
	client       *http.Client
	headerKey    string
	headerVal    string
}

type Config struct {
	Name       string `json:"name"`
	BaseURL    string `json:"base_url"`
	APIKey     string `json:"api_key"`
	Model      string `json:"model"`
	HeaderKey  string `json:"header_key"`  // custom header for API key, default "Authorization"
	HeaderVal  string `json:"header_val"`  // custom header value prefix, default "Bearer "
}

func New(cfg Config) *Provider {
	p := &Provider{
		providerName: cfg.Name,
		baseURL:      strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:       cfg.APIKey,
		model:        cfg.Model,
		client:       &http.Client{Timeout: 120 * time.Second},
		headerKey:    "Authorization",
		headerVal:    "Bearer ",
	}
	if cfg.HeaderKey != "" {
		p.headerKey = cfg.HeaderKey
		p.headerVal = cfg.HeaderVal
	} else if cfg.HeaderVal != "" {
		p.headerVal = cfg.HeaderVal
	}
	return p
}

func (p *Provider) Name() string { return p.providerName }

type chatRequest struct {
	Model       string           `json:"model"`
	Messages    []chatMessage    `json:"messages"`
	Stream      bool             `json:"stream"`
	MaxTokens   int              `json:"max_tokens,omitempty"`
	Temperature float64          `json:"temperature,omitempty"`
	Tools       []types.ToolDefinition `json:"tools,omitempty"`
}

type chatMessage struct {
	Role    string        `json:"role"`
	Content string        `json:"content"`
}

type chatResponse struct {
	ID      string        `json:"id"`
	Object  string        `json:"object"`
	Choices []chatChoice  `json:"choices"`
	Error   *apiError     `json:"error,omitempty"`
}

type chatChoice struct {
	Index        int            `json:"index"`
	Delta        chatDelta      `json:"delta,omitempty"`
	Message      *chatMessage   `json:"message,omitempty"`
	FinishReason string         `json:"finish_reason"`
}

type chatDelta struct {
	Role             string            `json:"role,omitempty"`
	Content          string            `json:"content,omitempty"`
	ToolCalls        []json.RawMessage `json:"tool_calls,omitempty"`
}

type apiError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

func (p *Provider) Chat(req types.ChatRequest) (<-chan types.StreamEvent, error) {
	chatReq := chatRequest{
		Model:       req.Model,
		Stream:      req.Stream,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
	}

	for _, m := range req.Messages {
		cm := chatMessage{Role: string(m.Role), Content: m.Content}
		chatReq.Messages = append(chatReq.Messages, cm)
	}

	if req.System != "" {
		sysMsg := chatMessage{Role: "system", Content: req.System}
		chatReq.Messages = append([]chatMessage{sysMsg}, chatReq.Messages...)
	}

	if len(req.Tools) > 0 {
		chatReq.Tools = req.Tools
	}

	body, err := json.Marshal(chatReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := 	p.baseURL + "/chat/completions"
	httpReq, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	if p.apiKey != "" {
		httpReq.Header.Set(p.headerKey, p.headerVal+p.apiKey)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	if req.Stream {
		return p.streamResponse(httpReq)
	}
	return p.syncResponse(httpReq)
}

func (p *Provider) syncResponse(httpReq *http.Request) (<-chan types.StreamEvent, error) {
	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	ch := make(chan types.StreamEvent, 10)
	go func() {
		defer resp.Body.Close()
		defer close(ch)

		var chatResp chatResponse
		if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
			ch <- types.StreamEvent{Type: types.EventError, Error: fmt.Sprintf("decode response: %v", err)}
			return
		}

		if chatResp.Error != nil {
			ch <- types.StreamEvent{Type: types.EventError, Error: chatResp.Error.Message}
			return
		}

		if len(chatResp.Choices) > 0 {
			msg := chatResp.Choices[0].Message
			if msg != nil && msg.Content != "" {
				ch <- types.StreamEvent{Type: types.EventMessage, Content: msg.Content}
			}
		}
		ch <- types.StreamEvent{Type: types.EventDone}
	}()

	return ch, nil
}

func (p *Provider) streamResponse(httpReq *http.Request) (<-chan types.StreamEvent, error) {
	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("stream request failed: %w", err)
	}

	ch := make(chan types.StreamEvent, 100)
	go func() {
		defer resp.Body.Close()
		defer close(ch)

		reader := bufio.NewReader(resp.Body)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				if err == io.EOF {
					break
				}
				ch <- types.StreamEvent{Type: types.EventError, Error: fmt.Sprintf("read stream: %v", err)}
				return
			}

			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}

			if !strings.HasPrefix(line, "data: ") {
				continue
			}

			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				break
			}

			var streamResp chatResponse
			if err := json.Unmarshal([]byte(data), &streamResp); err != nil {
				continue
			}

			if streamResp.Error != nil {
				ch <- types.StreamEvent{Type: types.EventError, Error: streamResp.Error.Message}
				return
			}

			for _, choice := range streamResp.Choices {
				if choice.Delta.Content != "" {
					ch <- types.StreamEvent{Type: types.EventMessage, Content: choice.Delta.Content}
				}
			}
		}
		ch <- types.StreamEvent{Type: types.EventDone}
	}()

	return ch, nil
}
