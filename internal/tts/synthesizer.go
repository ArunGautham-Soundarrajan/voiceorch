package tts

import (
	"context"
	"io"
)

type Synthesizer interface {
	Synthesize(ctx context.Context, text string) (io.ReadCloser, error)
}
