//go:build integration

package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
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
	h.config.AIWorkflowsEnabled = true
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

func TestConversationRecommendationImpressionsReplayAndOutliveThreadPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 1041)
	h.conversation = conversation.New(&proposalConversationClient{content: `{"reply":"Try these.","recommendations":[{"key":"c1","reason":"A match."},{"key":"c2","reason":"Another match."},{"key":"c3","reason":"A third match."}]}`})
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery.hasSnapshot = true
	h.discovery.fetchedAt = now
	h.discovery.sections = []discoverySection{
		{Type: "movie", Items: []discoveryItem{}},
		{Type: "show", Items: []discoveryItem{
			{ID: "10410", Type: "show", Title: "Impression Fixture Show"},
			{ID: "10411", Type: "show", Title: "Impression Fixture Show Two"},
			{ID: "10412", Type: "show", Title: "Impression Fixture Show Three"},
		}},
		{Type: "anime", Items: []discoveryItem{}},
	}

	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1041], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	path := "/api/v1/conversation/threads/" + threadID + "/turns"
	body := `{"turn_id":"` + turnID + `","text":"Suggest a show","library_consent":false}`
	turn := conversationThreadHTTP(h, http.MethodPost, path, tokens[1041], body)
	var response conversation.Response
	if turn.Code != http.StatusOK || json.Unmarshal(turn.Body.Bytes(), &response) != nil || len(response.Recommendations) != 3 {
		t.Fatalf("saved conversation recommendation = %d %s", turn.Code, turn.Body.String())
	}
	cardID := response.Recommendations[0].CandidateImpressionID
	for _, recommendation := range response.Recommendations {
		if recommendation.CandidateImpressionID == "" {
			t.Fatalf("saved conversation card missing impression ID: %#v", recommendation)
		}
	}
	replay := conversationThreadHTTP(h, http.MethodPost, path, tokens[1041], body)
	var replayResponse conversation.Response
	if replay.Code != http.StatusOK || json.Unmarshal(replay.Body.Bytes(), &replayResponse) != nil || len(replayResponse.Recommendations) != 3 {
		t.Fatalf("saved conversation replay changed impression ID = %d %s", replay.Code, replay.Body.String())
	}
	for i, recommendation := range response.Recommendations {
		if replayResponse.Recommendations[i].CandidateImpressionID != recommendation.CandidateImpressionID {
			t.Fatalf("saved conversation replay changed card %d impression ID", i)
		}
	}
	if cardID == "" {
		t.Fatal("first chat card impression ID is empty")
	}
	var source, mediaType string
	var simklItemID int64
	if err := db.QueryRow(`SELECT i.source,c.media_type,c.simkl_item_id FROM public.simkl_tonight_impression_cards c JOIN public.simkl_tonight_impressions i ON i.simkl_user_id=c.simkl_user_id AND i.id=c.impression_id WHERE c.simkl_user_id=$1 AND c.id=$2`, 1041, cardID).Scan(&source, &mediaType, &simklItemID); err != nil || source != "chat" || mediaType != "show" || simklItemID != 10410 {
		t.Fatalf("saved chat card impression source/identity = %q %q %d, err %v", source, mediaType, simklItemID, err)
	}
	if removed := conversationThreadHTTP(h, http.MethodDelete, "/api/v1/conversation/threads/"+threadID, tokens[1041], ""); removed.Code != http.StatusNoContent {
		t.Fatalf("delete thread = %d %s", removed.Code, removed.Body.String())
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impression_cards WHERE simkl_user_id=$1 AND impression_id=(SELECT impression_id FROM public.simkl_tonight_impression_cards WHERE simkl_user_id=$1 AND id=$2)`, 1041, cardID).Scan(&simklItemID); err != nil || simklItemID != 3 {
		t.Fatalf("chat impression did not retain exactly the three returned cards after its thread expired: count=%d err=%v", simklItemID, err)
	}

	stateless := conversationRequest(h, tokens[1041], `{"text":"Suggest a show","library_consent":false}`)
	var statelessResponse conversation.Response
	if stateless.Code != http.StatusOK || json.Unmarshal(stateless.Body.Bytes(), &statelessResponse) != nil || len(statelessResponse.Recommendations) != 3 {
		t.Fatalf("stateless conversation impression = %d %s", stateless.Code, stateless.Body.String())
	}
	for _, recommendation := range statelessResponse.Recommendations {
		if recommendation.CandidateImpressionID == "" || recommendation.CandidateImpressionID == cardID {
			t.Fatalf("stateless chat card did not receive a fresh impression ID: %#v", recommendation)
		}
	}
}

func TestConversationThreadStolenLeaseReturnsWinnerResultPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 1043)
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	h.catalogCachePut("conversation:show:fixture catalog collision", []catalogTitle{{ID: "9111", Type: "show", Title: "Fixture Catalog Collision"}}, false, time.Hour)
	h.discovery.hasSnapshot = true
	h.discovery.fetchedAt = time.Now().UTC()
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}

	loserClient := &delayedResultConversationClient{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
		content: `{"reply":"loser reply","recommendations":[{"key":"c1","reason":"Loser reason."}]}`,
	}
	h.conversation = conversation.New(loserClient)
	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1043], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	threadPath := "/api/v1/conversation/threads/" + threadID
	body := `{"turn_id":"` + turnID + `","text":"Add show Fixture Catalog Collision to my watchlist","library_consent":true}`
	loserResult := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		loserResult <- conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1043], body)
	}()
	select {
	case <-loserClient.started:
	case <-time.After(3 * time.Second):
		t.Fatal("losing model run did not start")
	}
	if _, err := db.Exec(`UPDATE public.simkl_conversation_turns SET lease_until=now()-interval '1 second' WHERE simkl_user_id=$1 AND thread_id=$2 AND turn_id=$3 AND state='pending'`, 1043, threadID, turnID); err != nil {
		t.Fatal(err)
	}
	h.conversation = conversation.New(&proposalConversationClient{content: `{"reply":"winner reply","recommendations":[{"key":"c1","reason":"Winner reason."}],"proposal":{"key":"c1"}}`})
	winner := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1043], body)
	var winnerResponse savedConversationTurn
	if winner.Code != http.StatusOK || json.Unmarshal(winner.Body.Bytes(), &winnerResponse) != nil || winnerResponse.State != "completed" || winnerResponse.Reply != "Review the prepared action and confirm if it looks right." || strings.Contains(winner.Body.String(), "winner reply") || winnerResponse.Proposal == nil || len(winnerResponse.Recommendations) != 1 {
		t.Fatalf("winning turn = %d %s", winner.Code, winner.Body.String())
	}
	close(loserClient.release)
	var loserResponse savedConversationTurn
	select {
	case result := <-loserResult:
		if result.Code != http.StatusOK || json.Unmarshal(result.Body.Bytes(), &loserResponse) != nil {
			t.Fatalf("losing turn response = %d %s", result.Code, result.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("losing model run did not finish")
	}
	if loserResponse.State != "completed" || loserResponse.Reply != winnerResponse.Reply || loserResponse.Proposal == nil || loserResponse.Proposal.ID != winnerResponse.Proposal.ID || len(loserResponse.Recommendations) != len(winnerResponse.Recommendations) {
		t.Fatalf("lease loser did not return winner's stored turn: winner=%s loser=%#v", winner.Body.String(), loserResponse)
	}
	for i := range winnerResponse.Recommendations {
		if winnerResponse.Recommendations[i].CandidateImpressionID == "" || loserResponse.Recommendations[i].CandidateImpressionID != winnerResponse.Recommendations[i].CandidateImpressionID || loserResponse.Recommendations[i].Reason != winnerResponse.Recommendations[i].Reason {
			t.Fatalf("lease loser returned noncanonical card: winner=%#v loser=%#v", winnerResponse.Recommendations[i], loserResponse.Recommendations[i])
		}
	}
	var impressionCount int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE simkl_user_id=$1 AND source='chat'`, 1043).Scan(&impressionCount); err != nil || impressionCount != 1 {
		t.Fatalf("lease loser persisted its own cards: impression count=%d err=%v", impressionCount, err)
	}
}

