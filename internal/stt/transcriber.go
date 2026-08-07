// Package stt provides the interface to transcribe audioStream into text
// elevenlabs is the only available implementation for speech to text at the time of writing
package stt

import "context"

type Transcriber interface {
	Transcribe(ctx context.Context, audioStream []byte) (string, error)
}
