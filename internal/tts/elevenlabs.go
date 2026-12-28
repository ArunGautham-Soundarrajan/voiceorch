package tts

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/elevenlabs/elevenlabs-go"
	elevenlabsclient "github.com/elevenlabs/elevenlabs-go/client"
	"github.com/elevenlabs/elevenlabs-go/core"
	"github.com/elevenlabs/elevenlabs-go/option"
	"github.com/elevenlabs/elevenlabs-go/texttodialogue"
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

// Synthesize speaks text as it arrives. It uses the text-to-dialogue socket, the
// only streaming one that accepts v4 models, so modelID must be a v3 or v4 model.
func (e *ElevenlabsTTS) Synthesize(ctx context.Context, text <-chan string) (io.ReadCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	socket, err := e.client.TextToDialogue.Realtime(
		ctx, &texttodialogue.TextToDialogueConnectRequest{
			ModelId:      elevenlabs.String(e.modelID),
			OutputFormat: elevenlabs.String("mp3_44100_128"),
		}, option.WithoutWebSocketReconnect())
	if err != nil {
		cancel()
		return nil, err
	}

	pr, pw := io.Pipe()
	done := make(chan struct{})

	socket.OnReceiveTextToDialogueWebsocketMessage(func(message *types.ReceiveTextToDialogueWebsocketMessage) {
		switch {
		case message.AudioChunk != nil && message.AudioChunk.Audio != nil:
			chunk, err := base64.StdEncoding.DecodeString(*message.AudioChunk.Audio)
			if err == nil {
				if _, err := pw.Write(chunk); err != nil {
					cancel()
				}
			}
		case message.Error != nil:
			// API errors (bad voice, model, quota...) arrive here, not in OnError.
			pw.CloseWithError(fmt.Errorf("elevenlabs tts: %s: %s", message.Error.Error, message.Error.Message))
			cancel()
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

	send := func(m *types.TextToDialogueClientMessage) error {
		return socket.SendTextToDialogueClientMessage(ctx, m)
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
		// The first message must register the voice.
		if err := send(&types.TextToDialogueClientMessage{Voices: []string{e.voiceID}}); err != nil {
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
					if err := send(&types.TextToDialogueClientMessage{CloseSocket: elevenlabs.Bool(true)}); err != nil {
						log.Printf("tts close: %v", err)
						pw.CloseWithError(err)
						cancel()
					}
					return
				}
				if chunk == "" {
					continue // nothing to say
				}

				// Send the Chunk
				msg := &types.TextToDialogueClientMessage{
					Inputs: []*types.TextToDialogueClientMessageInputsItem{{Text: chunk, VoiceId: e.voiceID}},
				}
				if strings.HasSuffix(chunk, ". ") || strings.HasSuffix(chunk, "! ") {
					// A finished sentence: speak it now instead of waiting for more text.
					msg.Flush = elevenlabs.Bool(true)
				}
				if err := send(msg); err != nil {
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
