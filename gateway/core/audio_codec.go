package core

import (
	"bytes"
	"encoding/binary"
)

// Closed vocabulary for the audio_codec request tag, measured on the first audio bytes.
const (
	CodecPCMWAV  = "pcm_wav"  // RIFF/WAVE holding uncompressed samples (PCM, IEEE float, extensible)
	CodecPCMRaw  = "pcm_raw"  // headerless s16le samples: only ever assigned where the protocol says the bytes are PCM
	CodecOpus    = "opus"     // reserved for bare Opus packets; no route accepts them today, so it is never emitted
	CodecOggOpus = "ogg_opus" // Ogg container (the stream socket's `codec=opus` and HTTP uploads)
	CodecAAC     = "aac"      // ADTS AAC
	CodecM4A     = "m4a"      // ISO base media (MP4/M4A) container
	CodecMP3     = "mp3"
	CodecFLAC    = "flac"
	CodecWebM    = "webm" // Matroska/WebM container
	CodecUnknown = "unknown"
)

// IsUncompressedCodec reports whether the codec is uncompressed audio (WAV or raw PCM).
func IsUncompressedCodec(c string) bool { return c == CodecPCMWAV || c == CodecPCMRaw }

const (
	wavFormatPCM        = 0x0001
	wavFormatFloat      = 0x0003
	wavFormatMP3        = 0x0055
	wavFormatExtensible = 0xFFFE
	oggProbeBytes       = 128
)

// SniffAudioCodec classifies audio by magic bytes and returns "" when nothing matches.
func SniffAudioCodec(data []byte) string {
	switch {
	case len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WAVE")):
		return sniffWAV(data)
	case bytes.HasPrefix(data, oggMagic):
		return sniffOgg(data)
	case bytes.HasPrefix(data, webmMagic):
		return CodecWebM
	case bytes.HasPrefix(data, []byte("fLaC")):
		return CodecFLAC
	case bytes.HasPrefix(data, []byte("ID3")):
		return CodecMP3
	case len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")):
		return CodecM4A
	case len(data) >= 2 && data[0] == 0xFF:
		return sniffMPEGAudioFrame(data[1])
	}
	return ""
}

// WireAudioCodec is SniffAudioCodec plus the protocol default for headerless bytes.
func WireAudioCodec(data []byte, protocolDefault string) string {
	if c := SniffAudioCodec(data); c != "" {
		return c
	}
	if protocolDefault != "" {
		return protocolDefault
	}
	return CodecUnknown
}

func sniffWAV(data []byte) string {
	for i := 12; i+8 <= len(data); {
		id := string(data[i : i+4])
		size := int64(binary.LittleEndian.Uint32(data[i+4 : i+8]))
		if id == "fmt " {
			if i+10 > len(data) {
				break
			}
			switch binary.LittleEndian.Uint16(data[i+8 : i+10]) {
			case wavFormatPCM, wavFormatFloat, wavFormatExtensible:
				return CodecPCMWAV
			case wavFormatMP3:
				return CodecMP3
			default:
				return CodecUnknown
			}
		}
		i += 8 + int(size) + int(size%2)
	}
	return CodecPCMWAV // a RIFF/WAVE header with no readable fmt chunk yet: only PCM files are produced this way
}

func sniffOgg(data []byte) string {
	head := data
	if len(head) > oggProbeBytes {
		head = head[:oggProbeBytes]
	}
	if bytes.Contains(head, []byte("vorbis")) || bytes.Contains(head, []byte("\x7fFLAC")) || bytes.Contains(head, []byte("Speex")) {
		return CodecUnknown
	}
	return CodecOggOpus
}

// MPEG audio frames start with an 11-bit sync. Layer bits 00 mean ADTS AAC; any other layer is MP3.
func sniffMPEGAudioFrame(b1 byte) string {
	if b1&0xE0 != 0xE0 {
		return ""
	}
	switch layer := b1 >> 1 & 0x03; {
	case layer == 0 && b1&0xF0 == 0xF0:
		return CodecAAC
	case layer != 0 && b1>>3&0x03 != 1:
		return CodecMP3
	}
	return ""
}
