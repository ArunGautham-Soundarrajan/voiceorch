// Package stt provides the interface to transcribe audioStream into text
// elevenlabs is the only available implementation for speech to text at the time of writing
package stt

import "context"

// Event is a transcript update for the current turn.
type Event struct {
	Text  string
	Final bool // false: still speaking, true: the speaker stopped
}

type Transcriber interface {
	// Stream transcribes audio until ctx is cancelled or the connection is lost,
	// then closes the returned channel.
	Stream(ctx context.Context, audio <-chan []byte) (<-chan Event, error)
}