func TestTasteConversationProposalPostgresConsentReplayAndProvenance(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 971, 972)
	h.conversation = conversation.New(&blockingConversationClient{started: make(chan struct{}, 1)})
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=true WHERE simkl_user_id=971`); err != nil {
		t.Fatal(err)
	}
	threadID := uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[971], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	threadPath := "/api/v1/conversation/threads/" + threadID
	turnID := uuid.NewString()
	body := `{"turn_id":"` + turnID + `","text":"Maybe I like mysteries","library_consent":false}`
	turn := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[971], body)
	var result struct {
		State         string            `json:"state"`
		Reply         string            `json:"reply"`
		TasteProposal *tasteProposalDTO `json:"taste_proposal"`
	}
	if turn.Code != http.StatusOK || json.Unmarshal(turn.Body.Bytes(), &result) != nil || result.State != "completed" || result.TasteProposal == nil || result.TasteProposal.Kind != "inferred" || !strings.Contains(result.Reply, "Confirm to save it") {
		t.Fatalf("inferred taste turn = %d %s", turn.Code, turn.Body.String())
	}
	proposalPath := threadPath + "/taste-proposals/" + result.TasteProposal.ID
	if foreign := conversationThreadHTTP(h, http.MethodPost, proposalPath+"/confirm", tokens[972], "{}"); foreign.Code != http.StatusNotFound {
		t.Fatalf("foreign taste proposal = %d %s", foreign.Code, foreign.Body.String())
	}
	confirmed := conversationThreadHTTP(h, http.MethodPost, proposalPath+"/confirm", tokens[971], "{}")
	if confirmed.Code != http.StatusOK || !strings.Contains(confirmed.Body.String(), `"state":"saved"`) {
		t.Fatalf("confirm taste proposal = %d %s", confirmed.Code, confirmed.Body.String())
	}
	var saved int
	var source string
	var confidence float64
	if err := db.QueryRow(`SELECT count(*),min(source),min(confidence) FROM public.simkl_taste_preferences WHERE simkl_user_id=971 AND value='mysteries'`).Scan(&saved, &source, &confidence); err != nil || saved != 1 || source != "confirmed_inference" || confidence != 0.7 {
		t.Fatalf("confirmed inference = count %d source %q confidence %v err %v", saved, source, confidence, err)
	}
	replay := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[971], body)
	if replay.Code != http.StatusOK || strings.Contains(replay.Body.String(), `"taste_proposal"`) {
		t.Fatalf("confirmed turn replay projected consumed proposal = %d %s", replay.Code, replay.Body.String())
	}
	if disabled, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=false WHERE simkl_user_id=971`); err != nil {
		t.Fatal(err)
	} else if rows, _ := disabled.RowsAffected(); rows != 1 {
		t.Fatal("member consent row missing")
	}
	disabledTurn := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[971], `{"turn_id":"`+uuid.NewString()+`","text":"I love slow mysteries","library_consent":false}`)
	if disabledTurn.Code != http.StatusOK || strings.Contains(disabledTurn.Body.String(), `"taste_proposal"`) || !strings.Contains(disabledTurn.Body.String(), "Taste Memory is off") {
		t.Fatalf("disabled taste statement = %d %s", disabledTurn.Code, disabledTurn.Body.String())
	}
}

