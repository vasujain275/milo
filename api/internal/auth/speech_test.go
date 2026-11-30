package auth

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testWAV(pcmBytes int) []byte {
	data := make([]byte, 44+pcmBytes)
	copy(data[0:4], "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
	copy(data[8:12], "WAVE")
	copy(data[12:16], "fmt ")
	binary.LittleEndian.PutUint32(data[16:20], 16)
	binary.LittleEndian.PutUint16(data[20:22], 1)
	binary.LittleEndian.PutUint16(data[22:24], 1)
	binary.LittleEndian.PutUint32(data[24:28], 16000)
	binary.LittleEndian.PutUint32(data[28:32], 32000)
	binary.LittleEndian.PutUint16(data[32:34], 2)
	binary.LittleEndian.PutUint16(data[34:36], 16)
	copy(data[36:40], "data")
	binary.LittleEndian.PutUint32(data[40:44], uint32(pcmBytes))
	return data
}

func TestValidSpeechWAV(t *testing.T) {
	if !validSpeechWAV(testWAV(maxSpeechPCMBytes)) {
		t.Fatal("15-second canonical PCM16 WAV was rejected")
	}
	for name, mutate := range map[string]func([]byte){
		"wrong sample rate": func(b []byte) { binary.LittleEndian.PutUint32(b[24:28], 8000) },
		"stereo":            func(b []byte) { binary.LittleEndian.PutUint16(b[22:24], 2) },
		"wrong format":      func(b []byte) { binary.LittleEndian.PutUint16(b[20:22], 3) },
		"bad data length":   func(b []byte) { binary.LittleEndian.PutUint32(b[40:44], 2) },
	} {
		t.Run(name, func(t *testing.T) {
			data := testWAV(320)
			mutate(data)
			if validSpeechWAV(data) {
				t.Fatal("invalid WAV was accepted")
			}
		})
	}
	if validSpeechWAV(testWAV(maxSpeechPCMBytes + 2)) {
		t.Fatal("WAV longer than 15 seconds was accepted")
	}
}

func TestSpeechProviderRequestContracts(t *testing.T) {
	for _, tt := range []struct {
		name, model string
		client      speechClient
	}{
		{name: "openai", model: "gpt-transcribe", client: newSpeechClient(Config{SpeechProvider: "openai", SpeechAPIKey: "fixture-key"})},
		{name: "groq", model: "whisper-large-v3-turbo", client: newSpeechClient(Config{SpeechProvider: "groq", SpeechAPIKey: "fixture-key"})},
		{name: "custom", model: "fixture-model", client: speechClient{mode: "custom", model: "fixture-model", apiKey: "fixture-key"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer fixture-key" || !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data;") {
					t.Errorf("unexpected provider request headers: %v", r.Header)
					http.Error(w, "bad request", http.StatusBadRequest)
					return
				}
				reader, err := r.MultipartReader()
				if err != nil {
					t.Errorf("multipart request: %v", err)
					return
				}
				fields := map[string]string{}
				fileSeen := false
				for {
					part, err := reader.NextPart()
					if err == io.EOF {
						break
					}
					if err != nil {
						t.Errorf("read part: %v", err)
						return
					}
					contents, err := io.ReadAll(part)
					if err != nil {
						t.Errorf("read part contents: %v", err)
						return
					}
					if part.FormName() == "file" {
						fileSeen = string(contents) == string(testWAV(320))
					} else {
						fields[part.FormName()] = string(contents)
					}
				}
				if !fileSeen || fields["model"] != tt.model || fields["response_format"] != "json" {
					t.Errorf("multipart fields = %#v file=%v", fields, fileSeen)
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]string{"text": "  Mark this episode watched  "})
			}))
			defer server.Close()
			tt.client.endpoint = server.URL
			text, status, err := tt.client.transcribe(t.Context(), testWAV(320))
			if err != nil || status != http.StatusOK || text != "Mark this episode watched" {
				t.Fatalf("transcribe() = %q, %d, %v", text, status, err)
			}
		})
	}
}

func TestSpeechProviderStatusAndTranscriptBounds(t *testing.T) {
	for _, tt := range []struct {
		name       string
		status     int
		body       string
		wantErr    bool
		wantStatus int
	}{
		{name: "provider rate limit", status: http.StatusTooManyRequests, body: `{}`, wantErr: true, wantStatus: http.StatusTooManyRequests},
		{name: "oversized body", status: http.StatusOK, body: `{"text":"` + strings.Repeat("x", 65<<10) + `"}`, wantErr: true, wantStatus: http.StatusOK},
		{name: "transcript over bound", status: http.StatusOK, body: `{"text":"` + strings.Repeat("x", maxSpeechTextBytes+1) + `"}`, wantErr: true, wantStatus: http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()
			client := speechClient{endpoint: server.URL, model: "model", apiKey: "key"}
			_, status, err := client.transcribe(t.Context(), testWAV(320))
			if (err != nil) != tt.wantErr || status != tt.wantStatus {
				t.Fatalf("transcribe() status=%d err=%v, want status=%d err=%v", status, err, tt.wantStatus, tt.wantErr)
			}
		})
	}
}

func TestSpeechAccountConcurrencyAndInterval(t *testing.T) {
	h := &Handler{speechByAccount: make(map[int64]*speechAccountLimit), now: time.Now}
	now := time.Now()
	if got := h.acquireSpeech(1, now); got != "" {
		t.Fatalf("first request error = %q", got)
	}
	h.markSpeechStart(1, now)
	if got := h.acquireSpeech(1, now); got != "speech_busy" {
		t.Fatalf("overlapping request error = %q, want speech_busy", got)
	}
	h.releaseSpeech(1)
	if got := h.acquireSpeech(1, now.Add(time.Second)); got != "speech_rate_limited" {
		t.Fatalf("early request error = %q, want speech_rate_limited", got)
	}
	if got := h.acquireSpeech(1, now.Add(2*time.Second)); got != "" {
		t.Fatalf("request after interval error = %q", got)
	}
	h.markSpeechStart(1, now.Add(2*time.Second))
	h.releaseSpeech(1)
}

func TestSpeechProviderHonorsCancellationAndDoesNotFollowRedirect(t *testing.T) {
	var redirected atomic.Bool
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirected.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer second.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, second.URL, http.StatusTemporaryRedirect)
	}))
	defer first.Close()
	client := speechClient{endpoint: first.URL, model: "model", apiKey: "key"}
	_, status, err := client.transcribe(t.Context(), testWAV(320))
	if err == nil || status != http.StatusTemporaryRedirect || redirected.Load() {
		t.Fatalf("redirect result status=%d err=%v redirected=%v", status, err, redirected.Load())
	}

	started := make(chan struct{})
	var startedOnce sync.Once
	blocked := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		startedOnce.Do(func() { close(started) })
		<-r.Context().Done()
	}))
	defer blocked.Close()
	client.endpoint = blocked.URL
	client.client = speechHTTPClient(30 * time.Millisecond)
	if _, _, err := client.transcribe(t.Context(), testWAV(320)); err == nil {
		t.Fatal("provider request exceeded client timeout without error")
	}
	ctx, cancel := context.WithCancel(t.Context())
	client.client = speechHTTPClient(speechCallTimeout)
	result := make(chan error, 1)
	go func() {
		_, _, err := client.transcribe(ctx, testWAV(320))
		result <- err
	}()
	<-started
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("canceled provider request succeeded")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("provider request did not stop after cancellation")
	}
}
