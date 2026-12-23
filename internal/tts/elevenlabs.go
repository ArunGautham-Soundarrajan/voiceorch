package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type ElevenLabsProvider struct {
	apiKey  string
	voiceID string
	client  *http.Client
}

func NewElevenLabsProvider(voiceID, apiKey string) *ElevenLabsProvider {

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSHandshakeTimeout = 3 * time.Second
	transport.ResponseHeaderTimeout = 15 * time.Second
	return &ElevenLabsProvider{
		apiKey:  apiKey,
		voiceID: voiceID,
		client:  &http.Client{Transport: transport},
	}
}
func (e *ElevenLabsProvider) Synthesize(ctx context.Context, text string) (io.ReadCloser, error) {

	url := fmt.Sprintf("https://api.elevenlabs.io/v1/text-to-speech/%s", e.voiceID)

	payload := map[string]string{
		"text": text,
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal payload: %w", err)
	}

	reqBody := bytes.NewReader(jsonBytes)
	req, err := http.NewRequestWithContext(ctx, "POST", url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req.Header.Set("xi-api-key", e.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, fmt.Errorf("elevenlabs: status %d", resp.StatusCode)
	}
	return resp.Body, nil
}