func TestTasteCorrectionPostgresMergesDestinationAndRejectsStaleSource(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 1011, 1012, 1013)
	h.conversation = conversation.New(&blockingConversationClient{started: make(chan struct{}, 1)})
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	for _, userID := range []int64{1011, 1012, 1013} {
		if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=true WHERE simkl_user_id=$1`, userID); err != nil {
			t.Fatal(err)
		}
	}

	checkCorrection := func(userID int64, destinationPolarity string, removeSource bool) {
		t.Helper()
		sourceID, destinationID := uuid.NewString(), uuid.NewString()
		if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source) VALUES($1,$2,$2,'all','genre','mysteries','like','user_explicit')`, sourceID, userID); err != nil {
			t.Fatal(err)
		}
		if destinationPolarity != "" {
			if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source) VALUES($1,$2,$2,'all','genre','fair-play mysteries',$3,'user_explicit')`, destinationID, userID, destinationPolarity); err != nil {
				t.Fatal(err)
			}
		}
		threadID := uuid.NewString()
		if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[userID], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
			t.Fatalf("create correction thread = %d %s", created.Code, created.Body.String())
		}
		threadPath := "/api/v1/conversation/threads/" + threadID
		turnID := uuid.NewString()
		turn := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[userID], `{"turn_id":"`+turnID+`","text":"I like mysteries, but I prefer fair-play mysteries","library_consent":false}`)
		var result struct {
			TasteProposal *tasteProposalDTO `json:"taste_proposal"`
		}
		if turn.Code != http.StatusOK || json.Unmarshal(turn.Body.Bytes(), &result) != nil || result.TasteProposal == nil || result.TasteProposal.Kind != "correction" || result.TasteProposal.PreviousValue == nil || *result.TasteProposal.PreviousValue != "mysteries" {
			t.Fatalf("correction proposal = %d %s", turn.Code, turn.Body.String())
		}
		if removeSource {
			if _, err := db.Exec(`DELETE FROM public.simkl_taste_preferences WHERE id=$1`, sourceID); err != nil {
				t.Fatal(err)
			}
		}
		confirm := conversationThreadHTTP(h, http.MethodPost, threadPath+"/taste-proposals/"+result.TasteProposal.ID+"/confirm", tokens[userID], "{}")
		if removeSource {
			if confirm.Code != http.StatusConflict || !strings.Contains(confirm.Body.String(), "taste_preference_stale") {
				t.Fatalf("stale correction = %d %s", confirm.Code, confirm.Body.String())
			}
			var destinationCount int
			if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=$1 AND value='fair-play mysteries'`, userID).Scan(&destinationCount); err != nil || destinationCount != 0 {
				t.Fatalf("stale correction wrote destination count=%d err=%v", destinationCount, err)
			}
			return
		}
		if confirm.Code != http.StatusOK || !strings.Contains(confirm.Body.String(), `"state":"saved"`) {
			t.Fatalf("confirm correction = %d %s", confirm.Code, confirm.Body.String())
		}
		var count int
		var gotID, polarity, source string
		if err := db.QueryRow(`SELECT count(*),min(id::text),min(polarity),min(source) FROM public.simkl_taste_preferences WHERE simkl_user_id=$1 AND value IN ('mysteries','fair-play mysteries')`, userID).Scan(&count, &gotID, &polarity, &source); err != nil || count != 1 || gotID != destinationID || polarity != "like" || source != "user_correction" {
			t.Fatalf("merged correction count=%d id=%q polarity=%q source=%q err=%v", count, gotID, polarity, source, err)
		}
	}

	checkCorrection(1011, "like", false)
	checkCorrection(1012, "avoid", false)
	checkCorrection(1013, "", true)
}

