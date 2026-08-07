package audio

import (
	"context"
	"fmt"
	"sync"

	"github.com/gen2brain/malgo"
)

type Mic struct{}

func NewMic() *Mic {
	return &Mic{}
}

func (m *Mic) Capture(ctx context.Context) ([]byte, error) {
	mctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("initializing malgo: %w", err)
	}
	defer mctx.Uninit()

	cfg := malgo.DefaultDeviceConfig(malgo.Capture)
	cfg.Capture.Format = malgo.FormatS16
	cfg.Capture.Channels = 1
	cfg.SampleRate = 16000

	var buf []byte
	var mu sync.Mutex
	onData := func(_, in []byte, _ uint32) {
		mu.Lock()
		buf = append(buf, in...)
		mu.Unlock()
	}

	device, err := malgo.InitDevice(mctx.Context, malgo.DeviceConfig{
		DeviceType: malgo.Capture,
		Capture:    cfg.Capture,
		SampleRate: cfg.SampleRate,
	}, malgo.DeviceCallbacks{Data: onData})
	if err != nil {
		return nil, fmt.Errorf("initializing device %w", err)
	}
	if err := device.Start(); err != nil {
		return nil, fmt.Errorf("starting device: %w", err)
	}

	<-ctx.Done()
	device.Stop()

	mu.Lock()
	defer mu.Unlock()
	return buf, nil
}
