package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManagerEmpty(t *testing.T) {
	mgr := NewManager()
	if len(mgr.List()) != 0 {
		t.Errorf("expected empty, got %v", mgr.List())
	}
}

func TestManagerRegisterAndGet(t *testing.T) {
	mgr := NewManager()
	p := NewGitHubProvider()
	mgr.Register(p)

	got, ok := mgr.Get("github-copilot")
	if !ok {
		t.Fatal("expected to find github-copilot")
	}
	if got.Name() != "github-copilot" {
		t.Errorf("expected github-copilot, got %s", got.Name())
	}
}

func TestManagerList(t *testing.T) {
	mgr := NewManager()
	mgr.Register(NewGitHubProvider())
	mgr.Register(NewOpenAIProvider())

	names := mgr.List()
	if len(names) != 2 {
		t.Errorf("expected 2 providers, got %d", len(names))
	}
}

func TestGitHubDeviceFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login/device/code" {
			json.NewEncoder(w).Encode(deviceCodeResponse{
				DeviceCode:      "abc-123",
				UserCode:        "DEF-GHI",
				VerificationURI: "https://github.com/login/device",
				Interval:        5,
				ExpiresIn:       900,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	g := NewGitHubProvider()
	g.httpClientID = "test-client"
	githubDeviceURL = srv.URL + "/login/device/code"

	resp, err := g.StartDeviceFlow(context.Background())
	if err != nil {
		t.Fatalf("StartDeviceFlow failed: %v", err)
	}
	if resp.DeviceCode != "abc-123" {
		t.Errorf("expected abc-123, got %s", resp.DeviceCode)
	}
	if resp.UserCode != "DEF-GHI" {
		t.Errorf("expected DEF-GHI, got %s", resp.UserCode)
	}
	if resp.Interval != 5 {
		t.Errorf("expected interval 5, got %d", resp.Interval)
	}
}

func TestGitHubDeviceFlowError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	g := NewGitHubProvider()
	g.httpClientID = "test-client"
	githubDeviceURL = srv.URL + "/login/device/code"

	_, err := g.StartDeviceFlow(context.Background())
	if err == nil {
		t.Fatal("expected error for bad status")
	}
}

func TestGitHubPollToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login/oauth/access_token" {
			json.NewEncoder(w).Encode(tokenResponse{
				AccessToken: "gho_test-token-123",
				TokenType:   "bearer",
				Scope:       "read:user",
			})
			return
		}
		if r.URL.Path == "/user" {
			json.NewEncoder(w).Encode(map[string]string{"login": "testuser"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	g := NewGitHubProvider()
	g.httpClientID = "test-client"
	githubTokenURL = srv.URL + "/login/oauth/access_token"
	githubUserURL = srv.URL + "/user"

	token, err := g.PollToken(context.Background(), "abc-123")
	if err != nil {
		t.Fatalf("PollToken failed: %v", err)
	}
	if token.AccessToken != "gho_test-token-123" {
		t.Errorf("expected gho_test-token-123, got %s", token.AccessToken)
	}
	if token.TokenType != "bearer" {
		t.Errorf("expected bearer, got %s", token.TokenType)
	}
	if !strings.HasPrefix(token.UserID, "github:") {
		t.Errorf("expected github: prefix in UserID, got %s", token.UserID)
	}
}

func TestGitHubPollTokenError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(tokenResponse{
			Error:     "authorization_pending",
			ErrorDesc: "User has not yet authorized",
		})
	}))
	defer srv.Close()

	g := NewGitHubProvider()
	g.httpClientID = "test-client"
	githubTokenURL = srv.URL + "/login/oauth/access_token"

	_, err := g.PollToken(context.Background(), "abc-123")
	if err == nil {
		t.Fatal("expected error for authorization_pending")
	}
	if !strings.Contains(err.Error(), "authorization_pending") {
		t.Errorf("expected authorization_pending, got %s", err.Error())
	}
}

func TestGitHubRefreshNotSupported(t *testing.T) {
	g := NewGitHubProvider()
	_, err := g.RefreshToken(context.Background(), "old-token")
	if err == nil {
		t.Fatal("expected error for unsupported refresh")
	}
}

func TestOpenAIDeviceFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/device" {
			json.NewEncoder(w).Encode(openaiDeviceResponse{
				DeviceCode:      "dev-456",
				UserCode:        "XYZ-789",
				VerificationURI: "https://openai.com/auth/device",
				Interval:        5,
				ExpiresIn:       600,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	o := NewOpenAIProvider()
	openaiDeviceURL = srv.URL + "/v1/auth/device"

	resp, err := o.StartDeviceFlow(context.Background())
	if err != nil {
		t.Fatalf("StartDeviceFlow failed: %v", err)
	}
	if resp.DeviceCode != "dev-456" {
		t.Errorf("expected dev-456, got %s", resp.DeviceCode)
	}
}

func TestOpenAIPollToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/token" {
			json.NewEncoder(w).Encode(openaiTokenResponse{
				AccessToken:  "sess-test-token",
				TokenType:    "Bearer",
				RefreshToken: "re-123",
				ExpiresIn:    3600,
			})
			return
		}
		if r.URL.Path == "/v1/me" {
			json.NewEncoder(w).Encode(map[string]string{"id": "user_abc", "email": "test@example.com"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	o := NewOpenAIProvider()
	openaiTokenURL = srv.URL + "/v1/auth/token"

	token, err := o.PollToken(context.Background(), "dev-456")
	if err != nil {
		t.Fatalf("PollToken failed: %v", err)
	}
	if token.AccessToken != "sess-test-token" {
		t.Errorf("expected sess-test-token, got %s", token.AccessToken)
	}
	if token.RefreshToken != "re-123" {
		t.Errorf("expected re-123, got %s", token.RefreshToken)
	}
}

func TestOpenAIRefreshToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(openaiTokenResponse{
			AccessToken:  "new-token",
			RefreshToken: "new-refresh",
			ExpiresIn:    3600,
		})
	}))
	defer srv.Close()

	o := NewOpenAIProvider()
	openaiTokenURL = srv.URL + "/v1/auth/token"

	token, err := o.RefreshToken(context.Background(), "old-refresh")
	if err != nil {
		t.Fatalf("RefreshToken failed: %v", err)
	}
	if token.AccessToken != "new-token" {
		t.Errorf("expected new-token, got %s", token.AccessToken)
	}
}
