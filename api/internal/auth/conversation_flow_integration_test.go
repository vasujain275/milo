//go:build integration

package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

func TestOrdinaryConversationFlowPostgresStatelessSavedConsentAndReplay(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), AIWorkflowsEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 1311)
	modelClient := &conversationCaptureModel{content: `{"reply":"MODEL_REPLY_SENTINEL","recommendations":[{"key":"c1","reason":"MODEL_REASON_SENTINEL"}],"proposal":{"key":"c1"}}`}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	h.discovery.sections = []discoverySection{
		{Type: "movie", Items: []discoveryItem{{ID: "131101", Type: "movie", Title: "Grounded ordinary pick"}}},
		{Type: "show", Items: []discoveryItem{}},
		{Type: "anime", Items: []discoveryItem{}},
	}

	stateless := conversationRequest(h, tokens[1311], `{"text":"Suggest a movie","context":[{"role":"user","content":"PRIVATE_CONTEXT_SENTINEL"}],"context_consent":true}`)
	var statelessResult conversation.Response
	if stateless.Code != http.StatusOK || json.Unmarshal(stateless.Body.Bytes(), &statelessResult) != nil || len(statelessResult.Recommendations) != 1 {
		t.Fatalf("stateless ordinary turn = %d %s", stateless.Code, stateless.Body.String())
	}
	if statelessResult.Recommendations[0].ID != "131101" || statelessResult.Recommendations[0].Title != "Grounded ordinary pick" || strings.Contains(stateless.Body.String(), "MODEL_REASON_SENTINEL") || strings.Contains(stateless.Body.String(), "MODEL_REPLY_SENTINEL") || statelessResult.Proposal != nil {
		t.Fatalf("stateless output was not Go-grounded: %s", stateless.Body.String())
	}
	if len(modelClient.calls) != 1 || !strings.Contains(conversationMessages(modelClient.calls[0]), "PRIVATE_CONTEXT_SENTINEL") {
		t.Fatalf("stateless route did not make one consented ordinary model call: %#v", modelClient.calls)
	}

	threadID := uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1311], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create saved thread = %d %s", created.Code, created.Body.String())
	}
	threadPath := "/api/v1/conversation/threads/" + threadID
	seedBody := `{"turn_id":"` + uuid.NewString() + `","text":"SAVED_CONTEXT_SENTINEL","context_consent":false}`
	seed := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1311], seedBody)
	if seed.Code != http.StatusOK || len(modelClient.calls) != 2 {
		t.Fatalf("saved seed turn = %d %s; calls=%d", seed.Code, seed.Body.String(), len(modelClient.calls))
	}
	noConsentBody := `{"turn_id":"` + uuid.NewString() + `","text":"Continue the conversation","context_consent":false}`
	noConsent := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1311], noConsentBody)
	if noConsent.Code != http.StatusOK || len(modelClient.calls) != 3 || strings.Contains(conversationMessages(modelClient.calls[2]), "SAVED_CONTEXT_SENTINEL") {
		t.Fatalf("saved context entered without consent: %d %s; calls=%d", noConsent.Code, noConsent.Body.String(), len(modelClient.calls))
	}
	replay := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1311], noConsentBody)
	var firstSaved, replaySaved savedConversationTurn
	if json.Unmarshal(noConsent.Body.Bytes(), &firstSaved) != nil || json.Unmarshal(replay.Body.Bytes(), &replaySaved) != nil || replay.Code != noConsent.Code || firstSaved.State != replaySaved.State || firstSaved.Reply != replaySaved.Reply || !reflect.DeepEqual(firstSaved.Recommendations, replaySaved.Recommendations) || len(modelClient.calls) != 3 {
		t.Fatalf("saved exact replay changed result or called model: first=%d %s replay=%d %s calls=%d", noConsent.Code, noConsent.Body.String(), replay.Code, replay.Body.String(), len(modelClient.calls))
	}
	withConsentBody := `{"turn_id":"` + uuid.NewString() + `","text":"Use our recent context","context_consent":true}`
	withConsent := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1311], withConsentBody)
	if withConsent.Code != http.StatusOK || len(modelClient.calls) != 4 || !strings.Contains(conversationMessages(modelClient.calls[3]), "SAVED_CONTEXT_SENTINEL") {
		t.Fatalf("saved opted-in context did not reach ordinary model: %d %s; calls=%d", withConsent.Code, withConsent.Body.String(), len(modelClient.calls))
	}
}

