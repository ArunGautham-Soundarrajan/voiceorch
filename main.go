package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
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

	finalTranscripts := make(chan string, 4)
	go func() {
		defer close(finalTranscripts)
		for events := range transcript {
			log.Printf("you said: %v", events)
			if events.Final && events.Text != "" {
				finalTranscripts <- events.Text
			}
		}
	}()

	// asking the agent
	for finalTranscript := range finalTranscripts {
		if err := handleTurn(ctx, agent, synth, player, finalTranscript); err != nil {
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
	if err := player.Play(ctx, audioStream); err != nil {
		return fmt.Errorf("playing audio: %w", err)
	}

	if err := <-agentErr; err != nil {
		return fmt.Errorf("asking agent: %w", err)
	}
	return nil
}
