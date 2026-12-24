package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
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
	Text    string `json:"text,omitempty"`
	Thought bool   `json:"thought,omitempty"` // true for the model's reasoning
}

type adkContent struct {
	Role  string    `json:"role"`
	Parts []adkPart `json:"parts"`
}

// adkEvent is one element of the array returned by /run. Only content is needed.
type adkEvent struct {
	Content adkContent `json:"content"`
}

func NewAdkAgentFactory(baseURL, appName, userID string) *AdkAgentFactory {
	return &AdkAgentFactory{
		userID:  userID,
		appName: appName,
		baseURL: baseURL,
		// /run is a plain request/response, so an overall timeout is fine here.
		client: &http.Client{Timeout: 60 * time.Second},
	}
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

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("agent returned %d: %s", resp.StatusCode, b)
	}

	var events []adkEvent
	if err := json.NewDecoder(resp.Body).Decode(&events); err != nil {
		return "", fmt.Errorf("decoding agent response: %w", err)
	}

	// The reply is the text of the last event that has any; earlier events
	// can be tool calls or have no content at all.
	var reply string
	for _, ev := range events {
		var sb strings.Builder
		for _, p := range ev.Content.Parts {
			if p.Thought {
				continue // never speak the reasoning
			}
			sb.WriteString(p.Text)
		}
		if sb.Len() > 0 {
			reply = sb.String()
		}
	}
	if reply == "" {
		return "", fmt.Errorf("agent returned no text in %d events", len(events))
	}
	return reply, nil
}
