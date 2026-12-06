//go:build integration

package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
)

func TestSavedConversationReplayHonorsCapabilityAndTasteRevocationPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), AIWorkflowsEnabled: true, RecommendationRankerEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 1201)
	modelClient := &conversationCaptureModel{content: `{"reply":"","recommendations":[{"key":"c1","reason":""}]}`}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "120101", Type: "movie", Title: "Private drama pick", genres: genrePointer("Drama")}}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES(1201,$1)`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=TRUE WHERE simkl_user_id=1201`); err != nil {
		t.Fatal(err)
	}
	preferenceID := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source,confidence) VALUES($1,1201,1201,'all','genre','drama','like','confirmed_inference',0.9)`, preferenceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status,user_rating) VALUES(1201,'movie',120102,'Private library history sentinel','completed',10)`); err != nil {
		t.Fatal(err)
	}

	threadID := uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1201], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	path := "/api/v1/conversation/threads/" + threadID
	tasteTurnID := uuid.NewString()
	tasteBody := `{"turn_id":"` + tasteTurnID + `","text":"What should I watch next?","library_consent":true,"next_pick":{"media_type":"movie","use_taste_profile":true}}`
	firstPick := conversationThreadHTTP(h, http.MethodPost, path+"/turns", tokens[1201], tasteBody)
	var firstResult savedConversationTurn
	if firstPick.Code != http.StatusOK || json.Unmarshal(firstPick.Body.Bytes(), &firstResult) != nil || firstResult.NextPickState != "pick" || len(firstResult.Recommendations) != 1 || firstResult.Recommendations[0].ID != "120101" {
		t.Fatalf("taste-grounded saved pick = %d %s", firstPick.Code, firstPick.Body.String())
	}
	if len(modelClient.calls) != 0 {
		t.Fatalf("typed taste pick called model %d times", len(modelClient.calls))
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=FALSE WHERE simkl_user_id=1201`); err != nil {
		t.Fatal(err)
	}
	replay := conversationThreadHTTP(h, http.MethodPost, path+"/turns", tokens[1201], tasteBody)
	var replayResult savedConversationTurn
	if replay.Code != http.StatusOK || json.Unmarshal(replay.Body.Bytes(), &replayResult) != nil || replayResult.NextPickState != "uncertain" || len(replayResult.Recommendations) != 0 || strings.Contains(replay.Body.String(), "Private drama pick") {
		t.Fatalf("taste replay after durable consent revocation = %d %s", replay.Code, replay.Body.String())
	}
	// Remove the public candidate after replay so the following assertion only
	// tests private saved-thread/library context, not general discovery input.
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}

	contextTurnID := uuid.NewString()
	contextBody := `{"turn_id":"` + contextTurnID + `","text":"Tell me about a show","context_consent":true}`
	contextResult := conversationThreadHTTP(h, http.MethodPost, path+"/turns", tokens[1201], contextBody)
	if contextResult.Code != http.StatusOK || len(modelClient.calls) != 1 {
		t.Fatalf("context conversation = %d %s; model calls=%d", contextResult.Code, contextResult.Body.String(), len(modelClient.calls))
	}
	for _, message := range modelClient.calls[0] {
		if strings.Contains(message.Content, "Private drama pick") || strings.Contains(message.Content, "Private library history sentinel") {
			t.Fatalf("revoked taste or private saved library content entered opted-in context: %#v", modelClient.calls[0])
		}
	}
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "120101", Type: "movie", Title: "Private drama pick", genres: genrePointer("Drama")}}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}

	modelTurnID := uuid.NewString()
	modelBody := `{"turn_id":"` + modelTurnID + `","text":"Tell me a story"}`
	modelResult := conversationThreadHTTP(h, http.MethodPost, path+"/turns", tokens[1201], modelBody)
	if modelResult.Code != http.StatusOK || !strings.Contains(modelResult.Body.String(), "Private drama pick") {
		t.Fatalf("model-backed saved turn = %d %s", modelResult.Code, modelResult.Body.String())
	}
	changed := conversationThreadHTTP(h, http.MethodPost, path+"/turns", tokens[1201], `{"turn_id":"`+modelTurnID+`","text":"What next?"}`)
	if changed.Code != http.StatusConflict || strings.Contains(changed.Body.String(), "Private drama pick") {
		t.Fatalf("mismatched idempotency replay exposed prior output = %d %s", changed.Code, changed.Body.String())
	}

	h.config.AIWorkflowsEnabled = false
	blockedReplay := conversationThreadHTTP(h, http.MethodPost, path+"/turns", tokens[1201], modelBody)
	if blockedReplay.Code != http.StatusServiceUnavailable || strings.Contains(blockedReplay.Body.String(), "Private drama pick") {
		t.Fatalf("model-backed replay while AI is disabled = %d %s", blockedReplay.Code, blockedReplay.Body.String())
	}
	history := conversationThreadHTTP(h, http.MethodGet, path, tokens[1201], "")
	var detail conversationThreadDetail
	if history.Code != http.StatusOK || json.Unmarshal(history.Body.Bytes(), &detail) != nil {
		t.Fatalf("thread history with AI disabled = %d %s", history.Code, history.Body.String())
	}
	for _, turn := range detail.Turns {
		if turn.TurnID == modelTurnID && (turn.State != "disabled" || turn.Reply != "" || len(turn.Recommendations) != 0 || turn.Proposal != nil) {
			t.Fatalf("GET replay exposed model output after capability disable: %#v", turn)
		}
		if turn.TurnID == tasteTurnID && (turn.NextPickState != "uncertain" || len(turn.Recommendations) != 0 || strings.Contains(turn.Reply, "Private drama pick")) {
			t.Fatalf("GET replay exposed taste output after consent revocation: %#v", turn)
		}
	}
}

func TestConversationEntryDeadlineCancelsSlowCatalogRetrievalBeforeModelPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), AIWorkflowsEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 1202)
	modelClient := &conversationCaptureModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery.hasSnapshot, h.discovery.fetchedAt = true, now
	started := make(chan struct{}, 1)
	retrievalCanceled := make(chan struct{}, 1)
	var retrievalCount atomic.Int32
	slowCatalog := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/users/settings" {
			writeFlowJSON(w, http.StatusOK, map[string]any{"account": map[string]any{"id": 1202, "type": "free"}})
			return
		}
		retrievalCount.Add(1)
		started <- struct{}{}
		<-r.Context().Done()
		retrievalCanceled <- struct{}{}
	}))
	defer slowCatalog.Close()
	h.provider.client = slowCatalog.Client()
	h.provider.apiBase = slowCatalog.URL
	h.provider.endpoints.settings = slowCatalog.URL + "/users/settings"

	request := httptest.NewRequest(http.MethodPost, "/api/v1/conversation/turn", strings.NewReader(`{"text":"Find an example title","title_query":"Example title","title_type":"movie"}`))
	parentCtx, cancel := context.WithTimeout(request.Context(), 2*time.Second)
	defer cancel()
	request = request.WithContext(parentCtx)
	request.Header.Set("Authorization", "Bearer "+tokens[1202])
	response := httptest.NewRecorder()
	h.ConversationTurn(response, request)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("catalog retrieval was not reached before the parent deadline")
	}
	select {
	case <-retrievalCanceled:
	case <-time.After(time.Second):
		t.Fatal("catalog retrieval did not observe cancellation")
	}
	var result conversation.Response
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode canceled response %d %s: %v", response.Code, response.Body.String(), err)
	}
	if retrievalCount.Load() != 1 || response.Code != http.StatusServiceUnavailable || result.State != "canceled" || len(modelClient.calls) != 0 {
		t.Fatalf("deadline result = status %d state %q retrievals %d model calls %d body %s", response.Code, result.State, retrievalCount.Load(), len(modelClient.calls), response.Body.String())
	}

	threadID := uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1202], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	turnID := uuid.NewString()
	threadRequest := httptest.NewRequest(http.MethodPost, "/api/v1/conversation/threads/"+threadID+"/turns", strings.NewReader(`{"turn_id":"`+turnID+`","text":"Find an example title","title_query":"Example title","title_type":"movie"}`))
	threadContext, cancelThread := context.WithTimeout(threadRequest.Context(), 2*time.Second)
	defer cancelThread()
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("threadID", threadID)
	threadRequest = threadRequest.WithContext(context.WithValue(threadContext, chi.RouteCtxKey, routeContext))
	threadRequest.Header.Set("Authorization", "Bearer "+tokens[1202])
	threadResponse := httptest.NewRecorder()
	h.ConversationThreadTurn(threadResponse, threadRequest)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("saved-turn catalog retrieval was not reached before its parent deadline")
	}
	select {
	case <-retrievalCanceled:
	case <-time.After(time.Second):
		t.Fatal("saved-turn catalog retrieval did not observe cancellation")
	}
	var savedResult struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(threadResponse.Body.Bytes(), &savedResult); err != nil {
		t.Fatalf("decode saved canceled response %d %s: %v", threadResponse.Code, threadResponse.Body.String(), err)
	}
	if retrievalCount.Load() != 2 || threadResponse.Code != http.StatusServiceUnavailable || savedResult.State != "canceled" || len(modelClient.calls) != 0 {
		t.Fatalf("saved deadline result = status %d state %q retrievals %d model calls %d body %s", threadResponse.Code, savedResult.State, retrievalCount.Load(), len(modelClient.calls), threadResponse.Body.String())
	}
	var detail conversationThreadDetail
	threadPath := "/api/v1/conversation/threads/" + threadID
	threadRead := conversationThreadHTTP(h, http.MethodGet, threadPath, tokens[1202], "")
	if threadRead.Code != http.StatusOK || json.Unmarshal(threadRead.Body.Bytes(), &detail) != nil || len(detail.Turns) != 1 || detail.Turns[0].TurnID != turnID || detail.Turns[0].State != "canceled" {
		t.Fatalf("saved canceled turn did not recover from durable history = %d %s", threadRead.Code, threadRead.Body.String())
	}
}
