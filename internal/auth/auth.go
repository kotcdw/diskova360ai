package auth

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/diskovaai/diskovaai/pkg/types"
)

type UserInfo struct {
	UserID string
	KeyID  string
}

type Authenticator struct {
	mu          sync.RWMutex
	keys        map[string]string // api_key -> user_id
	enabled     bool
	headerName  string
	tokenPrefix string
}

func New(cfg types.AuthConfig) *Authenticator {
	a := &Authenticator{
		keys:        make(map[string]string),
		enabled:     cfg.Enabled,
		headerName:  "Authorization",
		tokenPrefix: "Bearer ",
	}
	if cfg.HeaderName != "" {
		a.headerName = cfg.HeaderName
	}
	if cfg.TokenPrefix != "" {
		a.tokenPrefix = cfg.TokenPrefix
	}
	for key, userID := range cfg.APIKeys {
		a.keys[key] = userID
	}
	return a
}

func (a *Authenticator) Enabled() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.enabled
}

func (a *Authenticator) AddKey(key, userID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.keys[key] = userID
}

func (a *Authenticator) RemoveKey(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.keys, key)
}

func (a *Authenticator) Validate(apiKey string) (*UserInfo, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if !a.enabled {
		return &UserInfo{UserID: "anonymous"}, nil
	}

	userID, ok := a.keys[apiKey]
	if !ok {
		return nil, fmt.Errorf("invalid API key")
	}

	return &UserInfo{UserID: userID, KeyID: apiKey}, nil
}

func (a *Authenticator) ExtractAndValidate(r *http.Request) (*UserInfo, error) {
	if !a.enabled {
		return &UserInfo{UserID: "anonymous"}, nil
	}

	authHeader := r.Header.Get(a.headerName)
	if authHeader == "" {
		return nil, fmt.Errorf("missing %s header", a.headerName)
	}

	token := strings.TrimPrefix(authHeader, a.tokenPrefix)
	if token == authHeader {
		token = authHeader
	}

	return a.Validate(token)
}

func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.enabled {
			next.ServeHTTP(w, r)
			return
		}

		info, err := a.ExtractAndValidate(r)
		if err != nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}

		ctx := r.Context()
		ctx = WithUser(ctx, info)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
