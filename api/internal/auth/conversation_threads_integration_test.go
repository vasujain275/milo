//go:build integration

package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

func TestConversationThreadsPostgresScopeReplayCancelAndDelete(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 951, 952)
	modelClient := &blockingConversationClient{started: make(chan struct{}, 1)}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery.hasSnapshot = true
	h.discovery.fetchedAt = now
	h.discovery.sections = []discoverySection{
		{Type: "movie", Items: []discoveryItem{}},
		{Type: "show", Items: []discoveryItem{}},
		{Type: "anime", Items: []discoveryItem{}},
	}

	threadID := uuid.NewString()
	created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[951], `{"thread_id":"`+threadID+`"}`)
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), threadID) {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	if duplicate := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[951], `{"thread_id":"`+threadID+`"}`); duplicate.Code != http.StatusOK {
		t.Fatalf("idempotent create = %d %s", duplicate.Code, duplicate.Body.String())
	}
	path := "/api/v1/conversation/threads/" + threadID
	if foreign := conversationThreadHTTP(h, http.MethodGet, path, tokens[952], ""); foreign.Code != http.StatusNotFound {
		t.Fatalf("thread crossed accounts: %d %s", foreign.Code, foreign.Body.String())
	}
	badJSON := conversationThreadHTTP(h, http.MethodPost, path+"/turns", tokens[951], `{`)
	if badJSON.Code != http.StatusBadRequest || !strings.Contains(badJSON.Body.String(), "invalid_conversation_request") {
		t.Fatalf("malformed turn body = %d %s", badJSON.Code, badJSON.Body.String())
	}
	oversized := `{"turn_id":"` + uuid.NewString() + `","text":"` + strings.Repeat("x", conversationRequestLimit) + `","context_consent":false,"library_consent":false}`
	tooLarge := conversationThreadHTTP(h, http.MethodPost, path+"/turns", tokens[951], oversized)
	if tooLarge.Code != http.StatusBadRequest || !strings.Contains(tooLarge.Body.String(), "invalid_conversation_request") {
		t.Fatalf("oversized turn body = %d %s", tooLarge.Code, tooLarge.Body.String())
	}
	turnID := uuid.NewString()
	body := `{"turn_id":"` + turnID + `","text":"Suggest a science fiction show","context_consent":false,"library_consent":false}`
	turnResult := make(chan *httptest.ResponseRecorder, 1)
	go func() { turnResult <- conversationThreadHTTP(h, http.MethodPost, path+"/turns", tokens[951], body) }()
	select {
	case <-modelClient.started:
	case <-time.After(3 * time.Second):
		select {
		case response := <-turnResult:
			t.Fatalf("conversation model did not start: request returned %d %s", response.Code, response.Body.String())
		default:
			t.Fatal("conversation model did not start and request is still blocked")
		}
	}
	canceled := conversationThreadHTTP(h, http.MethodPost, path+"/turns/"+turnID+"/cancel", tokens[951], "{}")
	if canceled.Code != http.StatusOK || !strings.Contains(canceled.Body.String(), `"state":"canceled"`) {
		t.Fatalf("cancel pending turn = %d %s", canceled.Code, canceled.Body.String())
	}
	select {
	case result := <-turnResult:
		if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"state":"canceled"`) {
			t.Fatalf("canceled model result = %d %s", result.Code, result.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled model request did not stop")
	}
	replay := conversationThreadHTTP(h, http.MethodPost, path+"/turns", tokens[951], body)
	if replay.Code != http.StatusOK || !strings.Contains(replay.Body.String(), `"state":"canceled"`) {
		t.Fatalf("turn replay = %d %s", replay.Code, replay.Body.String())
	}
	if modelClient.calls != 1 {
		t.Fatalf("replayed canceled turn called model %d times", modelClient.calls)
	}
	if removed := conversationThreadHTTP(h, http.MethodDelete, path, tokens[951], ""); removed.Code != http.StatusNoContent {
		t.Fatalf("delete thread = %d %s", removed.Code, removed.Body.String())
	}
	if missing := conversationThreadHTTP(h, http.MethodGet, path, tokens[951], ""); missing.Code != http.StatusNotFound {
		t.Fatalf("deleted thread still visible: %d %s", missing.Code, missing.Body.String())
	}
	otherList := conversationThreadHTTP(h, http.MethodGet, "/api/v1/conversation/threads", tokens[952], "")
	var list struct {
		Threads []conversationThreadSummary `json:"threads"`
	}
	if otherList.Code != http.StatusOK || json.Unmarshal(otherList.Body.Bytes(), &list) != nil || len(list.Threads) != 0 {
		t.Fatalf("other account thread list = %d %s", otherList.Code, otherList.Body.String())
	}
}

type blockingConversationClient struct {
	started chan struct{}
	calls   int
}

func (c *blockingConversationClient) Complete(ctx context.Context, _ []model.Message) (string, error) {
	c.calls++
	c.started <- struct{}{}
	<-ctx.Done()
	return "", ctx.Err()
}

func conversationThreadHTTP(h *Handler, method, path, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	rctx := chi.NewRouteContext()
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 4 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "conversation" && parts[3] == "threads" {
		if len(parts) >= 5 {
			rctx.URLParams.Add("threadID", parts[4])
		}
		if len(parts) >= 7 && parts[5] == "turns" {
			rctx.URLParams.Add("turnID", parts[6])
		}
	}
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	r.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	switch {
	case method == http.MethodPost && path == "/api/v1/conversation/threads":
		h.CreateConversationThread(w, r)
	case method == http.MethodGet && path == "/api/v1/conversation/threads":
		h.ListConversationThreads(w, r)
	case strings.HasSuffix(path, "/cancel"):
		h.CancelConversationThreadTurn(w, r)
	case strings.HasSuffix(path, "/turns"):
		h.ConversationThreadTurn(w, r)
	case method == http.MethodDelete:
		h.DeleteConversationThread(w, r)
	case method == http.MethodGet:
		h.GetConversationThread(w, r)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
	return w
}
