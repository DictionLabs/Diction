package core

import (
	"bytes"
	"encoding/binary"
	"math"
)

// ParseOggOpusDurationMs returns an Ogg/Opus duration from the last granule position, or 0.
func ParseOggOpusDurationMs(data []byte) int64 {
	if len(data) < 27 || string(data[0:4]) != "OggS" {
		return 0
	}
	head := bytes.Index(data[:min(len(data), 512)], []byte("OpusHead"))
	if head < 0 || head+12 > len(data) {
		return 0
	}
	preSkip := int64(binary.LittleEndian.Uint16(data[head+10 : head+12]))

	// Scan back from the end for the last page header, tolerating a truncated tail.
	last := bytes.LastIndex(data, []byte("OggS"))
	for last >= 0 {
		if last+14 <= len(data) {
			gpu := binary.LittleEndian.Uint64(data[last+6 : last+14])
			if gpu > 0 && gpu <= math.MaxInt64 {
				samples := int64(gpu) - preSkip
				if samples < 0 {
					return 0
				}
				return samples * 1000 / 48000
			}
		}
		if last == 0 {
			break
		}
		last = bytes.LastIndex(data[:last], []byte("OggS"))
	}
	return 0
}

// ParseAudioDurationMs reads the duration from a WAV or Ogg/Opus payload.
func ParseAudioDurationMs(data []byte) int64 {
	if d := ParseWAVDurationMs(data); d > 0 {
		return d
	}
	return ParseOggOpusDurationMs(data)
}