func TestOrdinaryConversationFlowPostgresMalformedUnavailableAndCancelHaveNoBusinessWrites(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	// A one-connection pool proves the saved handler releases its transaction
	// before waiting on the model: the cancellation request must use that same
	// connection while the ordinary call is blocked.
	db.SetMaxOpenConns(1)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), AIWorkflowsEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 1312)
	h.conversationEnabled = true
	h.discovery.hasSnapshot = true
	h.discovery.fetchedAt = time.Now().UTC()
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "131201", Type: "movie", Title: "Failure fixture pick"}}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}

	malformedClient := &conversationCaptureModel{}
	h.conversation = conversation.New(malformedClient)
	malformed := conversationRequest(h, tokens[1312], `{`)
	if malformed.Code != http.StatusBadRequest || len(malformedClient.calls) != 0 {
		t.Fatalf("malformed stateless request = %d %s; model calls=%d", malformed.Code, malformed.Body.String(), len(malformedClient.calls))
	}
	malformedOutputClient := &conversationCaptureModel{content: `{"reply":"untrusted","recommendations":[{"key":"unknown","reason":"untrusted"}] } trailing`}
	h.conversation = conversation.New(malformedOutputClient)
	malformedOutput := conversationRequest(h, tokens[1312], `{"text":"Suggest a movie"}`)
	var malformedResult conversation.Response
	if malformedOutput.Code != http.StatusOK || json.Unmarshal(malformedOutput.Body.Bytes(), &malformedResult) != nil || len(malformedResult.Recommendations) != 0 || malformedResult.Reply == "untrusted" || len(malformedOutputClient.calls) != 1 {
		t.Fatalf("malformed model output was not safely rejected: %d %s; calls=%d", malformedOutput.Code, malformedOutput.Body.String(), len(malformedOutputClient.calls))
	}

	unavailableClient := &ordinaryFlowErrorClient{err: model.ErrUnavailable}
	h.conversation = conversation.New(unavailableClient)
	unavailable := conversationRequest(h, tokens[1312], `{"text":"Suggest a movie"}`)
	if unavailable.Code < 400 || unavailableClient.calls != 1 {
		t.Fatalf("unavailable ordinary model = %d %s; model calls=%d", unavailable.Code, unavailable.Body.String(), unavailableClient.calls)
	}

	cancelClient := &ordinaryFlowBlockingClient{started: make(chan struct{}, 1)}
	h.conversation = conversation.New(cancelClient)
	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1312], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create cancellation thread = %d %s", created.Code, created.Body.String())
	}
	threadPath := "/api/v1/conversation/threads/" + threadID
	body := `{"turn_id":"` + turnID + `","text":"Suggest a movie","context_consent":false}`
	turnResult := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		turnResult <- conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1312], body)
	}()
	select {
	case <-cancelClient.started:
	case <-time.After(3 * time.Second):
		t.Fatal("ordinary saved model call did not start")
	}
	canceled := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns/"+turnID+"/cancel", tokens[1312], "{}")
	if canceled.Code != http.StatusOK || !strings.Contains(canceled.Body.String(), `"state":"canceled"`) {
		t.Fatalf("cancel ordinary saved turn = %d %s", canceled.Code, canceled.Body.String())
	}
	select {
	case turn := <-turnResult:
		if turn.Code != http.StatusOK || !strings.Contains(turn.Body.String(), `"state":"canceled"`) {
			t.Fatalf("canceled ordinary saved result = %d %s", turn.Code, turn.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled ordinary saved request did not finish")
	}

	var proposals, impressions int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_conversation_proposals WHERE simkl_user_id=$1`, 1312).Scan(&proposals); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE simkl_user_id=$1`, 1312).Scan(&impressions); err != nil {
		t.Fatal(err)
	}
	if proposals != 0 || impressions != 0 {
		t.Fatalf("failed/canceled ordinary routes wrote business state: proposals=%d impressions=%d", proposals, impressions)
	}
}

type ordinaryFlowErrorClient struct {
	err   error
	calls int
}

func (c *ordinaryFlowErrorClient) Complete(context.Context, []model.Message) (string, error) {
	c.calls++
	return "", c.err
}

type ordinaryFlowBlockingClient struct{ started chan struct{} }

func (c *ordinaryFlowBlockingClient) Complete(ctx context.Context, _ []model.Message) (string, error) {
	c.started <- struct{}{}
	<-ctx.Done()
	return "", ctx.Err()
}
