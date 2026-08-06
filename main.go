package main

import (
	"context"
	"log"
	"os"

	"github.com/ArunGautham-Soundarrajan/voiceorch/internal/audio"
	"github.com/ArunGautham-Soundarrajan/voiceorch/internal/tts"

	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Error loading .env files")
	}

	key := os.Getenv("voice_api_key")
	voiceID := os.Getenv("voice_id")

	synth := tts.NewElevenLabsProvider(voiceID, key)
	player := audio.NewPlayer()

	ctx := context.Background()
	audioStream, err := synth.Synthesize(ctx, "Hello! This is test audio to check if the speakers are working.")
	if err != nil {
		log.Fatal(err)
	}

	if err := player.Play(ctx, audioStream); err != nil {
		log.Fatal(err)
	}
}
