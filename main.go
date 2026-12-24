package main

import (
	"context"
	"fmt"
	"log"
	"os"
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
	listenCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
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

	var finalTranscript string
	for events := range transcript {
		log.Printf("you said: %v", events)
		if events.Final {
			finalTranscript = events.Text
			cancel() // stop the mic and STT
			break    // the turn is over, go answer
		}
	}
	if finalTranscript == "" {
		log.Println("heard nothing, exiting")
		return
	}

	// asking the agent
	reply, err := agent.Invoke(ctx, finalTranscript)
	if err != nil {
		log.Fatalf("asking agent: %v", err)
	}
	log.Printf("agent said: %q", reply)

	// Synthesizing the agent's reply
	audioStream, err := synth.Synthesize(ctx, reply)
	if err != nil {
		log.Fatal(err)
	}

	// play the audio
	if err := player.Play(ctx, audioStream); err != nil {
		log.Fatal(err)
	}
}
