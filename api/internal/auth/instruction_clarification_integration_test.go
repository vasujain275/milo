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

func TestSavedThreadClarificationAndExplicitFollowupPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), AIWorkflowsEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 1203)
	modelClient := &conversationCaptureModel{content: `{"reply":"unexpected model result","recommendations":[]}`}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	genres := []string{"Comedy"}
	h.discovery = newDiscoveryState()
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "120301", Type: "movie", Title: "Verified comedy", genres: &genres}}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES(1203,$1)`, now); err != nil {
		t.Fatal(err)
	}
	threadID := uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1203], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	path := "/api/v1/conversation/threads/" + threadID + "/turns"
	firstTurnID := uuid.NewString()
	firstBody := `{"turn_id":"` + firstTurnID + `","text":"What should I watch next and add it to my watchlist?","library_consent":true,"context_consent":true}`
	first := conversationThreadHTTP(h, http.MethodPost, path, tokens[1203], firstBody)
	var clarification savedConversationTurn
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &clarification) != nil || clarification.State != "completed" || clarification.Reply != "Which one should I handle first?" || clarification.Proposal != nil || len(clarification.Recommendations) != 0 {
		t.Fatalf("saved clarification = %d %s", first.Code, first.Body.String())
	}
	if len(modelClient.calls) != 0 {
		t.Fatalf("unsafe saved-thread compound called model %d times", len(modelClient.calls))
	}

	secondTurnID := uuid.NewString()
	secondBody := `{"turn_id":"` + secondTurnID + `","text":"What should I watch next?","library_consent":true,"context_consent":true,"next_pick":{"genre":"Comedy","media_type":"movie"}}`
	second := conversationThreadHTTP(h, http.MethodPost, path, tokens[1203], secondBody)
	var followup savedConversationTurn
	if second.Code != http.StatusOK || json.Unmarshal(second.Body.Bytes(), &followup) != nil || followup.NextPickState != "pick" || len(followup.Recommendations) != 1 || followup.Recommendations[0].ID != "120301" {
		t.Fatalf("explicit saved-thread follow-up = %d %s", second.Code, second.Body.String())
	}
	if len(modelClient.calls) != 0 {
		t.Fatalf("typed follow-up called model %d times", len(modelClient.calls))
	}
}