func TestConversationProposalPostgresPersistScopeAndCancel(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 961, 962)
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery.hasSnapshot = true
	h.discovery.fetchedAt = now
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	h.catalogCachePut("conversation:show:fixture catalog collision", []catalogTitle{{ID: "9111", Type: "show", Title: "Fixture Catalog Collision"}}, false, time.Hour)
	h.conversation = conversation.New(&proposalConversationClient{content: `{"reply":"I can add it.","recommendations":[]}`})
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[961], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	threadPath := "/api/v1/conversation/threads/" + threadID
	body := `{"turn_id":"` + turnID + `","text":"Add show Fixture Catalog Collision to my watchlist","library_consent":true}`
	turn := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[961], body)
	if turn.Code != http.StatusOK || !strings.Contains(turn.Body.String(), `"proposal":{"id"`) || !strings.Contains(turn.Body.String(), `I can add Fixture Catalog Collision to your Watchlist after you confirm.`) {
		t.Fatalf("turn proposal = %d %s", turn.Code, turn.Body.String())
	}
	var created struct {
		Proposal *conversationProposalDTO `json:"proposal"`
	}
	if err := json.Unmarshal(turn.Body.Bytes(), &created); err != nil || created.Proposal == nil || created.Proposal.Target.ID != "9111" || created.Proposal.State != "pending" {
		t.Fatalf("proposal DTO = %#v err=%v", created, err)
	}
	proposalPath := threadPath + "/proposals/" + created.Proposal.ID
	if foreign := conversationThreadHTTP(h, http.MethodGet, "/api/v1/conversation/threads/"+threadID+"/proposals/"+created.Proposal.ID, tokens[962], ""); foreign.Code != http.StatusNotFound {
		t.Fatalf("foreign proposal = %d %s", foreign.Code, foreign.Body.String())
	}
	read := conversationThreadHTTP(h, http.MethodGet, proposalPath, tokens[961], "")
	if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), `"state":"pending"`) {
		t.Fatalf("proposal read = %d %s", read.Code, read.Body.String())
	}
	detail := conversationThreadHTTP(h, http.MethodGet, threadPath, tokens[961], "")
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), `"proposal":{"id":"`+created.Proposal.ID+`"`) {
		t.Fatalf("thread proposal restore = %d %s", detail.Code, detail.Body.String())
	}
	canceled := conversationThreadHTTP(h, http.MethodPost, proposalPath+"/cancel", tokens[961], "{}")
	if canceled.Code != http.StatusOK || !strings.Contains(canceled.Body.String(), `"state":"canceled"`) {
		t.Fatalf("proposal cancel = %d %s", canceled.Code, canceled.Body.String())
	}
	replay := conversationThreadHTTP(h, http.MethodPost, proposalPath+"/confirm", tokens[961], "{}")
	if replay.Code != http.StatusOK || !strings.Contains(replay.Body.String(), `"state":"canceled"`) {
		t.Fatalf("canceled proposal confirm = %d %s", replay.Code, replay.Body.String())
	}
}

