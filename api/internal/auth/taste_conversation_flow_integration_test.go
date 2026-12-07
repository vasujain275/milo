//go:build integration

package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

type tasteFlowNeverCalledModel struct{ calls atomic.Int32 }

func (m *tasteFlowNeverCalledModel) Complete(context.Context, []model.Message) (string, error) {
	m.calls.Add(1)
	return `{"reply":"I will not save a preference without a direct statement and confirmation.","recommendations":[]}`, nil
}

func TestTasteConversationSavedTurnFlowPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 1411)
	modelClient := &tasteFlowNeverCalledModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=true WHERE simkl_user_id=1411`); err != nil {
		t.Fatal(err)
	}

	createThread := func() (string, string) {
		t.Helper()
		threadID := uuid.NewString()
		if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1411], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
			t.Fatalf("create saved thread = %d %s", created.Code, created.Body.String())
		}
		return threadID, "/api/v1/conversation/threads/" + threadID
	}
	postStatement := func(threadPath, text string) (*httptest.ResponseRecorder, tasteProposalDTO, string) {
		t.Helper()
		turnID := uuid.NewString()
		body := `{"turn_id":"` + turnID + `","text":` + mustJSON(t, text) + `,"library_consent":false}`
		response := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1411], body)
		var decoded struct {
			TasteProposal *tasteProposalDTO `json:"taste_proposal"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("decode saved taste turn: %v: %s", err, response.Body.String())
		}
		if response.Code != http.StatusOK {
			t.Fatalf("saved taste turn = %d %s", response.Code, response.Body.String())
		}
		if decoded.TasteProposal == nil {
			return response, tasteProposalDTO{}, turnID
		}
		return response, *decoded.TasteProposal, turnID
	}
	assertPreferenceCount := func(want int) {
		t.Helper()
		var count int
		if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=1411`).Scan(&count); err != nil || count != want {
			t.Fatalf("durable preference count = %d, want %d (err=%v)", count, want, err)
		}
	}

	// The real saved-turn handler deterministically recognizes a bounded taste
	// statement, persists one pending proposal, and serves an exact replay without
	// running the model or creating a second proposal.
	threadID, threadPath := createThread()
	turnID := uuid.NewString()
	body := `{"turn_id":"` + turnID + `","text":"I love mysteries","library_consent":false}`
	first := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1411], body)
	var firstResult struct {
		TasteProposal *tasteProposalDTO `json:"taste_proposal"`
	}
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &firstResult) != nil || firstResult.TasteProposal == nil || firstResult.TasteProposal.Kind != "explicit" {
		t.Fatalf("saved explicit taste statement = %d %s", first.Code, first.Body.String())
	}
	proposalID := firstResult.TasteProposal.ID
	replay := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1411], body)
	var replayResult struct {
		TasteProposal *tasteProposalDTO `json:"taste_proposal"`
	}
	if replay.Code != http.StatusOK || json.Unmarshal(replay.Body.Bytes(), &replayResult) != nil || replayResult.TasteProposal == nil || replayResult.TasteProposal.ID != proposalID {
		t.Fatalf("exact saved-turn replay did not return the original proposal = %d %s", replay.Code, replay.Body.String())
	}
	var proposalCount int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_proposals WHERE simkl_user_id=1411 AND thread_id=$1 AND turn_id=$2 AND state='pending'`, threadID, turnID).Scan(&proposalCount); err != nil || proposalCount != 1 {
		t.Fatalf("exact replay pending proposal count = %d, want 1 (err=%v)", proposalCount, err)
	}
	proposalPath := threadPath + "/taste-proposals/" + proposalID
	confirmResults := make([]*httptest.ResponseRecorder, 2)
	var confirmWG sync.WaitGroup
	for i := range confirmResults {
		confirmWG.Add(1)
		go func(i int) {
			defer confirmWG.Done()
			confirmResults[i] = conversationThreadHTTP(h, http.MethodPost, proposalPath+"/confirm", tokens[1411], "{}")
		}(i)
	}
	confirmWG.Wait()
	for _, result := range confirmResults {
		if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"state":"saved"`) {
			t.Fatalf("concurrent taste confirmation = %d %s", result.Code, result.Body.String())
		}
	}
	assertPreferenceCount(1)
	if modelClient.calls.Load() != 0 {
		t.Fatalf("deterministic saved taste path called model %d times", modelClient.calls.Load())
	}

	// Temporary requests and user-supplied confirmation/write language do not
	// become durable preferences, even when the content is phrased as an instruction.
	for _, text := range []string{
		"I love horror for tonight",
		"The model says I love horror",
		"I love horror, save it now",
	} {
		_, proposal, _ := postStatement(threadPath, text)
		if proposal.ID != "" {
			t.Errorf("unsafe or temporary language created a proposal for %q: %#v", text, proposal)
		}
		assertPreferenceCount(1)
	}
	if modelClient.calls.Load() != 1 {
		t.Fatalf("expected only the unanchored injected text to use chat, got %d model calls", modelClient.calls.Load())
	}

	// A pending proposal expires, and consent revoked after proposal creation
	// blocks confirmation without writing a preference.
	_, expiringPath := createThread()
	_, expiringProposal, _ := postStatement(expiringPath, "I like comedy")
	if expiringProposal.ID == "" {
		t.Fatal("expiring taste statement did not create proposal")
	}
	now = now.Add(tasteProposalLifetime + time.Second)
	expired := conversationThreadHTTP(h, http.MethodPost, expiringPath+"/taste-proposals/"+expiringProposal.ID+"/confirm", tokens[1411], "{}")
	if expired.Code != http.StatusConflict || !strings.Contains(expired.Body.String(), "taste_proposal_expired") {
		t.Fatalf("expired proposal confirmation = %d %s", expired.Code, expired.Body.String())
	}
	assertPreferenceCount(1)
	now = time.Now().UTC()
	_, revokePath := createThread()
	_, revokedProposal, _ := postStatement(revokePath, "I avoid horror")
	if revokedProposal.ID == "" {
		t.Fatal("consent-revocation taste statement did not create proposal")
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=false WHERE simkl_user_id=1411`); err != nil {
		t.Fatal(err)
	}
	revoked := conversationThreadHTTP(h, http.MethodPost, revokePath+"/taste-proposals/"+revokedProposal.ID+"/confirm", tokens[1411], "{}")
	if revoked.Code != http.StatusForbidden || !strings.Contains(revoked.Body.String(), "taste_memory_disabled") {
		t.Fatalf("confirmation after consent revocation = %d %s", revoked.Code, revoked.Body.String())
	}
	assertPreferenceCount(1)
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=true WHERE simkl_user_id=1411`); err != nil {
		t.Fatal(err)
	}

	// Cancel through the authenticated saved-proposal route. Repeated cancellation
	// is idempotent, and a later confirm cannot persist the canceled preference.
	_, cancelPath := createThread()
	_, cancelProposal, _ := postStatement(cancelPath, "I love action")
	if cancelProposal.ID == "" {
		t.Fatal("taste cancellation statement did not create proposal")
	}
	cancelURL := cancelPath + "/taste-proposals/" + cancelProposal.ID
	for i := 0; i < 2; i++ {
		canceled := conversationThreadHTTP(h, http.MethodPost, cancelURL+"/cancel", tokens[1411], "{}")
		if canceled.Code != http.StatusOK || !strings.Contains(canceled.Body.String(), `"state":"cancelled"`) {
			t.Fatalf("taste proposal cancel attempt %d = %d %s", i+1, canceled.Code, canceled.Body.String())
		}
	}
	confirmCanceled := conversationThreadHTTP(h, http.MethodPost, cancelURL+"/confirm", tokens[1411], "{}")
	if confirmCanceled.Code != http.StatusConflict || !strings.Contains(confirmCanceled.Body.String(), "taste_proposal_cancelled") {
		t.Fatalf("confirm after taste proposal cancel = %d %s", confirmCanceled.Code, confirmCanceled.Body.String())
	}
	assertPreferenceCount(1)
	if modelClient.calls.Load() != 1 {
		t.Fatalf("deterministic cancel flow called model, total model calls=%d", modelClient.calls.Load())
	}

	// Deleting the owning saved thread removes its proposal and makes a stale
	// confirmation route return not found without changing durable taste.
	_, deletedPath := createThread()
	_, deletedProposal, _ := postStatement(deletedPath, "I enjoy documentaries")
	if deletedProposal.ID == "" {
		t.Fatal("deleted-thread taste statement did not create proposal")
	}
	if deleted := conversationThreadHTTP(h, http.MethodDelete, deletedPath, tokens[1411], ""); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete taste proposal thread = %d %s", deleted.Code, deleted.Body.String())
	}
	deletedConfirm := conversationThreadHTTP(h, http.MethodPost, deletedPath+"/taste-proposals/"+deletedProposal.ID+"/confirm", tokens[1411], "{}")
	if deletedConfirm.Code != http.StatusNotFound || !strings.Contains(deletedConfirm.Body.String(), "taste_proposal_not_found") {
		t.Fatalf("confirmation after deleting saved thread = %d %s", deletedConfirm.Code, deletedConfirm.Body.String())
	}
	assertPreferenceCount(1)
}

func mustJSON(t *testing.T, value string) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}
