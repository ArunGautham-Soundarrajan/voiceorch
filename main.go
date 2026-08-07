package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/ArunGautham-Soundarrajan/voiceorch/internal/audio"
)

func main() {
	// if err := godotenv.Load(); err != nil {
	// 	log.Println("Error loading .env files")
	// }
	//
	// key := os.Getenv("voice_api_key")
	// voiceID := os.Getenv("voice_id")
	//
	// synth := tts.NewElevenLabsProvider(voiceID, key)
	// player := audio.NewPlayer()
	//
	// ctx := context.Background()
	// audioStream, err := synth.Synthesize(ctx, "Hello! This is test audio to check if the speakers are working.")
	// if err != nil {
	// 	log.Fatal(err)
	// }
	//
	// if err := player.Play(ctx, audioStream); err != nil {
	// 	log.Fatal(err)
	//
	// }
	//
	mic := audio.NewMic()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	log.Println("recording for 5 seconds, speak into the mic...")
	pcm, err := mic.Capture(ctx)
	if err != nil {
		log.Fatalf("capture failed: %v", err)
	}
	log.Printf("captured %d bytes", len(pcm))

	f, err := os.Create("test.wav")
	if err != nil {
		log.Fatalf("creating file: %v", err)
	}
	defer f.Close()

	if err := audio.WriteWAV(f, pcm, 16000, 1); err != nil {
		log.Fatalf("writing wav: %v", err)
	}

	log.Println("wrote test.wav")
}
