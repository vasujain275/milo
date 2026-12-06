//go:build integration

package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTranscribePostgresAuthAndAccountLimit(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 901)
	closeFixture, err := ConfigureSpeechFixtureForTest(h, []string{"Mark this episode watched", "yes"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFixture()
	instance := httptest.NewRecorder()
	h.Instance(instance, httptest.NewRequest(http.MethodGet, "/api/v1/instance", nil))
	if instance.Code != http.StatusOK || !strings.Contains(instance.Body.String(), `"speech":"custom"`) || !strings.Contains(instance.Body.String(), `"tonight_ai":"disabled"`) {
		t.Fatalf("instance speech metadata = %d %s", instance.Code, instance.Body.String())
	}

	unauthorized := transcribeRequest(h, "", testWAV(320))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status=%d body=%s", unauthorized.Code, unauthorized.Body.String())
	}
	tooLarge := transcribeRequest(h, tokens[901], testWAV(maxSpeechPCMBytes+2))
	if tooLarge.Code != http.StatusRequestEntityTooLarge || !strings.Contains(tooLarge.Body.String(), "audio_too_large") {
		t.Fatalf("oversize audio status=%d body=%s", tooLarge.Code, tooLarge.Body.String())
	}
	invalid := testWAV(320)
	invalid[20] = 3
	if response := transcribeRequest(h, tokens[901], invalid); response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "invalid_audio") {
		t.Fatalf("invalid audio status=%d body=%s", response.Code, response.Body.String())
	}
	first := transcribeRequest(h, tokens[901], testWAV(320))
	var firstBody map[string]string
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &firstBody) != nil || firstBody["text"] != "Mark this episode watched" {
		t.Fatalf("first transcript = %d %s", first.Code, first.Body.String())
	}
	limited := transcribeRequest(h, tokens[901], testWAV(320))
	if limited.Code != http.StatusTooManyRequests || !strings.Contains(limited.Body.String(), "speech_rate_limited") {
		t.Fatalf("per-account rate limit = %d %s", limited.Code, limited.Body.String())
	}
	h.now = func() time.Time { return time.Now().Add(3 * time.Second) }
	second := transcribeRequest(h, tokens[901], testWAV(320))
	var secondBody map[string]string
	if second.Code != http.StatusOK || json.Unmarshal(second.Body.Bytes(), &secondBody) != nil || secondBody["text"] != "yes" {
		t.Fatalf("second transcript = %d %s", second.Code, second.Body.String())
	}
}

func transcribeRequest(h *Handler, token string, wav []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/commands/transcribe", strings.NewReader(string(wav)))
	req.Header.Set("Content-Type", "audio/wav")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	h.Transcribe(response, req)
	return response
}

func TestTranscribeProviderFailureMappingPostgres(t *testing.T) {
	if testing.Short() || os.Getenv("MILO_TEST_DATABASE_URL") == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	for _, tt := range []struct {
		providerStatus int
		responseStatus int
		code           string
	}{
		{http.StatusTooManyRequests, http.StatusTooManyRequests, "speech_rate_limited"},
		{http.StatusBadGateway, http.StatusServiceUnavailable, "speech_unavailable"},
	} {
		t.Run(http.StatusText(tt.providerStatus), func(t *testing.T) {
			db := flowDatabase(t)
			fixture := newLibraryFixture(t)
			h, tokens := libraryTestHandler(t, db, fixture, 902)
			closeFixture, err := ConfigureSpeechFixtureForTest(h, []string{"unused"}, tt.providerStatus)
			if err != nil {
				t.Fatal(err)
			}
			defer closeFixture()
			response := transcribeRequest(h, tokens[902], testWAV(320))
			if response.Code != tt.responseStatus || !strings.Contains(response.Body.String(), tt.code) {
				t.Fatalf("provider status %d mapping = %d %s", tt.providerStatus, response.Code, response.Body.String())
			}
		})
	}
}