func TestConversationThreadEpisodeProposalLoadsPersistedNextUpPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 966)
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status,next_watch_marker,next_watch_state,next_watch_title,next_watch_season,next_watch_number,next_watch_numbering,next_watch_air_date) VALUES($1,'show',9160,'Slice Sixteen Fixture Show','watching','S02E04','ready','The Proposal Episode',2,4,'season','2026-01-05')`, 966); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery.hasSnapshot = true
	h.discovery.fetchedAt = now
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	h.catalogCachePut("conversation:show:slice sixteen fixture show", []catalogTitle{{ID: "9160", Type: "show", Title: "Slice Sixteen Fixture Show"}}, false, time.Hour)
	h.conversation = conversation.New(&proposalConversationClient{content: `{"reply":"I can mark The Proposal Episode watched.","recommendations":[],"proposal":{"key":"c1"}}`})
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[966], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	path := "/api/v1/conversation/threads/" + threadID + "/turns"
	body := `{"turn_id":"` + turnID + `","text":"Mark the show Slice Sixteen Fixture Show S2E4 watched","library_consent":true}`
	response := conversationThreadHTTP(h, http.MethodPost, path, tokens[966], body)
	var result struct {
		Proposal *conversationProposalDTO `json:"proposal"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Proposal == nil {
		t.Fatalf("episode proposal from saved Next Up = %d %s", response.Code, response.Body.String())
	}
	proposal := result.Proposal
	if proposal.Action != "episode_watched" || proposal.Target.ID != "9160" || proposal.Target.Numbering != "season" || proposal.Target.Season == nil || *proposal.Target.Season != 2 || proposal.Target.Number != 4 || proposal.Target.EpisodeTitle != "The Proposal Episode" {
		t.Fatalf("episode proposal target = %#v", proposal)
	}
	public := libraryRequest(h, http.MethodGet, "/api/v1/library", tokens[966])
	if public.Code != http.StatusOK || strings.Contains(public.Body.String(), "next_watch_") || strings.Contains(public.Body.String(), "next_to_watch") {
		t.Fatalf("internal next-up metadata leaked into public library DTO: %d %s", public.Code, public.Body.String())
	}
}

