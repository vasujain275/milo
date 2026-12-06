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

func TestConversationProposalCapabilityAndConsentRecheckedPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 1061)
	h.config.AIWorkflowsEnabled = true
	h.conversation = conversation.New(&proposalConversationClient{content: `{"reply":"I can add it.","recommendations":[]}`})
	h.conversationEnabled = true
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery.hasSnapshot = true
	h.discovery.fetchedAt = now
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	h.catalogCachePut("conversation:show:proposal consent security", []catalogTitle{{ID: "10611", Type: "show", Title: "Proposal Consent Security"}}, false, time.Hour)

	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1061], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	threadPath := "/api/v1/conversation/threads/" + threadID
	turnBody := `{"turn_id":"` + turnID + `","text":"Add show Proposal Consent Security to my watchlist","library_consent":true}`
	turn := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1061], turnBody)
	var result struct {
		Proposal *conversationProposalDTO `json:"proposal"`
	}
	if turn.Code != http.StatusOK || json.Unmarshal(turn.Body.Bytes(), &result) != nil || result.Proposal == nil {
		t.Fatalf("create action proposal = %d %s", turn.Code, turn.Body.String())
	}
	proposalPath := threadPath + "/proposals/" + result.Proposal.ID

	if _, err := db.Exec(`UPDATE public.simkl_conversation_turns SET request_json=jsonb_set(request_json,'{library_consent}','false'::jsonb) WHERE simkl_user_id=$1 AND thread_id=$2 AND turn_id=$3`, 1061, threadID, turnID); err != nil {
		t.Fatal(err)
	}
	noConsent := conversationThreadHTTP(h, http.MethodPost, proposalPath+"/confirm", tokens[1061], "{}")
	if noConsent.Code != http.StatusConflict || !strings.Contains(noConsent.Body.String(), "conversation_proposal_consent_required") {
		t.Fatalf("confirm without original library consent = %d %s", noConsent.Code, noConsent.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_conversation_turns SET request_json=jsonb_set(request_json,'{library_consent}','true'::jsonb) WHERE simkl_user_id=$1 AND thread_id=$2 AND turn_id=$3`, 1061, threadID, turnID); err != nil {
		t.Fatal(err)
	}

	h.config.AIWorkflowsEnabled = false
	get := conversationThreadHTTP(h, http.MethodGet, proposalPath, tokens[1061], "")
	if get.Code != http.StatusServiceUnavailable || !strings.Contains(get.Body.String(), "ai_workflows_disabled") || strings.Contains(get.Body.String(), "Proposal Consent Security") {
		t.Fatalf("disabled proposal read = %d %s", get.Code, get.Body.String())
	}
	confirm := conversationThreadHTTP(h, http.MethodPost, proposalPath+"/confirm", tokens[1061], "{}")
	if confirm.Code != http.StatusServiceUnavailable || !strings.Contains(confirm.Body.String(), "ai_workflows_disabled") {
		t.Fatalf("disabled pending confirm = %d %s", confirm.Code, confirm.Body.String())
	}
	cancel := conversationThreadHTTP(h, http.MethodPost, proposalPath+"/cancel", tokens[1061], "{}")
	if cancel.Code != http.StatusOK || !strings.Contains(cancel.Body.String(), `"state":"canceled"`) || strings.Contains(cancel.Body.String(), "Proposal Consent Security") || strings.Contains(cancel.Body.String(), `"target"`) {
		t.Fatalf("disabled cancellation receipt = %d %s", cancel.Code, cancel.Body.String())
	}
}
