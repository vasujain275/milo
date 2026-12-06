//go:build integration

package auth

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
)

func TestConversationNextPickIsGroundedOwnerScopedAndReplayablePostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32)}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 1161, 1162, 1163)
	modelClient := &conversationCaptureModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{
		{ID: "116101", Type: "movie", Title: "Owned comedy", genres: genrePointer("Comedy")},
		{ID: "116102", Type: "movie", Title: "Other account comedy", genres: genrePointer("Comedy")},
		{ID: "116103", Type: "movie", Title: "Unmarked comedy", genres: genrePointer("Comedy")},
		{ID: "116104", Type: "movie", Title: "Drama", genres: genrePointer("Drama")},
	}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	for _, userID := range []int64{1161, 1162, 1163} {
		if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES($1,$2)`, userID, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES(1161,'movie',116101,'Owned comedy','completed'),(1162,'movie',116102,'Other account comedy','completed')`); err != nil {
		t.Fatal(err)
	}

	body := `{"text":"What next?","library_consent":true,"next_pick":{"genre":" comedy ","media_type":"movie"}}`
	first := conversationRequest(h, tokens[1161], body)
	var firstResult struct {
		conversation.Response
		NextPickState string `json:"next_pick_state"`
	}
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &firstResult) != nil || firstResult.NextPickState != "pick" || len(firstResult.Recommendations) != 1 {
		t.Fatalf("grounded next pick = %d %s", first.Code, first.Body.String())
	}
	card := firstResult.Recommendations[0]
	if card.ID != "116102" || card.Reason != "Matches the Comedy genre you asked for." || card.CandidateImpressionID == "" {
		t.Fatalf("next-pick card was not grounded and owner-scoped: %#v", card)
	}
	if len(modelClient.calls) != 0 {
		t.Fatalf("stateless typed next pick called model %d times", len(modelClient.calls))
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=TRUE WHERE simkl_user_id=1161`); err != nil {
		t.Fatal(err)
	}
	preferenceID := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source,confidence) VALUES($1,1161,1161,'all','genre','drama','like','confirmed_inference',0.9)`, preferenceID); err != nil {
		t.Fatal(err)
	}
	noMemoryOptIn := conversationRequest(h, tokens[1161], `{"text":"What next?","library_consent":true,"next_pick":{"media_type":"movie"}}`)
	var noMemoryResult struct {
		conversation.Response
		NextPickState string `json:"next_pick_state"`
	}
	if noMemoryOptIn.Code != http.StatusOK || json.Unmarshal(noMemoryOptIn.Body.Bytes(), &noMemoryResult) != nil || noMemoryResult.NextPickState != "uncertain" || len(noMemoryResult.Recommendations) != 0 {
		t.Fatalf("Taste Memory was used without explicit opt-in: %d %s", noMemoryOptIn.Code, noMemoryOptIn.Body.String())
	}
	withMemoryOptIn := conversationRequest(h, tokens[1161], `{"text":"What next?","library_consent":true,"next_pick":{"media_type":"movie","use_taste_profile":true}}`)
	var memoryResult struct {
		conversation.Response
		NextPickState string `json:"next_pick_state"`
	}
	if withMemoryOptIn.Code != http.StatusOK || json.Unmarshal(withMemoryOptIn.Body.Bytes(), &memoryResult) != nil || memoryResult.NextPickState != "pick" || len(memoryResult.Recommendations) != 1 || memoryResult.Recommendations[0].ID != "116104" || memoryResult.Recommendations[0].Reason != "Matches a saved Drama preference." || strings.Contains(withMemoryOptIn.Body.String(), preferenceID.String()) || strings.Contains(withMemoryOptIn.Body.String(), `"value"`) {
		t.Fatalf("opted-in positive Taste Memory was not safely used: %d %s", withMemoryOptIn.Code, withMemoryOptIn.Body.String())
	}

	feedbackCard, err := uuid.Parse(card.CandidateImpressionID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_recommendation_feedback(simkl_user_id,request_id,candidate_impression_id,media_type,simkl_item_id,action,scope,expires_at) VALUES(1161,$1,$2,'movie',116102,'not_for_me','solo',$3)`, uuid.New(), feedbackCard, now.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	refined := conversationRequest(h, tokens[1161], body)
	var refinedResult struct {
		conversation.Response
		NextPickState string `json:"next_pick_state"`
	}
	if refined.Code != http.StatusOK || json.Unmarshal(refined.Body.Bytes(), &refinedResult) != nil || refinedResult.NextPickState != "pick" || len(refinedResult.Recommendations) != 1 || refinedResult.Recommendations[0].ID != "116103" {
		t.Fatalf("not_for_me did not suppress the prior typed pick: %d %s", refined.Code, refined.Body.String())
	}

	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1161], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create next-pick thread = %d %s", created.Code, created.Body.String())
	}
	threadBody := `{"turn_id":"` + turnID + `","text":"What next?","library_consent":true,"next_pick":{"genre":"Comedy","media_type":"movie"}}`
	path := "/api/v1/conversation/threads/" + threadID + "/turns"
	saved := conversationThreadHTTP(h, http.MethodPost, path, tokens[1161], threadBody)
	replay := conversationThreadHTTP(h, http.MethodPost, path, tokens[1161], threadBody)
	var savedTurn, replayTurn savedConversationTurn
	if saved.Code != http.StatusOK || replay.Code != http.StatusOK || json.Unmarshal(saved.Body.Bytes(), &savedTurn) != nil || json.Unmarshal(replay.Body.Bytes(), &replayTurn) != nil || savedTurn.NextPickState != "pick" || replayTurn.NextPickState != "pick" || len(savedTurn.Recommendations) != 1 || savedTurn.Recommendations[0].CandidateImpressionID == "" || savedTurn.Recommendations[0].CandidateImpressionID != replayTurn.Recommendations[0].CandidateImpressionID {
		t.Fatalf("saved next-pick replay changed card impression: first=%d %s replay=%d %s", saved.Code, saved.Body.String(), replay.Code, replay.Body.String())
	}
	history := conversationThreadHTTP(h, http.MethodGet, "/api/v1/conversation/threads/"+threadID, tokens[1161], "")
	var detail conversationThreadDetail
	if history.Code != http.StatusOK || json.Unmarshal(history.Body.Bytes(), &detail) != nil || len(detail.Turns) != 1 || detail.Turns[0].NextPickState != "pick" {
		t.Fatalf("next-pick state was lost from reopened thread history: %d %s", history.Code, history.Body.String())
	}
	if len(modelClient.calls) != 0 {
		t.Fatalf("saved typed next pick called model %d times", len(modelClient.calls))
	}

	noConsent := conversationRequest(h, tokens[1162], strings.Replace(body, `"library_consent":true`, `"library_consent":false`, 1))
	var noConsentResult struct {
		conversation.Response
		NextPickState string `json:"next_pick_state"`
	}
	if noConsent.Code != http.StatusOK || json.Unmarshal(noConsent.Body.Bytes(), &noConsentResult) != nil || noConsentResult.NextPickState != "uncertain" || len(noConsentResult.Recommendations) != 0 {
		t.Fatalf("next pick read or recommended without library consent: %d %s", noConsent.Code, noConsent.Body.String())
	}
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	emptyCatalog := conversationRequest(h, tokens[1163], body)
	var emptyCatalogResult struct {
		conversation.Response
		NextPickState string `json:"next_pick_state"`
	}
	if emptyCatalog.Code != http.StatusOK || json.Unmarshal(emptyCatalog.Body.Bytes(), &emptyCatalogResult) != nil || emptyCatalogResult.NextPickState != "no_fit" || emptyCatalogResult.Reply != nextPickNoFitReply || len(emptyCatalogResult.Recommendations) != 0 {
		t.Fatalf("empty catalog did not return a no-fit next-pick state: %d %s", emptyCatalog.Code, emptyCatalog.Body.String())
	}
}
