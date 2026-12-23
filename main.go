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
	modelID := os.Getenv("MODEL_ID")
	sttEndpoint := os.Getenv("STTENDPOINT")

	agentURL := os.Getenv("AGENT_URL")
	if agentURL == "" {
		agentURL = "http://localhost:8000/api"
	}
	agentApp := os.Getenv("AGENT_APP")
	if agentApp == "" {
		agentApp = "test_agent"
	}

	// initialise all the services
	transcriber := stt.NewElevenlabsSTT(key, sttEndpoint, modelID)
	synth := tts.NewElevenLabsProvider(voiceID, key)
	agents := llm.NewAdkAgentFactory(agentURL, agentApp, "u_local")
	player := audio.NewPlayer()
	mic := audio.NewMic()

	ctx := context.Background()

	// a fresh session per run so the server never says "already exists"
	agent, err := agents.NewSession(ctx, fmt.Sprintf("s_%d", time.Now().Unix()))
	if err != nil {
		log.Fatalf("creating agent session: %v", err)
	}

	// capturing audio
	recordCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	log.Println("recording for 5 seconds, speak into the mic...")
	pcm, err := mic.Capture(recordCtx)
	if err != nil {
		log.Fatalf("capture failed: %v", err)
	}
	log.Printf("captured %d bytes", len(pcm))

	// transcribing audioStream
	transcript, err := transcriber.Transcribe(ctx, pcm)
	if err != nil {
		log.Fatalf("transcribing audioStream: %v", err)
	}
	log.Printf("you said: %q", transcript)

	// asking the agent
	reply, err := agent.Invoke(ctx, transcript)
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
