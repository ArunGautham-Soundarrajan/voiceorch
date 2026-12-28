package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
)

// fillers are spoken when the agent calls a tool, so the wait isn't silent. Each
// must end with ". " or "! " for TTS to speak it straight away. Keep them
// neutral, since they can follow any question.
var fillers = []string{
	"Let me check. ",
	"Hmm, let me look that up. ",
	"One sec, I'll find out. ",
	"Okay, let me see. ",
	"Sure, give me a moment. ",
	"Let's see what I can find. ",
	"Alright, looking that up now. ",
	"Sure, let me find out! ",
}

type AdkAgent struct {
	appName   string
	sessionID string
	userID    string
	baseURL   string
	client    *http.Client

	lastFiller string
}

type adkPart struct {
	Text    string `json:"text,omitempty"`
	Thought bool   `json:"thought,omitempty"` // true for the model's reasoning

	// Set when the model calls a tool; only its presence matters here.
	FunctionCall json.RawMessage `json:"functionCall,omitempty"`
}

type adkContent struct {
	Role  string    `json:"role"`
	Parts []adkPart `json:"parts"`
}

// adkEvent is one element of the array returned by /run, or one SSE message from /run_sse.
type adkEvent struct {
	Content *adkContent `json:"content"`
	Partial bool        `json:"partial"`
	Error   string      `json:"error"`
}

// NewAgent creates a session on the ADK server and returns an agent bound to it.
func NewAgent(ctx context.Context, baseURL, appName, userID, sessionID string) (*AdkAgent, error) {
	// /run is a plain request/response, so an overall timeout is fine here.
	client := &http.Client{Timeout: 60 * time.Second}

	url := fmt.Sprintf("%s/apps/%s/users/%s/sessions/%s", baseURL, appName, userID, sessionID)
	req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request for new session: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("requesting to create a new session: %w", err)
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
		appName:   appName,
		sessionID: successResp.ID,
		userID:    successResp.UserID,
		baseURL:   baseURL,
		client:    client,
	}, nil
}

// Invoke sends text to the agent and returns the complete reply.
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
		if ev.Content == nil {
			continue
		}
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

// InvokeSSE sends text to the agent and calls onText with each piece of the
// reply as it arrives. It returns once the reply is complete.
func (a *AdkAgent) InvokeSSE(ctx context.Context, text string, modelResp chan string) error {
	body, _ := json.Marshal(map[string]any{
		"userId":    a.userID,
		"appName":   a.appName,
		"sessionId": a.sessionID,
		"newMessage": adkContent{
			Role:  "user",
			Parts: []adkPart{{Text: text}},
		},
		"streaming": true,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/run_sse", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("agent returned %d: %s", resp.StatusCode, b)
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 4<<20)

	saidFiller := false // once per turn, even if there are several tool calls
	for sc.Scan() {

		// SSE payloads come prefixed with data: so remove it
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}

		var event adkEvent
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return fmt.Errorf("decoding agent response: %w", err)
		}

		if event.Error != "" {
			return fmt.Errorf("agent: %s", event.Error)
		}

		// The final event just contains the entire response, which we don't need
		// because we have already passed on the partial events as they came.
		if event.Content == nil || !event.Partial {
			continue
		}

		for _, p := range event.Content.Parts {
			if len(p.FunctionCall) > 0 && !saidFiller {
				saidFiller = true
				modelResp <- a.nextFiller()
			}
			if p.Thought || p.Text == "" {
				continue
			}
			modelResp <- p.Text
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("reading agent stream: %w", err)
	}
	return nil
}

// nextFiller picks a random filler, never the same one twice in a row.
func (a *AdkAgent) nextFiller() string {
	next := a.lastFiller
	for next == a.lastFiller {
		next = fillers[rand.IntN(len(fillers))]
	}
	a.lastFiller = next
	return next
}
