//go:build integration

package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

// correctionSelector deterministically follows the explicit taste fact supplied
// to the real Tonight selector graph, while returning only candidate evidence.
type correctionSelector struct{}

func (correctionSelector) Complete(_ context.Context, messages []model.Message) (string, error) {
	if len(messages) != 2 {
		return "", fmt.Errorf("got %d model messages, want 2", len(messages))
	}
	var prompt tonightAIPromptInput
	if err := json.Unmarshal([]byte(messages[1].Content), &prompt); err != nil {
		return "", err
	}
	for _, preference := range prompt.Taste {
		if preference.Kind != "genre_like" {
			continue
		}
		for _, candidate := range prompt.Candidates {
			for _, fact := range candidate.Facts {
				if fact.Kind == preference.Kind && fact.Value == preference.Value {
					return fmt.Sprintf(`{"candidate_key":%q,"evidence_ids":[%q]}`, candidate.Key, fact.ID), nil
				}
			}
		}
	}
	return "", fmt.Errorf("no candidate matched the prompt's explicit taste evidence")
}

func TestTonightAICorrectionChangesGroundedPickAndStaysAccountScopedPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), TonightAIEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 2271, 2272)
	h.conversation = conversation.New(correctionSelector{})
	h.conversationEnabled = true
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{
		{ID: "227110", Type: "movie", Title: "Mystery pick", genres: genrePointer("Mystery")},
		{ID: "227111", Type: "movie", Title: "Comedy pick", genres: genrePointer("Comedy")},
	}}}
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	for _, userID := range []int64{2271, 2272} {
		if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES($1,$2)`, userID, now); err != nil {
			t.Fatal(err)
		}
		if response := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-memory", tokens[userID], map[string]bool{"enabled": true}); response.Code != http.StatusOK {
			t.Fatalf("enable Taste Memory for %d = %d %s", userID, response.Code, response.Body.String())
		}
	}
	create := tastePreferenceRequest{Scope: "all", Key: "genre", Value: "mystery", Polarity: "like", Source: "user_explicit"}
	created := sendTastePreferenceRequest(t, h, http.MethodPost, "/api/v1/taste-preferences", tokens[2271], create)
	var ownerPreference tastePreference
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &ownerPreference) != nil {
		t.Fatalf("create owner preference = %d %s", created.Code, created.Body.String())
	}
	otherCreated := sendTastePreferenceRequest(t, h, http.MethodPost, "/api/v1/taste-preferences", tokens[2272], create)
	var otherPreference tastePreference
	if otherCreated.Code != http.StatusCreated || json.Unmarshal(otherCreated.Body.Bytes(), &otherPreference) != nil {
		t.Fatalf("create other account preference = %d %s", otherCreated.Code, otherCreated.Body.String())
	}

	request := func(userID int64) tonightResponse {
		t.Helper()
		body := `{"request_id":"` + uuid.NewString() + `","mode":"ai","use_taste_profile":true}`
		response := sendTonightRequest(h, tokens[userID], body)
		var result tonightResponse
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Status != "success" || result.Source != "ai" || len(result.Items) != 1 {
			t.Fatalf("AI pick for %d = %d %s", userID, response.Code, response.Body.String())
		}
		return result
	}
	assertPick := func(userID int64, wantID, wantTitle string) {
		t.Helper()
		result := request(userID)
		if result.Items[0].ID != wantID || result.Items[0].Title != wantTitle || result.Items[0].SourceClass != "discovery" {
			t.Fatalf("grounded pick for %d = %#v, want %s (%s)", userID, result.Items[0], wantTitle, wantID)
		}
	}
	assertPick(2271, "227110", "Mystery pick")
	assertPick(2272, "227110", "Mystery pick")

	var beforeCount int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id IN (2271,2272)`).Scan(&beforeCount); err != nil || beforeCount != 2 {
		t.Fatalf("recommendations unexpectedly wrote taste memory: count=%d err=%v", beforeCount, err)
	}
	correction := tastePreferenceRequest{Scope: "all", Key: "genre", Value: "comedy", Polarity: "like", Source: "user_correction"}
	corrected := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-preferences/"+ownerPreference.ID, tokens[2271], correction)
	var savedCorrection tastePreference
	if corrected.Code != http.StatusOK || json.Unmarshal(corrected.Body.Bytes(), &savedCorrection) != nil || savedCorrection.ID != ownerPreference.ID || savedCorrection.Value != "comedy" || savedCorrection.Source != "user_correction" || savedCorrection.Confidence != nil {
		t.Fatalf("explicit correction = %d %#v %s", corrected.Code, savedCorrection, corrected.Body.String())
	}
	assertPick(2271, "227111", "Comedy pick")
	assertPick(2272, "227110", "Mystery pick")

	var ownerValue, ownerSource, otherValue, otherSource string
	var finalCount int
	if err := db.QueryRow(`SELECT value,source FROM public.simkl_taste_preferences WHERE id=$1 AND simkl_user_id=2271`, ownerPreference.ID).Scan(&ownerValue, &ownerSource); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT value,source FROM public.simkl_taste_preferences WHERE id=$1 AND simkl_user_id=2272`, otherPreference.ID).Scan(&otherValue, &otherSource); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id IN (2271,2272)`).Scan(&finalCount); err != nil {
		t.Fatal(err)
	}
	if ownerValue != "comedy" || ownerSource != "user_correction" || otherValue != "mystery" || otherSource != "user_explicit" || finalCount != 2 {
		t.Fatalf("correction mutated unexpected durable evidence: owner=%s/%s other=%s/%s count=%d", ownerValue, ownerSource, otherValue, otherSource, finalCount)
	}
}
