package audio

import (
	"encoding/binary"
	"io"
)

func WriteWAV(w io.Writer, pcm []byte, sampleRate int, numChannels int) error {
	const bitsPerSample = 16
	byteRate := sampleRate * numChannels * bitsPerSample / 8
	blockAlign := numChannels * bitsPerSample / 8
	dataSize := len(pcm)

	header := []struct {
		v any
	}{
		{[]byte("RIFF")},
		{uint32(36 + dataSize)},
		{[]byte("WAVE")},
		{[]byte("fmt ")},
		{uint32(16)},
		{uint16(1)}, // PCM format
		{uint16(numChannels)},
		{uint32(sampleRate)},
		{uint32(byteRate)},
		{uint16(blockAlign)},
		{uint16(bitsPerSample)},
		{[]byte("data")},
		{uint32(dataSize)},
	}
	for _, h := range header {
		if err := binary.Write(w, binary.LittleEndian, h.v); err != nil {
			return err
		}
	}
	_, err := w.Write(pcm)
	return err
}
