package tts

import (
	"context"
	"encoding/base64"
	"io"
	"log"

	"github.com/elevenlabs/elevenlabs-go"
	elevenlabsclient "github.com/elevenlabs/elevenlabs-go/client"
	"github.com/elevenlabs/elevenlabs-go/core"
	"github.com/elevenlabs/elevenlabs-go/option"
	"github.com/elevenlabs/elevenlabs-go/texttospeech"
	"github.com/elevenlabs/elevenlabs-go/types"
)

type ElevenlabsTTS struct {
	client  *elevenlabsclient.Client
	voiceID string
	modelID string
}

func NewElevenlabsTTS(client *elevenlabsclient.Client, voiceID string, modelID string) *ElevenlabsTTS {
	return &ElevenlabsTTS{
		client:  client,
		voiceID: voiceID,
		modelID: modelID,
	}
}

func (e *ElevenlabsTTS) Synthesize(ctx context.Context, text <-chan string) (io.ReadCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	socket, err := e.client.TextToSpeech.Realtime(
		ctx, &texttospeech.TextToSpeechConnectRequest{
			VoiceId:      *elevenlabs.String(e.voiceID),
			ModelId:      elevenlabs.String(e.modelID),
			OutputFormat: elevenlabs.String("mp3_44100_128"),
		}, option.WithoutWebSocketReconnect())
	if err != nil {
		cancel()
		return nil, err
	}

	pr, pw := io.Pipe()
	done := make(chan struct{})

	socket.OnReceiveMessage(func(message *types.ReceiveMessage) {
		if output := message.GetAudioOutput(); output != nil {
			chunk, err := base64.StdEncoding.DecodeString(output.GetAudio())
			if err == nil {
				if _, err := pw.Write(chunk); err != nil {
					cancel()
				}
			}
		}
	})
	socket.OnError(func(err error) {
		log.Println("socket error:", err)
		pw.CloseWithError(err)
	})
	socket.OnDisconnected(func(reason core.DisconnectReason) {
		close(done)
	})
	socket.Start()

	send := func(m *types.SendMessage) error {
		return socket.SendSendMessage(ctx, m)
	}

	go func() {
		defer socket.Close()
		defer cancel()

		select {
		case <-done:
			pw.Close()
		case <-ctx.Done():
			pw.CloseWithError(ctx.Err())
		}
	}()
	go func() {
		// InitializeConnection
		if err := send(&types.SendMessage{InitializeConnection: &types.InitializeConnection{}}); err != nil {
			log.Printf("tts init: %v", err)
			cancel()
			return
		}
		log.Println("Initialized Connection with ElevenlabsTTS")

		for {
			select {
			case <-ctx.Done(): // barge-in
				return
			case chunk, ok := <-text:
				if !ok {
					// close the socket as no more text coming
					if err := send(&types.SendMessage{CloseConnection: &types.CloseConnection{}}); err != nil {
						log.Printf("tts close: %v", err)
						pw.CloseWithError(err)
						cancel()
					}
					return
				}
				if chunk == "" {
					continue // empty text can signal "end of input"
				}

				// Send the Chunk
				if err := send(&types.SendMessage{SendText: &types.SendText{Text: chunk}}); err != nil {
					log.Printf("tts send: %v", err)

					pw.CloseWithError(err)
					cancel()
					return
				}
			}
		}
	}()

	return pr, nil
}
