package core

import (
	"bytes"
	"os/exec"
	"testing"
)

func wavFile(t *testing.T, formatTag uint16, pcm int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := WriteWAVHeader(&b, pcm); err != nil {
		t.Fatal(err)
	}
	out := append(b.Bytes(), make([]byte, pcm)...)
	out[20], out[21] = byte(formatTag), byte(formatTag>>8)
	return out
}

func TestSniffAudioCodec_Magic(t *testing.T) {
	ogg := []byte("OggS\x00\x02" + string(make([]byte, 20)) + "\x13OpusHead\x01\x01\x00\x00")
	vorbis := []byte("OggS\x00\x02" + string(make([]byte, 20)) + "\x1e\x01vorbis\x00\x00\x00\x00")
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"wav pcm16", wavFile(t, 1, 3200), CodecPCMWAV},
		{"wav float", wavFile(t, 3, 3200), CodecPCMWAV},
		{"wav extensible", wavFile(t, 0xFFFE, 3200), CodecPCMWAV},
		{"wav header only (truncated)", wavFile(t, 1, 0)[:30], CodecPCMWAV},
		{"wav adpcm is not claimed as pcm", wavFile(t, 2, 3200), CodecUnknown},
		{"wav carrying mp3", wavFile(t, 0x55, 3200), CodecMP3},
		{"ogg opus", ogg, CodecOggOpus},
		{"ogg first bytes only", []byte("OggS\x00\x02"), CodecOggOpus},
		{"ogg vorbis", vorbis, CodecUnknown},
		{"webm", []byte("\x1a\x45\xdf\xa3\x9f\x42\x86\x81\x01"), CodecWebM},
		{"flac", []byte("fLaC\x00\x00\x00\x22"), CodecFLAC},
		{"mp3 id3", []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), CodecMP3},
		{"mp3 frame sync", []byte{0xFF, 0xFB, 0x90, 0x00}, CodecMP3},
		{"aac adts mpeg4", []byte{0xFF, 0xF1, 0x50, 0x80}, CodecAAC},
		{"aac adts mpeg2", []byte{0xFF, 0xF9, 0x50, 0x80}, CodecAAC},
		{"m4a M4A brand", append([]byte{0, 0, 0, 0x20}, []byte("ftypM4A \x00\x00\x00\x00")...), CodecM4A},
		{"m4a mp42 brand", append([]byte{0, 0, 0, 0x18}, []byte("ftypmp42\x00\x00\x00\x00")...), CodecM4A},
		{"m4a isom brand", append([]byte{0, 0, 0, 0x18}, []byte("ftypisom\x00\x00\x00\x00")...), CodecM4A},
		{"empty", nil, ""},
		{"too short", []byte("Og"), ""},
		{"raw pcm has no magic", bytes.Repeat([]byte{0x01, 0x02, 0x80, 0x7f}, 800), ""},
		{"random text", []byte("hello world, not audio"), ""},
	}
	for _, c := range cases {
		if got := SniffAudioCodec(c.data); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSniffAudioCodec_RealOggOpusFromFFmpeg(t *testing.T) {
	ogg := genOggOpus(t)
	if got := SniffAudioCodec(ogg); got != CodecOggOpus {
		t.Fatalf("real ogg/opus: got %q", got)
	}
	// the stream socket sends the container in chunks; the first one is what is sniffed
	if got := SniffAudioCodec(ogg[:64]); got != CodecOggOpus {
		t.Fatalf("first 64 bytes of real ogg/opus: got %q", got)
	}
}

func TestSniffAudioCodec_RealM4AFromFFmpeg(t *testing.T) {
	p := ensureFfmpeg(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-c:a", "aac", "-f", "mp4", "-movflags", "frag_keyframe+empty_moov"}, CodecM4A},
		{[]string{"-c:a", "aac", "-f", "adts"}, CodecAAC},
		{[]string{"-c:a", "flac", "-f", "flac"}, CodecFLAC},
		{[]string{"-c:a", "libopus", "-f", "webm"}, CodecWebM},
		{[]string{"-c:a", "pcm_s16le", "-f", "wav"}, CodecPCMWAV},
	} {
		args := append([]string{"-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=16000:cl=mono", "-t", "0.2"}, c.args...)
		args = append(args, "pipe:1")
		cmd := exec.Command(p, args...)
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Run(); err != nil || out.Len() == 0 {
			t.Logf("ffmpeg %v unavailable: %v", c.args, err)
			continue
		}
		if got := SniffAudioCodec(out.Bytes()); got != c.want {
			t.Errorf("ffmpeg %v: got %q, want %q", c.args, got, c.want)
		}
	}
}

func TestWireAudioCodec_ProtocolFallbacks(t *testing.T) {
	raw := bytes.Repeat([]byte{0x01, 0x02, 0x80, 0x7f}, 800)
	if got := WireAudioCodec(raw, CodecPCMRaw); got != CodecPCMRaw {
		t.Errorf("headerless frames on a PCM socket: %q", got)
	}
	if got := WireAudioCodec(raw, ""); got != CodecUnknown {
		t.Errorf("headerless body with no protocol default: %q", got)
	}
	// a magic match always beats the declared default
	if got := WireAudioCodec(wavFile(t, 1, 3200), CodecPCMRaw); got != CodecPCMWAV {
		t.Errorf("wav on a PCM socket: %q", got)
	}
	if got := WireAudioCodec([]byte("OggS\x00\x02"), CodecPCMRaw); got != CodecOggOpus {
		t.Errorf("ogg on a PCM socket: %q", got)
	}
}

func TestIsUncompressedCodec(t *testing.T) {
	for c, want := range map[string]bool{
		CodecPCMWAV: true, CodecPCMRaw: true,
		CodecOggOpus: false, CodecOpus: false, CodecAAC: false, CodecM4A: false,
		CodecMP3: false, CodecFLAC: false, CodecWebM: false, CodecUnknown: false, "": false,
	} {
		if got := IsUncompressedCodec(c); got != want {
			t.Errorf("%q: %v", c, got)
		}
	}
}
