package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type AdkAgent struct {
	appName   string
	sessionID string
	userID    string
	baseURL   string
	client    *http.Client
}

type AdkAgentFactory struct {
	userID  string
	appName string
	baseURL string
	client  *http.Client
}

type adkPart struct {
	Text string `json:"text,omitempty"`
}

type adkContent struct {
	Role  string    `json:"role"`
	Parts []adkPart `json:"parts"`
}

func (a *AdkAgentFactory) NewSession(ctx context.Context, sessionID string) (Agent, error) {
	url := fmt.Sprintf("%s/apps/%s/users/%s/sessions/%s", a.baseURL, a.appName, a.userID, sessionID)
	req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request for new session: %w", err)
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("requestiong to create a new session: %w", err)
	}

	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("create session failed: %s", b)
	}

	var successResp struct {
		ID      string `json:"id"`
		AppName string `json:"appName"`
		UserID  string `json:"userId"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&successResp); err != nil {
		return nil, err
	}

	return &AdkAgent{
		appName:   a.appName,
		sessionID: successResp.ID,
		userID:    successResp.UserID,
		baseURL:   a.baseURL,
		client:    a.client,
	}, nil
}

func (a *AdkAgent) Invoke(ctx context.Context, text string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"userId":    a.userID,
		"appName":   a.appName,
		"sessionId": a.sessionID,
		"newMessage": adkContent{
			Role:  "user",
			Parts: []adkPart{{Text: text}},
		},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/run", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return "", err
	}

	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	fmt.Println(string(b))
	return "", nil
}
