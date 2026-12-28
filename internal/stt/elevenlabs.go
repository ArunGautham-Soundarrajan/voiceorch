package stt

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"

	elevenlabs "github.com/elevenlabs/elevenlabs-go"
	elevenlabsclient "github.com/elevenlabs/elevenlabs-go/client"
	"github.com/elevenlabs/elevenlabs-go/core"
	"github.com/elevenlabs/elevenlabs-go/option"
	sttclient "github.com/elevenlabs/elevenlabs-go/speechtotext/client"
	"github.com/elevenlabs/elevenlabs-go/types"
)

const (
	audioFormat = "pcm_16000" // must match the mic: 16kHz, 16-bit, mono

	// The model predicts when you've finished your turn. This much silence ends
	// it anyway if the model isn't sure. Lower is snappier when that happens,
	// but too low cuts you off mid-sentence.
	silenceThresholdSecs = 1.2

	// How sure the model must be that you've finished, from 0.7 to 0.95. Lower
	// replies sooner, but is more likely to cut you off when you pause.
	endOfTurnThreshold = 0.8
)

type ElevenlabsSTT struct {
	client *elevenlabsclient.Client
}

func NewElevenlabsSTT(client *elevenlabsclient.Client) *ElevenlabsSTT {
	return &ElevenlabsSTT{
		client: client,
	}
}

func (s *ElevenlabsSTT) Stream(ctx context.Context, audio <-chan []byte) (<-chan Event, error) {
	socket, err := s.client.SpeechToText.Realtime(ctx, &sttclient.SpeechToTextConnectRequest{
		ModelId:                 types.SpeechToTextRealtimeModelIdScribeV3Live,
		AudioFormat:             elevenlabs.String(audioFormat),
		CommitStrategy:          types.SpeechToTextRealtimeCommitStrategyTurnPrediction.Ptr(),
		VadSilenceThresholdSecs: elevenlabs.Float64(silenceThresholdSecs),
		EndOfTurnThreshold:      elevenlabs.Float64(endOfTurnThreshold),
		LanguageCode:            elevenlabs.String("en"),
	}, option.WithoutWebSocketReconnect())
	if err != nil {
		return nil, fmt.Errorf("connecting to realtime stt: %w", err)
	}

	// Cancelling this stops both goroutines below, whichever side fails first.
	ctx, cancel := context.WithCancel(ctx)

	// The SDK runs handlers one at a time and OnDisconnected comes last, so it
	// is safe for that handler to close incoming.
	incoming := make(chan Event)

	socket.OnReceiveTranscription(func(msg *types.ReceiveTranscription) {
		var ev Event
		switch {
		case msg.GetPartialTranscript() != nil:
			ev = Event{Text: msg.GetPartialTranscript().Text}
		case msg.GetCommittedTranscript() != nil:
			ev = Event{Text: msg.GetCommittedTranscript().Text, Final: true}
		case msg.GetSessionStarted() != nil:
			return
		default:
			// API errors (auth, quota, bad request...) arrive here, not in OnError.
			raw, _ := json.Marshal(msg)
			log.Printf("stt: %s", raw)
			return
		}
		if ev.Text == "" {
			return
		}
		select {
		case incoming <- ev:
		case <-ctx.Done():
		}
	})
	socket.OnUnknown(func(raw json.RawMessage) {
		log.Printf("stt: unknown message: %s", raw)
	})
	socket.OnError(func(err error) {
		log.Printf("stt: socket error: %v", err)
	})
	socket.OnDisconnected(func(reason core.DisconnectReason) {
		if ctx.Err() == nil { // not caused by us shutting down
			log.Printf("stt: disconnected: code=%d reason=%q err=%v", reason.Code, reason.Reason, reason.Err)
		}
		close(incoming)
	})
	socket.Start()

	go func() {
		if err := sendAudio(ctx, socket, audio); err != nil && ctx.Err() == nil {
			log.Printf("stt: sending audio: %v", err)
			cancel()
		}
	}()

	// This goroutine is the only one that writes to events, so it can close it.
	events := make(chan Event)
	go func() {
		defer socket.Close()
		defer cancel()
		defer close(events)
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-incoming:
				if !ok {
					return
				}
				select {
				case events <- ev:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return events, nil
}

// sendAudio forwards chunks to the socket until audio is closed or ctx is cancelled.
func sendAudio(ctx context.Context, socket *sttclient.SpeechToTextSocket, audio <-chan []byte) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case chunk, ok := <-audio:
			if !ok {
				return nil
			}
			err := socket.SendSendAudioChunk(ctx, &types.SendAudioChunk{
				InputAudioChunk: &types.InputAudioChunk{
					MessageType: elevenlabs.String("input_audio_chunk"), // the SDK doesn't fill this in
					AudioBase64: base64.StdEncoding.EncodeToString(chunk),
				},
			})
			if err != nil {
				return err
			}
		}
	}
}