func TestConversationContextEpisodeProposalRequiresUniqueConsentedReadyTargetPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 981, 982, 983)
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status,next_watch_marker,next_watch_state,next_watch_title,next_watch_season,next_watch_number,next_watch_numbering,next_watch_air_date) VALUES
		(981,'show',9181,'Unique Ready Show','watching','S02E04','ready','The Unique Episode',2,4,'season','2026-01-05'),
		(982,'show',9182,'First Ready Show','watching','S01E02','ready','The First Episode',1,2,'season','2026-01-06'),
		(982,'anime',9183,'Second Ready Anime','watching','E07','ready','The Seventh Episode',NULL,7,'absolute','2026-01-07'),
		(983,'show',9184,'No Consent Show','watching','S03E01','ready','The First Episode',3,1,'season','2026-01-08')`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.conversation = conversation.New(&proposalConversationClient{content: `{"reply":"I can mark the next episode watched.","recommendations":[],"proposal":{"key":"c1"}}`})
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true

	run := func(userID int64, consent bool, text string) *httptest.ResponseRecorder {
		threadID, turnID := uuid.NewString(), uuid.NewString()
		if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[userID], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
			t.Fatalf("create thread for %d = %d %s", userID, created.Code, created.Body.String())
		}
		body := `{"turn_id":"` + turnID + `","text":"` + text + `","library_consent":` + strconv.FormatBool(consent) + `}`
		return conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads/"+threadID+"/turns", tokens[userID], body)
	}

	// The unique exact library target is still actionable when Trending is unavailable.
	h.discovery.retryAt = now.Add(time.Minute)
	for _, text := range []string{"Mark the next episode watched", "Mark this episode watched"} {
		unique := run(981, true, text)
		var uniqueResult struct {
			Proposal *conversationProposalDTO `json:"proposal"`
		}
		if unique.Code != http.StatusOK || json.Unmarshal(unique.Body.Bytes(), &uniqueResult) != nil || uniqueResult.Proposal == nil {
			t.Fatalf("%s with unavailable discovery = %d %s", text, unique.Code, unique.Body.String())
		}
		proposal := uniqueResult.Proposal
		if proposal.Action != "episode_watched" || proposal.Target.ID != "9181" || proposal.Target.Type != "show" || proposal.Target.Season == nil || *proposal.Target.Season != 2 || proposal.Target.Number != 4 || proposal.Target.EpisodeTitle != "The Unique Episode" {
			t.Fatalf("context episode proposal target = %#v", proposal.Target)
		}
	}

	// Ambiguous ready projections and missing consent never produce an action proposal.
	h.discovery.retryAt = time.Time{}
	h.discovery.hasSnapshot = true
	h.discovery.fetchedAt = now
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	for _, test := range []struct {
		name    string
		userID  int64
		consent bool
	}{
		{name: "ambiguous", userID: 982, consent: true},
		{name: "without consent", userID: 983},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := run(test.userID, test.consent, "Mark the next episode watched")
			if response.Code != http.StatusOK || strings.Contains(response.Body.String(), `"proposal":{"id"`) {
				t.Fatalf("context episode created a proposal without a unique consented target = %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestConversationProposalClaimCrashGapRecoversOperationPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 971)
	fixture.updateAccount(971, "", 0)
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery.hasSnapshot = true
	h.discovery.fetchedAt = now
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	h.catalogCachePut("conversation:show:fixture catalog collision", []catalogTitle{{ID: "9111", Type: "show", Title: "Fixture Catalog Collision"}}, false, time.Hour)
	h.conversation = conversation.New(&proposalConversationClient{content: `{"reply":"I can add it.","recommendations":[],"proposal":{"key":"c1"}}`})
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[971], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	threadPath := "/api/v1/conversation/threads/" + threadID
	turn := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[971], `{"turn_id":"`+turnID+`","text":"Add show Fixture Catalog Collision to my watchlist","library_consent":true}`)
	var created struct {
		Proposal *conversationProposalDTO `json:"proposal"`
	}
	if turn.Code != http.StatusOK || json.Unmarshal(turn.Body.Bytes(), &created) != nil || created.Proposal == nil {
		t.Fatalf("create proposal = %d %s", turn.Code, turn.Body.String())
	}
	proposalID, operationID := uuid.MustParse(created.Proposal.ID), uuid.NewString()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	reservedID, newlyReserved, err := reserveConversationProposalOperation(context.Background(), tx, 971, *created.Proposal, operationID)
	if err != nil || !newlyReserved || reservedID.String() != operationID {
		_ = tx.Rollback()
		t.Fatalf("reserve before simulated crash = %s, new=%v, err=%v", reservedID, newlyReserved, err)
	}
	if _, err := tx.Exec(`UPDATE public.simkl_conversation_proposals SET state='claimed',operation_id=$1 WHERE simkl_user_id=971 AND thread_id=$2 AND id=$3 AND state='pending'`, operationID, threadID, proposalID); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var opCount int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_watchlist_operations WHERE id=$1 AND simkl_user_id=971`, operationID).Scan(&opCount); err != nil || opCount != 1 {
		t.Fatalf("durable operation reservation count=%d err=%v", opCount, err)
	}
	path := threadPath + "/proposals/" + proposalID.String() + "/confirm"
	responses := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i := range responses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			responses[i] = conversationThreadHTTP(h, http.MethodPost, path, tokens[971], "{}")
		}(i)
	}
	wg.Wait()
	for _, response := range responses {
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"state":"uncertain"`) || !strings.Contains(response.Body.String(), `"operation_id":"`+operationID+`"`) {
			t.Fatalf("post-crash concurrent proposal confirm should verify reserved operation: %d %s", response.Code, response.Body.String())
		}
	}
	if got := fixture.counts(971); got["add-to-list"] != 0 || got["all-items/shows"] != 2 {
		t.Fatalf("recovery replay should verify without repeating the write: %v", got)
	}
}

type proposalConversationClient struct{ content string }

func (c *proposalConversationClient) Complete(context.Context, []model.Message) (string, error) {
	return c.content, nil
}

type delayedResultConversationClient struct {
	started chan struct{}
	release chan struct{}
	content string
}

func (c *delayedResultConversationClient) Complete(ctx context.Context, _ []model.Message) (string, error) {
	c.started <- struct{}{}
	select {
	case <-c.release:
		return c.content, nil
	case <-ctx.Done():
		return "", ctx.Err()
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
		if len(parts) >= 7 && parts[5] == "proposals" {
			rctx.URLParams.Add("proposalID", parts[6])
		}
		if len(parts) >= 7 && parts[5] == "taste-proposals" {
			rctx.URLParams.Add("proposalID", parts[6])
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
	case strings.Contains(path, "/proposals/") && strings.HasSuffix(path, "/cancel"):
		h.CancelConversationProposal(w, r)
	case strings.Contains(path, "/taste-proposals/") && strings.HasSuffix(path, "/cancel"):
		h.CancelTasteProposal(w, r)
	case strings.HasSuffix(path, "/cancel"):
		h.CancelConversationThreadTurn(w, r)
	case strings.HasSuffix(path, "/turns"):
		h.ConversationThreadTurn(w, r)
	case strings.Contains(path, "/proposals/") && method == http.MethodGet:
		h.GetConversationProposal(w, r)
	case strings.HasSuffix(path, "/confirm"):
		if strings.Contains(path, "/taste-proposals/") {
			h.ConfirmTasteProposal(w, r)
		} else {
			h.ConfirmConversationProposal(w, r)
		}
	case strings.HasSuffix(path, "/verify"):
		h.VerifyConversationProposal(w, r)
	case strings.HasSuffix(path, "/retry"):
		h.RetryConversationProposal(w, r)
	case method == http.MethodDelete:
		h.DeleteConversationThread(w, r)
	case method == http.MethodGet:
		h.GetConversationThread(w, r)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
	return w
}
