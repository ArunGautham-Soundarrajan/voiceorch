package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/ArunGautham-Soundarrajan/voiceorch/internal/audio"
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

	// initialise all the services
	transcriber := stt.NewElevenlabsSTT(key, sttEndpoint, modelID)
	synth := tts.NewElevenLabsProvider(voiceID, key)
	player := audio.NewPlayer()
	mic := audio.NewMic()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// capturing audio
	log.Println("recording for 5 seconds, speak into the mic...")
	pcm, err := mic.Capture(ctx)
	if err != nil {
		log.Fatalf("capture failed: %v", err)
	}
	log.Printf("captured %d bytes", len(pcm))

	// transcribing audioStream
	transcript, err := transcriber.Transcribe(context.TODO(), pcm)
	if err != nil {
		log.Fatalf("transcribing audioStream: %v", err)
	}

	ctx = context.Background()
	defer cancel()

	// Synthesizing transcript from transcriber
	audioStream, err := synth.Synthesize(ctx, transcript)
	if err != nil {
		log.Fatal(err)
	}

	// play the audio
	if err := player.Play(ctx, audioStream); err != nil {
		log.Fatal(err)
	}
}
