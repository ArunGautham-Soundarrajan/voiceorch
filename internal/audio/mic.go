package audio

import (
	"context"
	"fmt"

	"github.com/gen2brain/malgo"
)

type Mic struct{}

func NewMic() *Mic {
	return &Mic{}
}

func (m *Mic) Capture(ctx context.Context) (<-chan []byte, error) {
	mctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("initializing malgo: %w", err)
	}

	cfg := malgo.DefaultDeviceConfig(malgo.Capture)
	cfg.Capture.Format = malgo.FormatS16
	cfg.Capture.Channels = 1
	cfg.SampleRate = 16000

	out := make(chan []byte, 16)
	var buf []byte
	onData := func(_, in []byte, _ uint32) {
		buf = append(buf, in...)
		if len(buf) >= 3200 {
			select {
			case out <- buf:
			default:
			}
			buf = nil
		}
	}

	device, err := malgo.InitDevice(mctx.Context, malgo.DeviceConfig{
		DeviceType: malgo.Capture,
		Capture:    cfg.Capture,
		SampleRate: cfg.SampleRate,
	}, malgo.DeviceCallbacks{Data: onData})
	if err != nil {
		mctx.Uninit()
		return nil, fmt.Errorf("initializing device %w", err)
	}
	if err := device.Start(); err != nil {
		device.Uninit()
		mctx.Uninit()
		return nil, fmt.Errorf("starting device: %w", err)
	}

	go func() {
		<-ctx.Done()
		device.Stop()
		device.Uninit()
		mctx.Uninit()
		close(out)
	}()
	return out, nil
}
