package stt

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"time"
)

type ElevenlabsSTT struct {
	apiKey      string
	apiEndPoint string
	modelID     string

	client *http.Client
}

type elevenlabsSTTResponse struct {
	Text string `json:"text"`
}

func NewElevenlabsSTT(apiKey string, apiEndPoint string, modelID string) *ElevenlabsSTT {
	return &ElevenlabsSTT{
		apiKey:      apiKey,
		apiEndPoint: apiEndPoint,
		modelID:     modelID,
		client:      &http.Client{Timeout: time.Second * 30},
	}
}

func (s *ElevenlabsSTT) Transcribe(ctx context.Context, audioStream []byte) (string, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)

	fw, err := w.CreateFormFile("file", "audio.raw")
	if err != nil {
		return "", fmt.Errorf("create file: %w", err)
	}

	if _, err := fw.Write(audioStream); err != nil {
		return "", fmt.Errorf("writing audioStream: %w", err)
	}

	if err := w.WriteField("model_id", s.modelID); err != nil {
		return "", fmt.Errorf("writing modelID: %w", err)
	}
	if err := w.WriteField("file_format", "pcm_s16le_16"); err != nil {
		return "", fmt.Errorf("writing file_format: %w", err)
	}

	if err := w.Close(); err != nil {
		return "", fmt.Errorf("closing multipart: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", s.apiEndPoint, &body)
	if err != nil {
		return "", fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("xi-api-key", s.apiKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("req sent: %w", err)
	}

	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading resp body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("elevenlabs returned %d: %s", resp.StatusCode, respBody)
	}

	var res elevenlabsSTTResponse
	err = json.Unmarshal(respBody, &res)
	if err != nil {
		return "", fmt.Errorf("unmarshalling res: %w", err)
	}
	return res.Text, nil
}
