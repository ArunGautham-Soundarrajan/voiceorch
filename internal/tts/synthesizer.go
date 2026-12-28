package tts

import (
	"context"
	"io"
)

type Synthesizer interface {
	Synthesize(ctx context.Context, text <-chan string) (io.ReadCloser, error)
}
