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
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Error loading .env files")
	}

	key := os.Getenv("VOICE_API_KEY")

	voiceID := os.Getenv("VOICE_ID")

	agentURL := os.Getenv("AGENT_URL")
	if agentURL == "" {
		agentURL = "http://localhost:8000/api"
	}
	agentApp := os.Getenv("AGENT_APP")
	if agentApp == "" {
		agentApp = "test_agent"
	}

	// initialise all the services
	transcriber := stt.NewElevenlabsSTT(key)
	synth := tts.NewElevenLabsProvider(voiceID, key)
	agents := llm.NewAdkAgentFactory(agentURL, agentApp, "u_local")
	player := audio.NewPlayer()

	ctx := context.Background()

	// a fresh session per run so the server never says "already exists"
	agent, err := agents.NewSession(ctx, fmt.Sprintf("s_%d", time.Now().Unix()))
	if err != nil {
		log.Fatalf("creating agent session: %v", err)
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
	reply, err := agent.Invoke(ctx, text)
	if err != nil {
		return fmt.Errorf("asking agent: %w", err)
	}
	log.Printf("agent said: %q", reply)

	// Synthesizing the agent's reply
	audioStream, err := synth.Synthesize(ctx, reply)
	if err != nil {
		return fmt.Errorf("synthesizing: %w", err)
	}

	// play the audio
	if err := player.Play(ctx, audioStream); err != nil {
		return fmt.Errorf("playing audio: %w", err)
	}
	return nil
}
