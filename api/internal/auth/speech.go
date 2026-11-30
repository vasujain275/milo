package auth

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

const (
	maxSpeechAudioBytes = 480044
	maxSpeechPCMBytes   = maxSpeechAudioBytes - 44
	maxSpeechTextBytes  = 512
	speechCallTimeout   = 20 * time.Second
	speechMinInterval   = 2 * time.Second
	maxSpeechAccounts   = 4096
)

type speechClient struct {
	mode     string
	endpoint string
	model    string
	apiKey   string
	client   *http.Client
}

type speechAccountLimit struct {
	inFlight  bool
	lastStart time.Time
	lastSeen  time.Time
}

func newSpeechClient(config Config) speechClient {
	mode := strings.TrimSpace(config.SpeechProvider)
	if mode == "" {
		mode = "disabled"
	}
	c := speechClient{mode: mode, apiKey: config.SpeechAPIKey}
	switch mode {
	case "openai":
		c.endpoint, c.model = "https://api.openai.com/v1/audio/transcriptions", "gpt-transcribe"
	case "groq":
		c.endpoint, c.model = "https://api.groq.com/openai/v1/audio/transcriptions", "whisper-large-v3-turbo"
	case "custom":
		c.endpoint, c.model = strings.TrimSpace(config.SpeechEndpoint), strings.TrimSpace(config.SpeechModel)
	}
	c.client = speechHTTPClient(speechCallTimeout)
	return c
}

func speechHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func (h *Handler) Transcribe(w http.ResponseWriter, r *http.Request) {
	accountTx, accountID, _, _, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	if err := accountTx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable")
		return
	}
	if h.speech.mode == "disabled" {
		writeError(w, http.StatusServiceUnavailable, "speech_disabled")
		return
	}
	if code := h.acquireSpeech(accountID, h.now()); code != "" {
		status := http.StatusTooManyRequests
		if code == "speech_busy" {
			status = http.StatusConflict
		}
		writeError(w, status, code)
		return
	}
	defer h.releaseSpeech(accountID)

	if contentType, _, parseErr := mime.ParseMediaType(r.Header.Get("Content-Type")); parseErr != nil || contentType != "audio/wav" {
		writeError(w, http.StatusUnsupportedMediaType, "invalid_audio")
		return
	}
	if r.ContentLength > maxSpeechAudioBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "audio_too_large")
		return
	}
	audio, err := io.ReadAll(io.LimitReader(r.Body, maxSpeechAudioBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_audio")
		return
	}
	if len(audio) > maxSpeechAudioBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "audio_too_large")
		return
	}
	if !validSpeechWAV(audio) {
		writeError(w, http.StatusBadRequest, "invalid_audio")
		return
	}
	h.markSpeechStart(accountID, h.now())
	ctx, cancel := context.WithTimeout(r.Context(), speechCallTimeout)
	defer cancel()
	transcript, status, err := h.speech.transcribe(ctx, audio)
	if err != nil {
		if status == http.StatusTooManyRequests {
			writeError(w, http.StatusTooManyRequests, "speech_rate_limited")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "speech_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": transcript})
}

func validSpeechWAV(data []byte) bool {
	if len(data) < 44 || len(data) > maxSpeechAudioBytes || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" || string(data[12:16]) != "fmt " || string(data[36:40]) != "data" {
		return false
	}
	if binary.LittleEndian.Uint32(data[4:8]) != uint32(len(data)-8) || binary.LittleEndian.Uint32(data[16:20]) != 16 ||
		binary.LittleEndian.Uint16(data[20:22]) != 1 || binary.LittleEndian.Uint16(data[22:24]) != 1 ||
		binary.LittleEndian.Uint32(data[24:28]) != 16000 || binary.LittleEndian.Uint32(data[28:32]) != 32000 ||
		binary.LittleEndian.Uint16(data[32:34]) != 2 || binary.LittleEndian.Uint16(data[34:36]) != 16 {
		return false
	}
	pcmBytes := int(binary.LittleEndian.Uint32(data[40:44]))
	return pcmBytes > 0 && pcmBytes <= maxSpeechPCMBytes && pcmBytes%2 == 0 && pcmBytes == len(data)-44
}

func (c speechClient) transcribe(ctx context.Context, audio []byte) (string, int, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	file, err := mw.CreateFormFile("file", "command.wav")
	if err != nil {
		return "", 0, err
	}
	if _, err := file.Write(audio); err != nil {
		return "", 0, err
	}
	for key, value := range map[string]string{"model": c.model, "response_format": "json"} {
		if err := mw.WriteField(key, value); err != nil {
			return "", 0, err
		}
	}
	if err := mw.Close(); err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, &body)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	client := c.client
	if client == nil {
		client = speechHTTPClient(speechCallTimeout)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", resp.StatusCode, errors.New("speech provider returned an unsuccessful status")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (64<<10)+1))
	if err != nil || len(data) > 64<<10 {
		return "", resp.StatusCode, errors.New("speech provider response is invalid")
	}
	var decoded struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return "", resp.StatusCode, errors.New("speech provider response is invalid")
	}
	text := strings.TrimSpace(decoded.Text)
	if text == "" || len(text) > maxSpeechTextBytes {
		return "", resp.StatusCode, errors.New("speech provider transcript is invalid")
	}
	return text, resp.StatusCode, nil
}

func (h *Handler) acquireSpeech(accountID int64, now time.Time) string {
	h.speechMu.Lock()
	defer h.speechMu.Unlock()
	for id, state := range h.speechByAccount {
		if !state.inFlight && now.Sub(state.lastSeen) > 5*time.Minute {
			delete(h.speechByAccount, id)
		}
	}
	state := h.speechByAccount[accountID]
	if state == nil {
		if len(h.speechByAccount) >= maxSpeechAccounts {
			return "speech_busy"
		}
		state = &speechAccountLimit{}
		h.speechByAccount[accountID] = state
	}
	state.lastSeen = now
	if state.inFlight {
		return "speech_busy"
	}
	if !state.lastStart.IsZero() && now.Sub(state.lastStart) < speechMinInterval {
		return "speech_rate_limited"
	}
	state.inFlight = true
	return ""
}

func (h *Handler) markSpeechStart(accountID int64, now time.Time) {
	h.speechMu.Lock()
	if state := h.speechByAccount[accountID]; state != nil {
		state.lastStart = now
		state.lastSeen = now
	}
	h.speechMu.Unlock()
}

func (h *Handler) releaseSpeech(accountID int64) {
	h.speechMu.Lock()
	if state := h.speechByAccount[accountID]; state != nil {
		state.inFlight = false
		state.lastSeen = h.now()
	}
	h.speechMu.Unlock()
}
