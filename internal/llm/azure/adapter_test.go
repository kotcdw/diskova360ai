package azure

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestAzureName(t *testing.T) {
	p := New("key", "https://test.openai.azure.com", "gpt-4", "2024-06-01")
	if got := p.Name(); got != "azure" {
		t.Errorf("expected azure, got %s", got)
	}
}

func TestAzureDefaultAPIVersion(t *testing.T) {
	p := New("key", "https://test.openai.azure.com", "gpt-4", "")
	if p.apiVersion != "2024-06-01" {
		t.Errorf("expected 2024-06-01, got %s", p.apiVersion)
	}
}

func TestAzureChatStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("api-key") != "test-key" {
			t.Errorf("expected api-key header")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"},\"finish_reason\":null}]}\n\n"))
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\" Azure\"},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	p := New("test-key", srv.URL, "gpt-4", "2024-06-01")
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: true})
	if err != nil {
		t.Fatal(err)
	}

	var content string
	for evt := range ch {
		if evt.Type == types.EventMessage {
			content += evt.Content
		}
	}
	if content != "Hello Azure" {
		t.Errorf("expected 'Hello Azure', got %q", content)
	}
}

func TestAzureError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":{"message":"access denied"}}`))
	}))
	defer srv.Close()

	p := New("bad-key", srv.URL, "gpt-4", "2024-06-01")
	ch, err := p.Chat(types.ChatRequest{Model: "gpt-4", Stream: true})
	if err != nil {
		t.Fatal(err)
	}

	var errMsg string
	for evt := range ch {
		if evt.Type == types.EventError {
			errMsg = evt.Error
		}
	}
	if errMsg == "" {
		t.Fatal("expected error")
	}
}

func TestAzureBuildPayload(t *testing.T) {
	p := New("key", "https://test.openai.azure.com", "gpt-4", "2024-06-01")
	req := types.ChatRequest{
		Model:    "gpt-4",
		System:   "be helpful",
		Stream:   true,
		Messages: []types.Message{
			{Role: types.RoleUser, Content: "hello"},
		},
	}
	payload := p.buildPayload(req)
	msgs := payload["messages"].([]map[string]interface{})
	if len(msgs) != 2 {
		t.Errorf("expected 2 messages, got %d", len(msgs))
	}
	if payload["stream"] != true {
		t.Errorf("expected stream=true, got %v", payload["stream"])
	}
}

func TestAzureUsesDeployment(t *testing.T) {
	var capturedURL string
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedURL = r.URL.String()
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
		close(done)
	}))
	defer srv.Close()

	p := New("key", srv.URL, "my-deployment", "2024-03-01")
	p.Chat(types.ChatRequest{Model: "ignored", Stream: true})
	<-done

	expected := "/openai/deployments/my-deployment/chat/completions?api-version=2024-03-01"
	if capturedURL != expected {
		t.Errorf("expected %q, got %q", expected, capturedURL)
	}
}
