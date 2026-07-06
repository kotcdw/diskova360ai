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
	openaiDeviceURL = "https://api.openai.com/v1/auth/device"
	openaiTokenURL  = "https://api.openai.com/v1/auth/token"
	openaiMeURL     = "https://api.openai.com/v1/me"
)

const (
	openaiClientID = "openai-copilot"
)

type OpenAIProvider struct {
	client *http.Client
}

func NewOpenAIProvider() *OpenAIProvider {
	return &OpenAIProvider{
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

func (o *OpenAIProvider) Name() string { return "chatgpt" }

type openaiDeviceRequest struct {
	ClientID string `json:"client_id"`
}

type openaiDeviceResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

func (o *OpenAIProvider) StartDeviceFlow(ctx context.Context) (*DeviceCodeResponse, error) {
	body, _ := json.Marshal(openaiDeviceRequest{ClientID: openaiClientID})

	req, err := http.NewRequestWithContext(ctx, "POST", openaiDeviceURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("create device request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("device request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	var odr openaiDeviceResponse
	if err := json.Unmarshal(respBody, &odr); err != nil {
		return nil, fmt.Errorf("parse device response: %w", err)
	}

	interval := odr.Interval
	if interval <= 0 {
		interval = 5
	}

	return &DeviceCodeResponse{
		DeviceCode:      odr.DeviceCode,
		UserCode:        odr.UserCode,
		VerificationURI: odr.VerificationURI,
		Interval:        interval,
		ExpiresIn:       odr.ExpiresIn,
	}, nil
}

type openaiTokenRequest struct {
	ClientID   string `json:"client_id"`
	DeviceCode string `json:"device_code"`
	GrantType  string `json:"grant_type"`
}

type openaiTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Error        string `json:"error"`
}

func (o *OpenAIProvider) PollToken(ctx context.Context, deviceCode string) (*Token, error) {
	body, _ := json.Marshal(openaiTokenRequest{
		ClientID:   openaiClientID,
		DeviceCode: deviceCode,
		GrantType:  "urn:ietf:params:oauth:grant-type:device_code",
	})

	req, err := http.NewRequestWithContext(ctx, "POST", openaiTokenURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("create token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	var otr openaiTokenResponse
	if err := json.Unmarshal(respBody, &otr); err != nil {
		return nil, fmt.Errorf("parse token response: %w", err)
	}

	if otr.Error != "" {
		return nil, fmt.Errorf("oauth error: %s", otr.Error)
	}

	if otr.AccessToken == "" {
		return nil, fmt.Errorf("empty access token")
	}

	return &Token{
		AccessToken:  otr.AccessToken,
		TokenType:    otr.TokenType,
		RefreshToken: otr.RefreshToken,
		UserID:       "openai:" + extractOpenAIUser(otr.AccessToken, o.client),
	}, nil
}

func (o *OpenAIProvider) RefreshToken(ctx context.Context, refreshToken string) (*Token, error) {
	form := url.Values{
		"refresh_token": {refreshToken},
		"grant_type":    {"refresh_token"},
		"client_id":     {openaiClientID},
	}

	req, err := http.NewRequestWithContext(ctx, "POST", openaiTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create refresh request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("refresh request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	var otr openaiTokenResponse
	if err := json.Unmarshal(respBody, &otr); err != nil {
		return nil, fmt.Errorf("parse refresh response: %w", err)
	}

	if otr.Error != "" {
		return nil, fmt.Errorf("refresh error: %s", otr.Error)
	}

	return &Token{
		AccessToken:  otr.AccessToken,
		TokenType:    otr.TokenType,
		RefreshToken: otr.RefreshToken,
		UserID:       "openai:" + extractOpenAIUser(otr.AccessToken, o.client),
	}, nil
}

func extractOpenAIUser(accessToken string, client *http.Client) string {
	req, _ := http.NewRequest("GET", openaiMeURL, nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := client.Do(req)
	if err != nil {
		return "unknown"
	}
	defer resp.Body.Close()

	var user struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return "unknown"
	}
	if user.Email != "" {
		return user.Email
	}
	return user.ID
}
