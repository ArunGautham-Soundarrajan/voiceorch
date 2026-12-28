// Package audio provides interface to play audio through systems default speaker
// and uses mic to capture the audio
package audio

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/gopxl/beep"
	"github.com/gopxl/beep/mp3"
	"github.com/gopxl/beep/speaker"
)

type Player struct {
	initOnce sync.Once
}

func NewPlayer() *Player {
	return &Player{}
}

func (p *Player) Play(ctx context.Context, audio io.ReadCloser) error {
	defer audio.Close()
	streamer, format, err := mp3.Decode(audio)
	if err != nil {
		return fmt.Errorf("decoding audio: %w", err)
	}

	defer streamer.Close()

	p.initOnce.Do(func() {
		speaker.Init(format.SampleRate, format.SampleRate.N(time.Second/10))
	})

	done := make(chan struct{})

	speaker.Play(beep.Seq(streamer, beep.Callback(func() {
		close(done)
	})))

	select {
	case <-done:
		if err := streamer.Err(); err != nil {
			return fmt.Errorf("streaming audio: %w", err)
		}
	case <-ctx.Done():
		speaker.Clear()
		return ctx.Err()
	}
	return nil
}
