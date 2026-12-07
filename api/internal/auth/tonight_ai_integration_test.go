//go:build integration

package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

type tonightAIIntegrationModel struct {
	mu      sync.Mutex
	calls   [][]model.Message
	content string
	err     error
	delay   time.Duration
}

func (m *tonightAIIntegrationModel) Complete(ctx context.Context, messages []model.Message) (string, error) {
	m.mu.Lock()
	m.calls = append(m.calls, append([]model.Message(nil), messages...))
	content, modelErr, delay := m.content, m.err, m.delay
	m.mu.Unlock()
	if modelErr != nil {
		return "", modelErr
	}
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	if content != "" {
		return content, nil
	}
	if len(messages) != 2 {
		return "", fmt.Errorf("got %d model messages, want 2", len(messages))
	}
	var prompt tonightAIPromptInput
	if err := json.Unmarshal([]byte(messages[1].Content), &prompt); err != nil {
		return "", err
	}
	for _, candidate := range prompt.Candidates {
		for _, fact := range candidate.Facts {
			if fact.Kind == "watchlist_status" {
				return fmt.Sprintf(`{"candidate_key":%q,"evidence_ids":[%q]}`, candidate.Key, fact.ID), nil
			}
		}
	}
	if len(prompt.Candidates) == 0 || len(prompt.Candidates[0].Facts) == 0 {
		return "{}", nil
	}
	return fmt.Sprintf(`{"candidate_key":%q,"evidence_ids":[%q]}`, prompt.Candidates[0].Key, prompt.Candidates[0].Facts[0].ID), nil
}

func (m *tonightAIIntegrationModel) snapshot() (int, [][]model.Message) {
	m.mu.Lock()
	defer m.mu.Unlock()
	calls := make([][]model.Message, len(m.calls))
	for i := range m.calls {
		calls[i] = append([]model.Message(nil), m.calls[i]...)
	}
	return len(m.calls), calls
}

func (m *tonightAIIntegrationModel) setContent(content string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.content = content
}

func (m *tonightAIIntegrationModel) setDelay(delay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.delay = delay
}

func (m *tonightAIIntegrationModel) setError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.err = err
}

