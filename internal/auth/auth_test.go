package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/diskovaai/diskovaai/pkg/types"
)

func TestAuthDisabled(t *testing.T) {
	cfg := types.AuthConfig{Enabled: false}
	a := New(cfg)

	info, err := a.Validate("any-key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.UserID != "anonymous" {
		t.Errorf("expected anonymous, got %s", info.UserID)
	}
}

func TestAuthValidKey(t *testing.T) {
	cfg := types.AuthConfig{
		Enabled: true,
		APIKeys: map[string]string{"sk-test-key": "user-1"},
	}
	a := New(cfg)

	info, err := a.Validate("sk-test-key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.UserID != "user-1" {
		t.Errorf("expected user-1, got %s", info.UserID)
	}
}

func TestAuthInvalidKey(t *testing.T) {
	cfg := types.AuthConfig{Enabled: true, APIKeys: map[string]string{"valid-key": "user-1"}}
	a := New(cfg)

	_, err := a.Validate("invalid-key")
	if err == nil {
		t.Fatal("expected error for invalid key")
	}
}

func TestAuthAddRemoveKey(t *testing.T) {
	cfg := types.AuthConfig{Enabled: true}
	a := New(cfg)

	a.AddKey("new-key", "user-2")
	info, err := a.Validate("new-key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.UserID != "user-2" {
		t.Errorf("expected user-2, got %s", info.UserID)
	}

	a.RemoveKey("new-key")
	_, err = a.Validate("new-key")
	if err == nil {
		t.Error("expected error after key removal")
	}
}

func TestAuthMiddlewareNoHeader(t *testing.T) {
	cfg := types.AuthConfig{Enabled: true, APIKeys: map[string]string{"key": "user"}}
	a := New(cfg)

	handler := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestAuthMiddlewareValidHeader(t *testing.T) {
	cfg := types.AuthConfig{Enabled: true, APIKeys: map[string]string{"sk-key": "user-1"}}
	a := New(cfg)

	var capturedUser string
	handler := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := GetUser(r.Context())
		capturedUser = info.UserID
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer sk-key")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if capturedUser != "user-1" {
		t.Errorf("expected user-1, got %s", capturedUser)
	}
}

func TestAuthMiddlewareCustomHeader(t *testing.T) {
	cfg := types.AuthConfig{
		Enabled:     true,
		APIKeys:     map[string]string{"x-key": "user-x"},
		HeaderName:  "X-API-Key",
		TokenPrefix: "",
	}
	a := New(cfg)

	var capturedUser string
	handler := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := GetUser(r.Context())
		capturedUser = info.UserID
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-API-Key", "x-key")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if capturedUser != "user-x" {
		t.Errorf("expected user-x, got %s", capturedUser)
	}
}

func TestAuthContextWithoutUser(t *testing.T) {
	ctx := context.Background()
	info := GetUser(ctx)
	if info.UserID != "anonymous" {
		t.Errorf("expected anonymous, got %s", info.UserID)
	}
}

func TestAuthContextWithUser(t *testing.T) {
	ctx := WithUser(context.Background(), &UserInfo{UserID: "test-user"})
	info := GetUser(ctx)
	if info.UserID != "test-user" {
		t.Errorf("expected test-user, got %s", info.UserID)
	}
}
