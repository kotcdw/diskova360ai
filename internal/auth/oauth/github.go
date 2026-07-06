package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	githubDeviceURL = "https://github.com/login/device/code"
	githubTokenURL  = "https://github.com/login/oauth/access_token"
	githubUserURL   = "https://api.github.com/user"
)

const (
	githubClientID    = "Iv1.b507a97b43f5b38b"
	githubCopilotScope = "read:user"
	pollIntervalBase  = 5
)

type GitHubProvider struct {
	client     *http.Client
	httpClientID string
}

func NewGitHubProvider() *GitHubProvider {
	return &GitHubProvider{
		client:       &http.Client{Timeout: 30 * time.Second},
		httpClientID: githubClientID,
	}
}

func (g *GitHubProvider) Name() string { return "github-copilot" }

type deviceCodeRequest struct {
	ClientID string `json:"client_id"`
	Scope    string `json:"scope"`
}

type deviceCodeResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

func (g *GitHubProvider) StartDeviceFlow(ctx context.Context) (*DeviceCodeResponse, error) {
	form := url.Values{
		"client_id": {g.httpClientID},
		"scope":     {githubCopilotScope},
	}

	req, err := http.NewRequestWithContext(ctx, "POST", githubDeviceURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create device request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("device request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read device response: %w", err)
	}

	var dcr deviceCodeResponse
	if err := json.Unmarshal(body, &dcr); err != nil {
		return nil, fmt.Errorf("parse device response: %w", err)
	}

	if dcr.DeviceCode == "" {
		return nil, fmt.Errorf("empty device code in response: %s", string(body))
	}

	interval := dcr.Interval
	if interval <= 0 {
		interval = pollIntervalBase
	}

	return &DeviceCodeResponse{
		DeviceCode:      dcr.DeviceCode,
		UserCode:        dcr.UserCode,
		VerificationURI: dcr.VerificationURI,
		Interval:        interval,
		ExpiresIn:       dcr.ExpiresIn,
	}, nil
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	Scope       string `json:"scope"`
	Error       string `json:"error"`
	ErrorDesc   string `json:"error_description"`
}

func (g *GitHubProvider) PollToken(ctx context.Context, deviceCode string) (*Token, error) {
	form := url.Values{
		"client_id":   {g.httpClientID},
		"device_code": {deviceCode},
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
	}

	req, err := http.NewRequestWithContext(ctx, "POST", githubTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create token request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read token response: %w", err)
	}

	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return nil, fmt.Errorf("parse token response: %w", err)
	}

	if tr.Error != "" {
		return nil, fmt.Errorf("oauth error: %s (%s)", tr.Error, tr.ErrorDesc)
	}

	if tr.AccessToken == "" {
		return nil, fmt.Errorf("empty access token")
	}

	login := extractGitHubLogin(tr.AccessToken, g.client)
	userID := fmt.Sprintf("github:%s", login)

	return &Token{
		AccessToken: tr.AccessToken,
		TokenType:  tr.TokenType,
		Scope:      tr.Scope,
		UserID:     userID,
	}, nil
}

func (g *GitHubProvider) RefreshToken(ctx context.Context, refreshToken string) (*Token, error) {
	return nil, fmt.Errorf("refresh not supported for GitHub Copilot")
}

func extractGitHubLogin(accessToken string, client *http.Client) string {
	req, _ := http.NewRequest("GET", githubUserURL, nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "unknown"
	}
	defer resp.Body.Close()

	var user struct {
		Login string `json:"login"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return "unknown"
	}
	return user.Login
}