func TestTonightAIHandlerPersonalizesReplaysAndKeepsOwnerAndTogetherEvidencePrivatePostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32)}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 1281, 1282)
	modelClient := &tonightAIIntegrationModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{
		{ID: "128110", Type: "movie", Title: "Trending comedy", genres: genrePointer("Comedy"), runtimeMinutes: intPointer(100)},
	}}}
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	for _, userID := range []int64{1281, 1282} {
		if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES($1,$2)`, userID, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES(1281,'movie',128199,'Saved gem absent from trending','plantowatch')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=TRUE WHERE simkl_user_id=1281`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source,confidence) VALUES($1,1281,1281,'all','genre','drama','like','confirmed_inference',0.9)`, uuid.New()); err != nil {
		t.Fatal(err)
	}

	requestID := uuid.NewString()
	body := `{"request_id":"` + requestID + `","mode":"ai","use_library_evidence":true}`
	disabled := sendTonightRequest(h, tokens[1281], body)
	var disabledResponse tonightResponse
	if disabled.Code != http.StatusServiceUnavailable || json.Unmarshal(disabled.Body.Bytes(), &disabledResponse) != nil || disabledResponse.Status != "disabled" {
		t.Fatalf("AI-disabled handler result = %d %s", disabled.Code, disabled.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != 0 {
		t.Fatalf("disabled request called model %d times", calls)
	}
	var impressions int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions`).Scan(&impressions); err != nil {
		t.Fatal(err)
	}
	if impressions != 0 {
		t.Fatalf("disabled request persisted %d impression(s)", impressions)
	}

	h.config.TonightAIEnabled = true
	h.conversationEnabled = false
	misconfigured := sendTonightRequest(h, tokens[1281], `{"request_id":"`+uuid.NewString()+`","mode":"ai"}`)
	var misconfiguredResponse tonightResponse
	if misconfigured.Code != http.StatusServiceUnavailable || json.Unmarshal(misconfigured.Body.Bytes(), &misconfiguredResponse) != nil || misconfiguredResponse.Status != "misconfigured" {
		t.Fatalf("misconfigured capability result = %d %s", misconfigured.Code, misconfigured.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != 0 {
		t.Fatalf("misconfigured request called model %d times", calls)
	}
	h.conversationEnabled = true
	first := sendTonightRequest(h, tokens[1281], body)
	var result tonightResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &result) != nil || result.Status != "success" || result.Source != "ai" || len(result.Items) != 1 {
		t.Fatalf("AI Tonight result = %d %s", first.Code, first.Body.String())
	}
	item := result.Items[0]
	if item.ID != "128199" || item.Title != "Saved gem absent from trending" || item.SourceClass != "watchlist" || strings.Contains(strings.ToLower(item.Reason), "ai") {
		t.Fatalf("off-trending watchlist pick was not grounded/rendered by Go: %#v", item)
	}
	if calls, prompts := modelClient.snapshot(); calls != 1 || len(prompts[0]) != 2 || len(prompts[0][0].Content)+len(prompts[0][1].Content) > tonightAIMaxPromptBytes || strings.Contains(prompts[0][1].Content, item.Title) || strings.Contains(prompts[0][1].Content, item.ID) {
		t.Fatalf("model request count or bounded opaque payload mismatch: calls=%d prompt=%#v", calls, prompts)
	}
	replay := sendTonightRequest(h, tokens[1281], body)
	if replay.Code != http.StatusOK || replay.Body.String() != first.Body.String() {
		t.Fatalf("AI replay changed: initial=%d %s replay=%d %s", first.Code, first.Body.String(), replay.Code, replay.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != 1 {
		t.Fatalf("replay called model; calls=%d", calls)
	}
	otherOwner := sendTonightRequest(h, tokens[1282], body)
	var other tonightResponse
	if otherOwner.Code != http.StatusOK || json.Unmarshal(otherOwner.Body.Bytes(), &other) != nil || other.Source != "ai" || len(other.Items) != 1 || other.Items[0].ID == item.ID || other.Items[0].Title == item.Title {
		t.Fatalf("AI result crossed account boundary: %d %s", otherOwner.Code, otherOwner.Body.String())
	}

	// Without library consent, neither the saved candidate nor Taste Memory may enter the model payload.
	noLibrary := sendTonightRequest(h, tokens[1281], `{"request_id":"`+uuid.NewString()+`","mode":"ai"}`)
	var discoveryResult tonightResponse
	if noLibrary.Code != http.StatusOK || json.Unmarshal(noLibrary.Body.Bytes(), &discoveryResult) != nil || discoveryResult.Status != "success" || discoveryResult.Items[0].ID != "128110" || discoveryResult.Items[0].SourceClass != "discovery" {
		t.Fatalf("unconsented request did not use grounded discovery: %d %s", noLibrary.Code, noLibrary.Body.String())
	}
	_, prompts := modelClient.snapshot()
	if strings.Contains(prompts[2][1].Content, "128199") || strings.Contains(prompts[2][1].Content, "Saved gem") || strings.Contains(prompts[2][1].Content, "Drama") {
		t.Fatalf("unconsented private evidence entered selector payload: %s", prompts[2][1].Content)
	}

	// Together requests suppress both personal candidate and taste evidence even when toggles are true.
	together := sendTonightRequest(h, tokens[1281], `{"request_id":"`+uuid.NewString()+`","mode":"ai","use_library_evidence":true,"use_taste_profile":true,"constraints":{"together":true,"viewer_count":2}}`)
	var groupResult tonightResponse
	if together.Code != http.StatusOK || json.Unmarshal(together.Body.Bytes(), &groupResult) != nil || groupResult.Status != "success" || len(groupResult.Items) != 1 || groupResult.Items[0].SourceClass != "discovery" {
		t.Fatalf("Together request used private evidence: %d %s", together.Code, together.Body.String())
	}
	_, prompts = modelClient.snapshot()
	groupPayload := prompts[3][1].Content
	if strings.Contains(groupPayload, "128199") || strings.Contains(groupPayload, "Saved gem") || strings.Contains(groupPayload, "Drama") || strings.Contains(groupPayload, "watchlist_status") {
		t.Fatalf("Together selector payload leaked personal evidence: %s", groupPayload)
	}

	conflict := sendTonightRequest(h, tokens[1281], `{"request_id":"`+requestID+`","mode":"ai","use_library_evidence":false}`)
	if conflict.Code != http.StatusConflict || !strings.Contains(conflict.Body.String(), `"status":"conflict"`) {
		t.Fatalf("mismatched AI replay = %d %s", conflict.Code, conflict.Body.String())
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE simkl_user_id=1281`).Scan(&impressions); err != nil {
		t.Fatal(err)
	}
	if impressions != 3 {
		t.Fatalf("AI attempts persisted unexpected impressions: got %d, want 3", impressions)
	}

	// A concurrent retry with the same owner and request ID must share one model call.
	beforeCalls, _ := modelClient.snapshot()
	modelClient.setDelay(350 * time.Millisecond)
	concurrentBody := `{"request_id":"` + uuid.NewString() + `","mode":"ai"}`
	firstDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { firstDone <- sendTonightRequest(h, tokens[1281], concurrentBody) }()
	deadline := time.Now().Add(time.Second)
	for {
		calls, _ := modelClient.snapshot()
		if calls == beforeCalls+1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("concurrent request did not reach the model")
		}
		time.Sleep(time.Millisecond)
	}
	duplicate := sendTonightRequest(h, tokens[1281], concurrentBody)
	if duplicate.Code != http.StatusConflict || !strings.Contains(duplicate.Body.String(), `"status":"in_progress"`) {
		t.Fatalf("concurrent duplicate = %d %s", duplicate.Code, duplicate.Body.String())
	}
	firstConcurrent := <-firstDone
	if firstConcurrent.Code != http.StatusOK {
		t.Fatalf("reserved concurrent request = %d %s", firstConcurrent.Code, firstConcurrent.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != beforeCalls+1 {
		t.Fatalf("concurrent duplicate made extra model calls: before=%d after=%d", beforeCalls, calls)
	}

	// Evidence changing while the selector is in flight must fence persistence.
	// The handler allows four model requests per minute for this account.
	now = now.Add(2 * time.Minute)
	beforeCalls, _ = modelClient.snapshot()
	staleRequestID := uuid.NewString()
	staleBody := `{"request_id":"` + staleRequestID + `","mode":"ai","use_library_evidence":true}`
	staleDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { staleDone <- sendTonightRequest(h, tokens[1281], staleBody) }()
	deadline = time.Now().Add(time.Second)
	for {
		calls, _ := modelClient.snapshot()
		if calls == beforeCalls+1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("stale-evidence request did not reach the model")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := db.Exec(`UPDATE public.simkl_library_items SET title='Changed during model request' WHERE simkl_user_id=1281 AND simkl_item_id=128199`); err != nil {
		t.Fatal(err)
	}
	staleResponse := <-staleDone
	if staleResponse.Code != http.StatusConflict || !strings.Contains(staleResponse.Body.String(), `"status":"stale_evidence"`) {
		t.Fatalf("changed evidence was not fenced: %d %s", staleResponse.Code, staleResponse.Body.String())
	}
	var staleImpressions int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE simkl_user_id=1281 AND request_id=$1`, staleRequestID).Scan(&staleImpressions); err != nil {
		t.Fatal(err)
	}
	if staleImpressions != 0 {
		t.Fatalf("changed evidence persisted %d stale impression(s)", staleImpressions)
	}
}

func TestSavedConversationNextPickUsesTonightReceiptAndRevalidatesReplayPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	db.SetMaxOpenConns(1)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), TonightAIEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 1291, 1292)
	modelClient := &tonightAIIntegrationModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "129110", Type: "movie", Title: "Trending option", genres: genrePointer("Comedy")}}}}
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	for _, userID := range []int64{1291, 1292} {
		if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES($1,$2)`, userID, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES(1291,'movie',129199,'Saved gem absent from trending','plantowatch')`); err != nil {
		t.Fatal(err)
	}
	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1291], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create saved thread = %d %s", created.Code, created.Body.String())
	}
	path := "/api/v1/conversation/threads/" + threadID + "/turns"
	body := `{"turn_id":"` + turnID + `","text":"What should I watch next?","library_consent":true,"use_library_evidence":true,"next_pick_mode":"ai"}`
	first := conversationThreadHTTP(h, http.MethodPost, path, tokens[1291], body)
	var firstResponse struct {
		State             string                        `json:"state"`
		Reply             string                        `json:"reply"`
		NextPickSource    string                        `json:"next_pick_source"`
		NextPickStatus    string                        `json:"next_pick_status"`
		NextPickRequestID string                        `json:"next_pick_request_id"`
		Recommendations   []conversation.Recommendation `json:"recommendations"`
	}
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &firstResponse) != nil || firstResponse.NextPickSource != "ai" || firstResponse.NextPickStatus != "success" || len(firstResponse.Recommendations) != 1 || firstResponse.Recommendations[0].Title != "Saved gem absent from trending" || firstResponse.NextPickRequestID == "" {
		calls, prompts := modelClient.snapshot()
		t.Fatalf("saved AI pick = %d %s; model calls=%d prompts=%#v", first.Code, first.Body.String(), calls, prompts)
	}
	if calls, _ := modelClient.snapshot(); calls != 1 {
		t.Fatalf("saved pick made %d model calls, want one", calls)
	}
	replay := conversationThreadHTTP(h, http.MethodPost, path, tokens[1291], body)
	var replayResponse savedConversationTurn
	if replay.Code != http.StatusOK || json.Unmarshal(replay.Body.Bytes(), &replayResponse) != nil || replayResponse.Reply != firstResponse.Reply || replayResponse.NextPickSource != firstResponse.NextPickSource || replayResponse.NextPickStatus != firstResponse.NextPickStatus || replayResponse.NextPickRequestID != firstResponse.NextPickRequestID || !reflect.DeepEqual(replayResponse.Recommendations, firstResponse.Recommendations) {
		t.Fatalf("saved AI replay differs: first=%s replay=%d %s", first.Body.String(), replay.Code, replay.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != 1 {
		t.Fatalf("saved replay called model; calls=%d", calls)
	}
	changed := strings.Replace(body, "What should I watch next?", "What should I watch?", 1)
	if conflict := conversationThreadHTTP(h, http.MethodPost, path, tokens[1291], changed); conflict.Code != http.StatusConflict || !strings.Contains(conflict.Body.String(), "conversation_turn_conflict") {
		t.Fatalf("changed saved turn identity payload = %d %s", conflict.Code, conflict.Body.String())
	}
	var discoveryFetches int
	discoveryServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		discoveryFetches++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer discoveryServer.Close()
	h.discoveryMu.Lock()
	h.discovery.feedURL = discoveryServer.URL
	h.discovery.client = discoveryServer.Client()
	h.discovery.fetchedAt = now.Add(-discoveryFreshFor - time.Minute)
	h.discoveryMu.Unlock()
	var staleDetail struct {
		Turns []savedConversationTurn `json:"turns"`
	}
	staleRead := conversationThreadHTTP(h, http.MethodGet, "/api/v1/conversation/threads/"+threadID, tokens[1291], "")
	if staleRead.Code != http.StatusOK || json.Unmarshal(staleRead.Body.Bytes(), &staleDetail) != nil || len(staleDetail.Turns) != 1 || len(staleDetail.Turns[0].Recommendations) != 0 || staleDetail.Turns[0].NextPickStatus != "stale_evidence" || discoveryFetches != 0 {
		t.Fatalf("stale saved history was not cache-only/redacted: %d %s provider_fetches=%d", staleRead.Code, staleRead.Body.String(), discoveryFetches)
	}
	h.config.TonightAIEnabled = false
	var detail struct {
		Turns []savedConversationTurn `json:"turns"`
	}
	read := conversationThreadHTTP(h, http.MethodGet, "/api/v1/conversation/threads/"+threadID, tokens[1291], "")
	if read.Code != http.StatusOK || json.Unmarshal(read.Body.Bytes(), &detail) != nil || len(detail.Turns) != 1 || len(detail.Turns[0].Recommendations) != 0 || detail.Turns[0].NextPickStatus != "disabled" {
		t.Fatalf("disabled saved history replay leaked AI card: %d %s", read.Code, read.Body.String())
	}
}

func TestConversationTonightDeadlineRemainsTypedForStatelessAndSavedTurnsPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), TonightAIEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 1293, 1294)
	modelClient := &tonightAIIntegrationModel{}
	modelClient.setDelay(tonightAIRequestTimeout + time.Second)
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "129310", Type: "movie", Title: "Trending option", genres: genrePointer("Comedy")}}}}
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	for _, userID := range []int64{1293, 1294} {
		if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES($1,$2)`, userID, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES(1293,'movie',129399,'Saved gem','plantowatch')`); err != nil {
		t.Fatal(err)
	}
	statelessID := uuid.NewString()
	statelessBody := `{"text":"What should I watch next?","library_consent":true,"use_library_evidence":true,"next_pick_mode":"ai","next_pick_request_id":"` + statelessID + `"}`
	started := time.Now()
	statelessReq := httptest.NewRequest(http.MethodPost, "/api/v1/conversation/turn", strings.NewReader(statelessBody))
	statelessReq.Header.Set("Authorization", "Bearer "+tokens[1293])
	statelessReq.Header.Set("Content-Type", "application/json")
	stateless := httptest.NewRecorder()
	h.ConversationTurn(stateless, statelessReq)
	var statelessResponse conversation.Response
	if stateless.Code != http.StatusServiceUnavailable || json.Unmarshal(stateless.Body.Bytes(), &statelessResponse) != nil || statelessResponse.NextPickStatus != "timeout" || statelessResponse.State != "completed" || time.Since(started) > 10*time.Second {
		t.Fatalf("stateless timeout = %d %s elapsed=%s", stateless.Code, stateless.Body.String(), time.Since(started))
	}
	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1293], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create saved thread = %d %s", created.Code, created.Body.String())
	}
	savedBody := `{"turn_id":"` + turnID + `","text":"What should I watch next?","library_consent":true,"use_library_evidence":true,"next_pick_mode":"ai"}`
	started = time.Now()
	saved := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads/"+threadID+"/turns", tokens[1293], savedBody)
	var savedResponse savedConversationTurn
	if saved.Code != http.StatusOK || json.Unmarshal(saved.Body.Bytes(), &savedResponse) != nil || savedResponse.NextPickStatus != "timeout" || savedResponse.State != "completed" || time.Since(started) > 10*time.Second {
		t.Fatalf("saved timeout = %d %s elapsed=%s", saved.Code, saved.Body.String(), time.Since(started))
	}
	if calls, _ := modelClient.snapshot(); calls != 2 {
		t.Fatalf("timeout paths made %d model calls, want one per request", calls)
	}
}

