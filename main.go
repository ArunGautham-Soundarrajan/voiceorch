package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"time"

	"github.com/ArunGautham-Soundarrajan/voiceorch/internal/audio"
	"github.com/ArunGautham-Soundarrajan/voiceorch/internal/llm"
	"github.com/ArunGautham-Soundarrajan/voiceorch/internal/stt"
	"github.com/ArunGautham-Soundarrajan/voiceorch/internal/tts"
	"github.com/elevenlabs/elevenlabs-go"
	"github.com/elevenlabs/elevenlabs-go/option"
	"github.com/joho/godotenv"

	elevenlabsclient "github.com/elevenlabs/elevenlabs-go/client"
)

type bargeIn struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Error loading .env files")
	}

	key := os.Getenv("VOICE_API_KEY")
	voiceID := os.Getenv("VOICE_ID")
	modelID := os.Getenv("MODEL_ID")
	agentURL := os.Getenv("AGENT_URL")
	agentApp := os.Getenv("AGENT_APP")

	if agentURL == "" {
		agentURL = "http://localhost:8000/api"
	}

	// one elevenlabsclient which can be used for both STT and TTS
	client := elevenlabsclient.NewClient(
		option.WithApiKey(elevenlabs.String(key)),
	)

	// initialise all the services
	transcriber := stt.NewElevenlabsSTT(client)
	synth := tts.NewElevenlabsTTS(client, voiceID, modelID)
	player := audio.NewPlayer()

	ctx := context.Background()

	// a fresh session per run so the server never says "already exists"
	agent, err := llm.NewAgent(ctx, agentURL, agentApp, "u_local", fmt.Sprintf("s_%d", time.Now().Unix()))
	if err != nil {
		log.Fatalf("creating agent: %v", err)
	}

	// capturing audio; listening gets its own context so that stopping it
	// doesn't cancel the agent, TTS and player calls below
	listenCtx, cancel := signal.NotifyContext(ctx, os.Interrupt)
	defer cancel()

	log.Println("listening, speak into the mic...")
	chunk, err := audio.NewMic().Capture(listenCtx)
	if err != nil {
		log.Fatalf("capture failed: %v", err)
	}

	// transcribing audioStream
	transcript, err := transcriber.Stream(listenCtx, chunk)
	if err != nil {
		log.Fatalf("transcribing audioStream: %v", err)
	}

	// declare a context cancel function
	var mu sync.Mutex
	cancelTurn := context.CancelFunc(func() {})

	finalTranscripts := make(chan string, 4)
	go func() {
		defer close(finalTranscripts)
		for events := range transcript {
			log.Printf("you said: %v", events)

			// Cancel the context as we don't want to process the previous request
			// if the user barges in
			// TODO: Smartly completely the agent calls even when barge in as the user might
			// be just agreeing to the fillers.
			if events.Text != "" {
				mu.Lock()
				cancelTurn()
				mu.Unlock()
			}
			if events.Final && events.Text != "" {
				finalTranscripts <- events.Text
			}
		}
	}()

	// asking the agent
	for finalTranscript := range finalTranscripts {

		// create a new context for every turn as we can't cancel the already cancelled context.
		turnCtx, c := context.WithCancel(ctx)

		// assign the context with func the cancel function
		mu.Lock()
		cancelTurn = c
		mu.Unlock()

		// add the times stamp here rather than a tool, cause tool calls add latency.
		// works for now, change later
		now := time.Now().Format("Mon 2 Jan 2006, 15:04 MST")
		finalTranscript = fmt.Sprintf("[%s] %s", now, finalTranscript)
		err := handleTurn(turnCtx, agent, synth, player, finalTranscript)
		c() // free the context once the turn is over

		if err != nil && !errors.Is(err, context.Canceled) {
			log.Println("turn failed", err)
		}
	}
}

func handleTurn(ctx context.Context, agent llm.Agent, synth tts.Synthesizer, player *audio.Player, text string) error {
	modelResp := make(chan string)
	agentErr := make(chan error, 1)

	go func() {
		defer close(modelResp) // ends the range loop below
		agentErr <- agent.InvokeSSE(ctx, text, modelResp)
	}()

	audioStream, err := synth.Synthesize(ctx, modelResp)
	if err != nil {
		return fmt.Errorf("synthesizing: %w", err)
	}

	defer audioStream.Close()
	// play the audio
	// TODO: Capture how many sentences or words where spoken when barge in.
	// Remove them from session memory in the agent or Attach that to the model input.
	// could potentially use this https://elevenlabs.io/docs/api-reference/text-to-dialogue/ttd-websocket#request.query.sync_alignment
	if err := player.Play(ctx, audioStream); err != nil {
		return fmt.Errorf("playing audio: %w", err)
	}

	if err := <-agentErr; err != nil {
		return fmt.Errorf("asking agent: %w", err)
	}
	return nil
}
