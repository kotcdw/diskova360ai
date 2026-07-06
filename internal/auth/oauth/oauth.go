package oauth

import (
	"context"
	"encoding/json"
	"time"
)

type Token struct {
	AccessToken  string    `json:"access_token"`
	TokenType    string    `json:"token_type"`
	Scope        string    `json:"scope,omitempty"`
	ExpiresAt    time.Time `json:"expires_at,omitempty"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	UserID       string    `json:"user_id,omitempty"`
}

type DeviceCodeResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

type Provider interface {
	Name() string
	StartDeviceFlow(ctx context.Context) (*DeviceCodeResponse, error)
	PollToken(ctx context.Context, deviceCode string) (*Token, error)
	RefreshToken(ctx context.Context, refreshToken string) (*Token, error)
}

type Manager struct {
	providers map[string]Provider
}

func NewManager() *Manager {
	return &Manager{providers: make(map[string]Provider)}
}

func (m *Manager) Register(p Provider) {
	m.providers[p.Name()] = p
}

func (m *Manager) Get(name string) (Provider, bool) {
	p, ok := m.providers[name]
	return p, ok
}

func (m *Manager) List() []string {
	var names []string
	for n := range m.providers {
		names = append(names, n)
	}
	return names
}

func (m *Manager) ToJSON() []byte {
	type providerInfo struct {
		Name string `json:"name"`
	}
	var info []providerInfo
	for _, p := range m.providers {
		info = append(info, providerInfo{Name: p.Name()})
	}
	data, _ := json.Marshal(info)
	return data
}