func TestTonightAIHandlerNoFitAndInvalidOutputDoNotPersistImpressionsPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), TonightAIEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 1291)
	modelClient := &tonightAIIntegrationModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "129110", Type: "movie", Title: "Known runtime", genres: genrePointer("Comedy"), runtimeMinutes: intPointer(100)}}}}
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES(1291,$1)`, now); err != nil {
		t.Fatal(err)
	}

	noFit := sendTonightRequest(h, tokens[1291], `{"request_id":"`+uuid.NewString()+`","mode":"ai","constraints":{"available_minutes":50}}`)
	var noFitResponse tonightResponse
	if noFit.Code != http.StatusOK || json.Unmarshal(noFit.Body.Bytes(), &noFitResponse) != nil || noFitResponse.Status != "no_fit" || len(noFitResponse.Items) != 0 {
		t.Fatalf("hard-constraint no-fit = %d %s", noFit.Code, noFit.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != 0 {
		t.Fatalf("no-fit called model %d times", calls)
	}
	modelClient.setContent(`{"candidate_key":"c99","evidence_ids":["c99-f1"]}`)
	invalid := sendTonightRequest(h, tokens[1291], `{"request_id":"`+uuid.NewString()+`","mode":"ai"}`)
	var invalidResponse tonightResponse
	if invalid.Code != http.StatusOK || json.Unmarshal(invalid.Body.Bytes(), &invalidResponse) != nil || invalidResponse.Status != "invalid_model_output" || len(invalidResponse.Items) != 0 {
		t.Fatalf("invalid selector output fell back or produced a pick: %d %s", invalid.Code, invalid.Body.String())
	}
	var impressions, cards int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE simkl_user_id=1291`).Scan(&impressions); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impression_cards WHERE simkl_user_id=1291`).Scan(&cards); err != nil {
		t.Fatal(err)
	}
	if impressions != 0 || cards != 0 {
		t.Fatalf("failed AI attempts persisted impressions/cards=%d/%d", impressions, cards)
	}
	modelClient.setContent("")
	modelClient.setError(errors.New("fixture model unavailable"))
	unavailableBody := `{"request_id":"` + uuid.NewString() + `","mode":"ai"}`
	beforeCalls, _ := modelClient.snapshot()
	unavailable := sendTonightRequest(h, tokens[1291], unavailableBody)
	var unavailableResponse tonightResponse
	if unavailable.Code != http.StatusServiceUnavailable || json.Unmarshal(unavailable.Body.Bytes(), &unavailableResponse) != nil || unavailableResponse.Status != "provider_unavailable" || len(unavailableResponse.Items) != 0 {
		t.Fatalf("model outage did not return honest status: %d %s", unavailable.Code, unavailable.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != beforeCalls+1 {
		t.Fatalf("initial provider failure calls=%d, want %d", calls, beforeCalls+1)
	}
	unavailableReplay := sendTonightRequest(h, tokens[1291], unavailableBody)
	if unavailableReplay.Code != http.StatusServiceUnavailable || unavailableReplay.Body.String() != unavailable.Body.String() {
		t.Fatalf("provider failure replay changed: initial=%d %s replay=%d %s", unavailable.Code, unavailable.Body.String(), unavailableReplay.Code, unavailableReplay.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != beforeCalls+1 {
		t.Fatalf("provider failure replay called model; calls=%d", calls)
	}

	// A real request-context deadline must be durably replayed with HTTP 504.
	modelClient.setError(nil)
	modelClient.setDelay(5 * time.Second)
	timeoutBody := `{"request_id":"` + uuid.NewString() + `","mode":"ai"}`
	beforeCalls, _ = modelClient.snapshot()
	timeoutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	timeoutResponse := sendTonightRequestContext(h, tokens[1291], timeoutBody, timeoutCtx)
	cancel()
	var timeoutResult tonightResponse
	if timeoutResponse.Code != http.StatusGatewayTimeout || json.Unmarshal(timeoutResponse.Body.Bytes(), &timeoutResult) != nil || timeoutResult.Status != "timeout" {
		t.Fatalf("selector deadline = %d %s", timeoutResponse.Code, timeoutResponse.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != beforeCalls+1 {
		t.Fatalf("timeout call count=%d, want %d", calls, beforeCalls+1)
	}
	timeoutReplay := sendTonightRequest(h, tokens[1291], timeoutBody)
	if timeoutReplay.Code != http.StatusGatewayTimeout || timeoutReplay.Body.String() != timeoutResponse.Body.String() {
		t.Fatalf("timeout replay changed: initial=%d %s replay=%d %s", timeoutResponse.Code, timeoutResponse.Body.String(), timeoutReplay.Code, timeoutReplay.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != beforeCalls+1 {
		t.Fatalf("timeout replay called model; calls=%d", calls)
	}
	modelClient.setDelay(0)

	// A lease that expired before a retry is frozen as indeterminate; replay must not call the model.
	indeterminateID := uuid.NewString()
	indeterminateBody := `{"request_id":"` + indeterminateID + `","mode":"ai"}`
	seedRequest := httptest.NewRequest(http.MethodPost, "/api/v1/recommendations/tonight", strings.NewReader(indeterminateBody))
	seedRequest.Header.Set("Authorization", "Bearer "+tokens[1291])
	seedReq, err := decodeTonightRequest(httptest.NewRecorder(), seedRequest)
	if err != nil {
		t.Fatal(err)
	}
	seedInput, seedUserID, _, err := h.loadTonightAIInput(seedRequest, seedReq)
	if err != nil {
		t.Fatal(err)
	}
	requestFingerprint, err := tonightFingerprint(h.config.TokenEncryptKey, "request", seedReq)
	if err != nil {
		t.Fatal(err)
	}
	evidenceFingerprint, err := tonightFingerprint(h.config.TokenEncryptKey, "ai-evidence", tonightAIEvidence(seedInput))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_ai_requests(simkl_user_id,request_id,request_fingerprint,evidence_fingerprint,run_token,state,status,reservation_expires_at) VALUES($1,$2,$3,$4,$5,'pending','in_progress',$6)`, seedUserID, seedReq.RequestID, requestFingerprint, evidenceFingerprint, uuid.New(), h.now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	beforeCalls, _ = modelClient.snapshot()
	indeterminate := sendTonightRequest(h, tokens[1291], indeterminateBody)
	if indeterminate.Code != http.StatusConflict || !strings.Contains(indeterminate.Body.String(), `"status":"indeterminate"`) {
		t.Fatalf("expired selector lease = %d %s", indeterminate.Code, indeterminate.Body.String())
	}
	indeterminateReplay := sendTonightRequest(h, tokens[1291], indeterminateBody)
	if indeterminateReplay.Code != http.StatusConflict || indeterminateReplay.Body.String() != indeterminate.Body.String() {
		t.Fatalf("indeterminate replay changed: initial=%d %s replay=%d %s", indeterminate.Code, indeterminate.Body.String(), indeterminateReplay.Code, indeterminateReplay.Body.String())
	}
	if calls, _ := modelClient.snapshot(); calls != beforeCalls {
		t.Fatalf("indeterminate retry called model; before=%d after=%d", beforeCalls, calls)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE simkl_user_id=1291`).Scan(&impressions); err != nil {
		t.Fatal(err)
	}
	if impressions != 0 {
		t.Fatalf("model outage persisted %d impression(s)", impressions)
	}
}

func sendTonightRequestContext(h *Handler, token, body string, ctx context.Context) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/recommendations/tonight", strings.NewReader(body)).WithContext(ctx)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.Tonight(w, r)
	return w
}
