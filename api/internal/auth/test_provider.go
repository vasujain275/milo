//go:build integration

package auth

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

// NewHandlerForTest is available only in integration-tag builds so fixture URLs
// cannot be selected by a production binary.
func NewHandlerForTest(db *sql.DB, config Config, origin, browserOrigin, caFile string) (*Handler, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("test provider origin must be a bare HTTPS origin")
	}
	browser, err := url.Parse(browserOrigin)
	if err != nil || browser.Scheme != "https" || browser.Host == "" || browser.Path != "" || browser.RawQuery != "" || browser.Fragment != "" {
		return nil, errors.New("test browser origin must be a bare HTTPS origin")
	}
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, errors.New("read test provider CA")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("test provider CA is invalid")
	}
	h, err := NewHandler(db, config)
	if err != nil {
		return nil, err
	}
	h.provider.endpoints = providerEndpoints{
		authorize: browserOrigin + "/oauth/authorize",
		token:     origin + "/oauth/token",
		settings:  origin + "/users/settings",
		revoke:    origin + "/oauth/revoke",
	}
	h.provider.apiBase = origin
	h.provider.client = &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}},
	}
	return h, nil
}

// ConfigureDiscoveryForTest changes only the discovery origin in integration builds.
func ConfigureDiscoveryForTest(h *Handler, origin string) error {
	if h == nil {
		return errors.New("test discovery handler is required")
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("test discovery origin must be a bare HTTPS origin")
	}
	if h.provider.client == nil {
		return errors.New("test provider TLS client is required")
	}
	h.discovery.feedURL = origin + "/discover/trending/today_100.json"
	h.discovery.client = h.provider.client
	return nil
}

type conversationFixtureClient struct{}

func (conversationFixtureClient) Complete(ctx context.Context, messages []model.Message) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(messages) == 0 || messages[len(messages)-1].Role != "user" {
		return "", model.ErrInvalidResponse
	}
	return `{"reply":"Here is a grounded fixture response.","recommendations":[{"key":"c1","reason":"This title matches the fixture request."}]}`, nil
}

// ConfigureConversationFixtureForTest installs a deterministic in-process model
// only in integration builds. It never contacts an external model provider.
func ConfigureConversationFixtureForTest(h *Handler) error {
	if h == nil {
		return errors.New("test conversation handler is required")
	}
	h.conversation = conversation.New(conversationFixtureClient{})
	h.conversationEnabled = true
	return nil
}

// ConfigureSpeechFixtureForTest replaces the provider only in integration-tag
// builds. Its local server returns scripted synthetic responses and records no
// audio or transcript data.
func ConfigureSpeechFixtureForTest(h *Handler, transcripts []string, failureStatus int) (func(), error) {
	if h == nil || len(transcripts) == 0 || (failureStatus != 0 && (failureStatus < 400 || failureStatus > 599)) {
		return nil, errors.New("invalid speech fixture configuration")
	}
	var calls atomic.Uint64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/audio/transcriptions" || r.Header.Get("Authorization") != "Bearer synthetic-speech-fixture-key" {
			http.Error(w, "fixture request rejected", http.StatusBadRequest)
			return
		}
		if err := r.ParseMultipartForm(maxSpeechAudioBytes + (64 << 10)); err != nil {
			http.Error(w, "fixture request rejected", http.StatusBadRequest)
			return
		}
		defer r.MultipartForm.RemoveAll()
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "fixture request rejected", http.StatusBadRequest)
			return
		}
		_, copyErr := io.Copy(io.Discard, file)
		_ = file.Close()
		if copyErr != nil || r.FormValue("model") == "" || r.FormValue("response_format") != "json" {
			http.Error(w, "fixture request rejected", http.StatusBadRequest)
			return
		}
		call := calls.Add(1)
		if failureStatus != 0 {
			http.Error(w, "synthetic provider failure", failureStatus)
			return
		}
		index := int(call) - 1
		if index >= len(transcripts) {
			index = len(transcripts) - 1
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"text": transcripts[index]})
	}))
	h.speech = speechClient{
		mode: "custom", endpoint: server.URL + "/v1/audio/transcriptions", model: "synthetic-transcription",
		apiKey: "synthetic-speech-fixture-key", client: speechHTTPClient(20 * time.Second),
	}
	return server.Close, nil
}

// ParseSpeechFixtureTranscriptsForTest reads a test-only pipe-delimited script.
func ParseSpeechFixtureTranscriptsForTest(value string) ([]string, error) {
	parts := strings.Split(value, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" || len(parts[i]) > maxSpeechTextBytes {
			return nil, fmt.Errorf("invalid scripted speech transcript")
		}
	}
	return parts, nil
}
