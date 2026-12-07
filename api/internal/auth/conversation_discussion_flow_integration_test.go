//go:build integration

package auth

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
)

func TestSavedDiscussionReplayKeepsConsentPerTurnAndIsAccountScopedPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 1381, 1382)
	h.conversation = conversation.New(&conversationCaptureModel{})
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	h.catalogCachePut("discussion:show:saved discussion fixture", []catalogTitle{{ID: "13811", Type: "show", Title: "Saved Discussion Fixture"}}, false, time.Hour)

	threadID := uuid.NewString()
	threadPath := "/api/v1/conversation/threads/" + threadID
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1381], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create discussion thread = %d %s", created.Code, created.Body.String())
	}
	turnID := uuid.NewString()
	body := `{"turn_id":"` + turnID + `","text":"Discuss the show","spoilers_allowed":true,"discussion":{"type":"show","title":"Saved Discussion Fixture"}}`
	path := threadPath + "/turns"
	first := conversationThreadHTTP(h, http.MethodPost, path, tokens[1381], body)
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), "What would you like to discuss?") {
		t.Fatalf("spoiler opt-in turn = %d %s", first.Code, first.Body.String())
	}
	foreignReplay := conversationThreadHTTP(h, http.MethodPost, path, tokens[1382], body)
	if foreignReplay.Code != http.StatusNotFound {
		t.Fatalf("foreign discussion replay returned %d %s, want 404", foreignReplay.Code, foreignReplay.Body.String())
	}
	retaggedReplay := strings.Replace(body, `"spoilers_allowed":true`, `"spoilers_allowed":false`, 1)
	if conflict := conversationThreadHTTP(h, http.MethodPost, path, tokens[1381], retaggedReplay); conflict.Code != http.StatusConflict {
		t.Fatalf("same turn ID with changed consent returned %d %s, want 409", conflict.Code, conflict.Body.String())
	}
	replay := conversationThreadHTTP(h, http.MethodPost, path, tokens[1381], body)
	if replay.Code != http.StatusOK || !strings.Contains(replay.Body.String(), "What would you like to discuss?") {
		t.Fatalf("owner discussion replay changed scoped response = %d %s", replay.Code, replay.Body.String())
	}

	// Spoiler permission belongs to one turn. A fresh turn without it must use
	// the ordinary unknown-progress response and must not read the provider.
	before := fixture.counts(1381)
	noConsentBody := `{"turn_id":"` + uuid.NewString() + `","text":"Discuss the show","discussion":{"type":"show","title":"Saved Discussion Fixture"}}`
	noConsent := conversationThreadHTTP(h, http.MethodPost, path, tokens[1381], noConsentBody)
	if noConsent.Code != http.StatusOK || !strings.Contains(noConsent.Body.String(), "What have you reached so far?") || strings.Contains(noConsent.Body.String(), "What would you like to discuss?") {
		t.Fatalf("spoiler permission leaked to later turn: %d %s", noConsent.Code, noConsent.Body.String())
	}
	if after := fixture.counts(1381); !sameProviderEvidenceReads(before, after) {
		t.Fatalf("no-consent saved discussion read provider evidence: before=%v after=%v", before, after)
	}

	if deleted := conversationThreadHTTP(h, http.MethodDelete, threadPath, tokens[1381], ""); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete discussion thread = %d %s", deleted.Code, deleted.Body.String())
	}
	deletedReplay := conversationThreadHTTP(h, http.MethodPost, path, tokens[1381], body)
	if deletedReplay.Code != http.StatusNotFound {
		t.Fatalf("deleted discussion replay returned %d %s, want 404", deletedReplay.Code, deletedReplay.Body.String())
	}
}

func sameProviderEvidenceReads(before, after map[string]int) bool {
	// Authenticated requests always perform /users/settings token validation;
	// this check compares only the provider library/progress read endpoints.
	for key, count := range before {
		if key == "users/settings" {
			continue
		}
		if after[key] != count {
			return false
		}
	}
	for key, count := range after {
		if key == "users/settings" {
			continue
		}
		if before[key] != count {
			return false
		}
	}
	return true
}
