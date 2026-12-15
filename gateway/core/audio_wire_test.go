package core

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type wireRecord struct {
	mu    sync.Mutex
	calls []wireCall
}

type wireCall struct {
	codec string
	bytes int64
}

func (w *wireRecord) hook(_ context.Context, codec string, n int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls = append(w.calls, wireCall{codec, n})
}

// last is what the request log row ends up with: the last hook call wins.
func (w *wireRecord) last(t *testing.T) wireCall {
	t.Helper()
	// the socket handlers report from a deferred finish(), which can run after the client's answer
	deadline := time.Now().Add(3 * time.Second)
	for {
		w.mu.Lock()
		n := len(w.calls)
		var last wireCall
		if n > 0 {
			last = w.calls[n-1]
		}
		w.mu.Unlock()
		if n > 0 {
			return last
		}
		if time.Now().After(deadline) {
			t.Fatal("OnAudioWire never fired")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func postAudio(t *testing.T, g *Gateway, fileName string, audio []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("language", "en")
	fw, err := mw.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(audio)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	g.TranscriptionHandler().ServeHTTP(rec, req)
	return rec
}

func TestTranscription_RecordsWireCodecAndBytes(t *testing.T) {
	ogg := genOggOpus(t)
	pcm := wavFile(t, 1, 32000)
	for _, c := range []struct {
		name     string
		fileName string
		audio    []byte
		want     string
	}{
		{"wav upload is uncompressed", "audio.wav", pcm, CodecPCMWAV},
		{"ogg upload", "audio.ogg", ogg, CodecOggOpus},
		{"a wav named .m4a is still wav", "audio.m4a", pcm, CodecPCMWAV},
		{"an ogg named .wav is still ogg", "audio.wav", ogg, CodecOggOpus},
		{"headerless bytes are unknown, not guessed", "audio.raw", bytes.Repeat([]byte{1, 2, 3, 4}, 100), CodecUnknown},
	} {
		b := echoTranscript(t, "ok")
		g := makeGateway(b.URL, false, 10<<20)
		rec := &wireRecord{}
		g.OnAudioWire = rec.hook
		if got := postAudio(t, g, c.fileName, c.audio); got.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", c.name, got.Code, got.Body.String())
		}
		got := rec.last(t)
		if got.codec != c.want || got.bytes != int64(len(c.audio)) {
			t.Errorf("%s: got %+v, want codec %q bytes %d", c.name, got, c.want, len(c.audio))
		}
	}
}

func TestTranscription_WireCodecRecordedBeforeConversion(t *testing.T) {
	ogg := genOggOpus(t)
	b := echoTranscript(t, "ok")
	g := makeGateway(b.URL, true, 10<<20)
	rec := &wireRecord{}
	g.OnAudioWire = rec.hook
	if got := postAudio(t, g, "audio.ogg", ogg); got.Code != http.StatusOK {
		t.Fatalf("status %d: %s", got.Code, got.Body.String())
	}
	if got := rec.last(t); got.codec != CodecOggOpus || got.bytes != int64(len(ogg)) {
		t.Errorf("a NeedsWAV backend decodes to WAV; the record must still describe the upload: %+v", got)
	}
}

func TestTranscription_RawBodyWithoutMultipartIsSniffed(t *testing.T) {
	b := echoTranscript(t, "ok")
	g := makeGateway(b.URL, false, 10<<20)
	rec := &wireRecord{}
	g.OnAudioWire = rec.hook
	pcm := wavFile(t, 1, 3200)
	req := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", bytes.NewReader(pcm))
	req.Header.Set("Content-Type", "audio/wav")
	g.TranscriptionHandler().ServeHTTP(httptest.NewRecorder(), req)
	if got := rec.last(t); got.codec != CodecPCMWAV || got.bytes != int64(len(pcm)) {
		t.Errorf("got %+v", got)
	}
}

func dialStream(t *testing.T, srv *httptest.Server, query string, opus bool) (*websocket.Conn, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	opts := &websocket.DialOptions{}
	if opus {
		opts.Subprotocols = []string{opusSubprotocol}
	}
	conn, _, err := websocket.Dial(ctx, wsURL(srv, query), opts)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn, ctx
}

func finishStream(ctx context.Context, t *testing.T, conn *websocket.Conn) {
	t.Helper()
	done, _ := json.Marshal(map[string]string{"action": "done"})
	if err := conn.Write(ctx, websocket.MessageText, done); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("read result: %v", err)
	}
}

func TestStream_PCMSocketRecordsPCMRawAndTotalBytes(t *testing.T) {
	b := echoTranscript(t, "ok")
	g := makeGateway(b.URL, false, 10<<20)
	rec := &wireRecord{}
	g.OnAudioWire = rec.hook
	srv := httptest.NewServer(trackHandler(g.StreamingHandler()))
	t.Cleanup(srv.Close)

	conn, ctx := dialStream(t, srv, "language=en", false)
	chunk := bytes.Repeat([]byte{1, 2, 3, 4}, 800)
	for range 5 {
		if err := conn.Write(ctx, websocket.MessageBinary, chunk); err != nil {
			t.Fatal(err)
		}
	}
	finishStream(ctx, t, conn)
	if got := rec.last(t); got.codec != CodecPCMRaw || got.bytes != int64(5*len(chunk)) {
		t.Errorf("got %+v, want pcm_raw %d", got, 5*len(chunk))
	}
}

func TestStream_PCMSocketThatSendsAWAVIsMeasuredAsWAV(t *testing.T) {
	b := echoTranscript(t, "ok")
	g := makeGateway(b.URL, false, 10<<20)
	rec := &wireRecord{}
	g.OnAudioWire = rec.hook
	srv := httptest.NewServer(trackHandler(g.StreamingHandler()))
	t.Cleanup(srv.Close)

	conn, ctx := dialStream(t, srv, "language=en", false)
	wav := wavFile(t, 1, 6400)
	if err := conn.Write(ctx, websocket.MessageBinary, wav); err != nil {
		t.Fatal(err)
	}
	finishStream(ctx, t, conn)
	if got := rec.last(t); got.codec != CodecPCMWAV {
		t.Errorf("got %+v", got)
	}
}

func TestStream_OpusSocketRecordsOggOpusAndBytesInChunks(t *testing.T) {
	ogg := genOggOpus(t)
	b := echoTranscript(t, "ok")
	g := makeGateway(b.URL, false, 10<<20)
	rec := &wireRecord{}
	g.OnAudioWire = rec.hook
	srv := httptest.NewServer(trackHandler(g.StreamingHandler()))
	t.Cleanup(srv.Close)

	conn, ctx := dialStream(t, srv, "codec=opus", true)
	cut := len(ogg) / 2
	for _, part := range [][]byte{ogg[:cut], ogg[cut:]} {
		if err := conn.Write(ctx, websocket.MessageBinary, part); err != nil {
			t.Fatal(err)
		}
	}
	finishStream(ctx, t, conn)
	if got := rec.last(t); got.codec != CodecOggOpus || got.bytes != int64(len(ogg)) {
		t.Errorf("got %+v, want ogg_opus %d", got, len(ogg))
	}
}

func TestStream_FailedSessionStillRecordsWhatArrived(t *testing.T) {
	b := echoTranscript(t, "ok")
	g := makeGateway(b.URL, false, 10<<20)
	rec := &wireRecord{}
	g.OnAudioWire = rec.hook
	srv := httptest.NewServer(trackHandler(g.StreamingHandler()))
	t.Cleanup(srv.Close)

	conn, ctx := dialStream(t, srv, "language=en", false)
	if err := conn.Write(ctx, websocket.MessageBinary, bytes.Repeat([]byte{9, 8}, 1600)); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close(websocket.StatusGoingAway, "client left")
	if got := rec.last(t); got.codec != CodecPCMRaw || got.bytes != 3200 {
		t.Errorf("an aborted socket must still show what it sent: %+v", got)
	}
}

func TestStream_NoAudioRecordsNothing(t *testing.T) {
	b := echoTranscript(t, "ok")
	g := makeGateway(b.URL, false, 10<<20)
	rec := &wireRecord{}
	g.OnAudioWire = rec.hook
	srv := httptest.NewServer(trackHandler(g.StreamingHandler()))
	t.Cleanup(srv.Close)
	conn, ctx := dialStream(t, srv, "language=en", false)
	done, _ := json.Marshal(map[string]string{"action": "done"})
	_ = conn.Write(ctx, websocket.MessageText, done)
	_, _, _ = conn.Read(ctx)
	time.Sleep(200 * time.Millisecond)
	rec.mu.Lock()
	defer rec.mu.Unlock()
	for _, c := range rec.calls {
		if c.bytes != 0 {
			t.Errorf("zero-audio socket reported %+v", c)
		}
	}
}
