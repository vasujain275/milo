//go:build integration

package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestRecommendationFeedbackPostgresReplayScopeAndUniqueness(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 951, 952)
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	parentID, candidateID := uuid.New(), uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,expires_at)
VALUES($1,951,951,$2,decode(repeat('ab',32),'hex'),'{"together":true}','{}',false,'tonight',$3)`, parentID, uuid.New(), now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,951,$2,'movie',42,0,'{}')`, candidateID, parentID); err != nil {
		t.Fatal(err)
	}
	requestID := uuid.New()
	body := `{"request_id":"` + requestID.String() + `","candidate_impression_id":"` + candidateID.String() + `","media_type":"movie","simkl_item_id":"42","action":"loved"}`
	first := sendRecommendationFeedback(h, tokens[951], body)
	if first.Code != http.StatusOK {
		t.Fatalf("submit feedback = %d %s", first.Code, first.Body.String())
	}
	var response recommendationFeedbackResponse
	if err := json.Unmarshal(first.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Scope != "group_session" || response.Action != "loved" || response.RequestID != requestID.String() || response.CandidateImpressionID != candidateID.String() || response.ExpiresAt.Sub(now.Add(24*time.Hour)) > time.Second || response.ExpiresAt.Before(now.Add(24*time.Hour).Add(-time.Second)) {
		t.Fatalf("initial response = %#v, expected group scope and 24-hour cap", response)
	}
	replay := sendRecommendationFeedback(h, tokens[951], body)
	if replay.Code != http.StatusOK || replay.Body.String() != first.Body.String() {
		t.Fatalf("replay differs: first=%d %s replay=%d %s", first.Code, first.Body.String(), replay.Code, replay.Body.String())
	}
	conflict := sendRecommendationFeedback(h, tokens[951], strings.Replace(body, `"loved"`, `"not_tonight"`, 1))
	if conflict.Code != http.StatusConflict || !strings.Contains(conflict.Body.String(), `"feedback_request_conflict"`) {
		t.Fatalf("same request with changed payload = %d %s", conflict.Code, conflict.Body.String())
	}
	secondRequest := uuid.NewString()
	duplicate := sendRecommendationFeedback(h, tokens[951], strings.Replace(body, requestID.String(), secondRequest, 1))
	if duplicate.Code != http.StatusConflict || !strings.Contains(duplicate.Body.String(), `"feedback_already_exists"`) {
		t.Fatalf("fresh request for active card = %d %s", duplicate.Code, duplicate.Body.String())
	}
	foreign := sendRecommendationFeedback(h, tokens[952], body)
	if foreign.Code != http.StatusNotFound || !strings.Contains(foreign.Body.String(), `"feedback_impression_not_found"`) {
		t.Fatalf("foreign impression = %d %s", foreign.Code, foreign.Body.String())
	}
	mismatchBody := strings.Replace(body, requestID.String(), uuid.NewString(), 1)
	mismatch := sendRecommendationFeedback(h, tokens[951], strings.Replace(mismatchBody, `"movie"`, `"show"`, 1))
	if mismatch.Code != http.StatusNotFound || !strings.Contains(mismatch.Body.String(), `"feedback_impression_not_found"`) {
		t.Fatalf("typed mismatch = %d %s", mismatch.Code, mismatch.Body.String())
	}
	if _, err := db.Exec(`DELETE FROM public.simkl_tonight_impressions WHERE id=$1`, parentID); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_recommendation_feedback WHERE simkl_user_id=951 AND request_id=$1`, requestID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("parent impression deletion left %d feedback rows", remaining)
	}
}

func TestRecommendationFeedbackPostgresExpiryCleanupAndConcurrentCardClaim(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 953)
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	parentID := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,expires_at)
VALUES($1,953,953,$2,decode(repeat('ab',32),'hex'),'{}','{}',false,'discover',$3)`, parentID, uuid.New(), now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	staleCard, raceCard := uuid.New(), uuid.New()
	for i, candidateID := range []uuid.UUID{staleCard, raceCard} {
		if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,953,$2,'show',$3,$4,'{}')`, candidateID, parentID, 80+i, i); err != nil {
			t.Fatal(err)
		}
	}
	staleRequestID := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_recommendation_feedback
(simkl_user_id,request_id,candidate_impression_id,media_type,simkl_item_id,action,scope,expires_at)
VALUES(953,$1,$2,'show',80,'loved','solo',now()-interval '1 second')`, staleRequestID, staleCard); err != nil {
		t.Fatal(err)
	}
	notTonightID := uuid.NewString()
	body := `{"request_id":"` + notTonightID + `","candidate_impression_id":"` + staleCard.String() + `","media_type":"show","simkl_item_id":"80","action":"not_tonight"}`
	result := sendRecommendationFeedback(h, tokens[953], body)
	var response recommendationFeedbackResponse
	if result.Code != http.StatusOK || json.Unmarshal(result.Body.Bytes(), &response) != nil {
		t.Fatalf("submit after expired row = %d %s", result.Code, result.Body.String())
	}
	if response.Scope != "solo" || response.ExpiresAt.Before(now.Add(24*time.Hour).Add(-time.Second)) || response.ExpiresAt.After(now.Add(24*time.Hour).Add(time.Second)) {
		t.Fatalf("not-tonight response = %#v, expected solo 24-hour expiry", response)
	}
	var staleCount int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_recommendation_feedback WHERE simkl_user_id=953 AND request_id=$1`, staleRequestID).Scan(&staleCount); err != nil || staleCount != 0 {
		t.Fatalf("expired feedback remains: count=%d err=%v", staleCount, err)
	}
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			requestBody := `{"request_id":"` + uuid.NewString() + `","candidate_impression_id":"` + raceCard.String() + `","media_type":"show","simkl_item_id":"81","action":"loved"}`
			statuses <- sendRecommendationFeedback(h, tokens[953], requestBody).Code
		}()
	}
	wg.Wait()
	close(statuses)
	accepted, rejected := 0, 0
	for status := range statuses {
		if status == http.StatusOK {
			accepted++
		} else if status == http.StatusConflict {
			rejected++
		} else {
			t.Fatalf("concurrent feedback status = %d, want 200 or 409", status)
		}
	}
	if accepted != 1 || rejected != 1 {
		t.Fatalf("concurrent card claims accepted/rejected=%d/%d, want 1/1", accepted, rejected)
	}
}

func TestRecommendationFeedbackRankingSignalsAreOwnerScopedAndCurrent(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	_, _ = libraryTestHandler(t, db, fixture, 951, 952)
	now := time.Now().UTC().Truncate(time.Microsecond)
	type row struct {
		owner   int64
		item    int64
		action  string
		scope   string
		updated time.Time
		expires time.Time
	}
	rows := []row{
		{951, 42, "loved", "solo", now.Add(-time.Hour), now.Add(24 * time.Hour)},
		{951, 42, "not_for_me", "solo", now.Add(-time.Minute), now.Add(24 * time.Hour)},
		{951, 43, "loved", "group_session", now, now.Add(24 * time.Hour)},
		{951, 44, "loved", "solo", now, now.Add(-time.Second)},
		{952, 45, "loved", "solo", now, now.Add(24 * time.Hour)},
	}
	for _, feedback := range rows {
		owner := feedback.owner
		parentID := uuid.New()
		if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,expires_at)
		VALUES($1,$2,$2,$3,decode(repeat('ac',32),'hex'),'{}','{}',false,'tonight',$4)`, parentID, owner, uuid.New(), now.Add(30*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
		cardID := uuid.New()
		if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,$2,$3,'movie',$4,0,'{}')`, cardID, owner, parentID, feedback.item); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO public.simkl_recommendation_feedback
(simkl_user_id,request_id,candidate_impression_id,media_type,simkl_item_id,action,scope,updated_at,expires_at)
VALUES($1,$2,$3,'movie',$4,$5,$6,$7,$8)`, owner, uuid.New(), cardID, feedback.item, feedback.action, feedback.scope, feedback.updated, feedback.expires); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	got, err := loadDirectFeedbackSignals(context.Background(), tx, 951, now)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []directFeedbackSignal{{MediaType: "movie", ItemID: 42, Action: "not_for_me"}}) {
		t.Fatalf("active solo feedback for owner 951 = %#v", got)
	}
	other, err := loadDirectFeedbackSignals(context.Background(), tx, 952, now)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(other, []directFeedbackSignal{{MediaType: "movie", ItemID: 45, Action: "loved"}}) {
		t.Fatalf("active solo feedback for owner 952 = %#v", other)
	}
	if _, err := db.Exec(`UPDATE public.simkl_recommendation_feedback SET action='not_tonight',updated_at=$1 WHERE simkl_user_id=951 AND simkl_item_id=42 AND action='not_for_me'`, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	afterRevision, err := loadDirectFeedbackSignals(context.Background(), tx, 951, now)
	if err != nil || len(afterRevision) != 1 || afterRevision[0].Action != "loved" {
		t.Fatalf("feedback signal after revising latest row to not_tonight = %#v, %v", afterRevision, err)
	}
	if _, err := db.Exec(`DELETE FROM public.simkl_recommendation_feedback WHERE simkl_user_id=951 AND simkl_item_id=42 AND action='not_tonight'`); err != nil {
		t.Fatal(err)
	}
	afterDelete, err := loadDirectFeedbackSignals(context.Background(), tx, 951, now)
	if err != nil || len(afterDelete) != 1 || afterDelete[0].Action != "loved" {
		t.Fatalf("older independent feedback signal after deleting revised row = %#v, %v", afterDelete, err)
	}
}

func TestRecommendationsFreshResponseReflectsFeedbackRevision(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), RecommendationRankerEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 956)
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	h.discovery.sections = recommendationFixture().Sections
	first := recommendationsRequest(h, tokens[956])
	var before recommendationsResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &before) != nil {
		t.Fatalf("initial Discover request = %d %s", first.Code, first.Body.String())
	}
	var card *recommendationItem
	for i := range before.Items {
		if before.Items[i].Type == "movie" && before.Items[i].ID == "42" {
			card = &before.Items[i]
			break
		}
	}
	if card == nil {
		t.Fatalf("fixture did not recommend movie:42: %#v", before.Items)
	}
	candidateID, err := uuid.Parse(card.CandidateImpressionID)
	if err != nil {
		t.Fatalf("candidate impression id = %q: %v", card.CandidateImpressionID, err)
	}
	postBody := `{"request_id":"` + uuid.NewString() + `","candidate_impression_id":"` + candidateID.String() + `","media_type":"movie","simkl_item_id":"42","action":"not_for_me"}`
	if posted := sendRecommendationFeedback(h, tokens[956], postBody); posted.Code != http.StatusOK {
		t.Fatalf("submit direct feedback = %d %s", posted.Code, posted.Body.String())
	}
	fresh := recommendationsRequest(h, tokens[956])
	var suppressed recommendationsResponse
	if fresh.Code != http.StatusOK || json.Unmarshal(fresh.Body.Bytes(), &suppressed) != nil {
		t.Fatalf("fresh Discover request after feedback = %d %s", fresh.Code, fresh.Body.String())
	}
	for _, item := range suppressed.Items {
		if item.Type == "movie" && item.ID == "42" {
			t.Fatalf("fresh response kept exact disliked title: %#v", item)
		}
	}
	revision := `{"request_id":"` + uuid.NewString() + `","media_type":"movie","simkl_item_id":"42","action":"not_tonight"}`
	if revised := sendRecommendationFeedbackMutation(h, tokens[956], http.MethodPut, candidateID, revision); revised.Code != http.StatusOK {
		t.Fatalf("revise direct feedback = %d %s", revised.Code, revised.Body.String())
	}
	refreshed := recommendationsRequest(h, tokens[956])
	var afterRevision recommendationsResponse
	if refreshed.Code != http.StatusOK || json.Unmarshal(refreshed.Body.Bytes(), &afterRevision) != nil {
		t.Fatalf("fresh Discover request after revision = %d %s", refreshed.Code, refreshed.Body.String())
	}
	for _, item := range afterRevision.Items {
		if item.Type == "movie" && item.ID == "42" {
			return
		}
	}
	t.Fatalf("revised not_tonight row continued suppressing exact title: %#v", afterRevision.Items)
}

func TestRecommendationFeedbackPostgresReadReviseDeleteAndExactRetries(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 954, 955)
	providerCounts := fixture.counts(954)
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	parentID, candidateID := uuid.New(), uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,expires_at)
VALUES($1,954,954,$2,decode(repeat('cd',32),'hex'),'{}','{}',false,'discover',$3)`, parentID, uuid.New(), now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,954,$2,'movie',84,0,'{}')`, candidateID, parentID); err != nil {
		t.Fatal(err)
	}
	postID := uuid.New()
	postBody := `{"request_id":"` + postID.String() + `","candidate_impression_id":"` + candidateID.String() + `","media_type":"movie","simkl_item_id":"84","action":"not_tonight"}`
	created := sendRecommendationFeedback(h, tokens[954], postBody)
	if created.Code != http.StatusOK {
		t.Fatalf("initial feedback = %d %s", created.Code, created.Body.String())
	}
	var initial recommendationFeedbackResponse
	if err := json.Unmarshal(created.Body.Bytes(), &initial); err != nil {
		t.Fatal(err)
	}
	if initial.ExpiresAt.Before(now.Add(24*time.Hour).Add(-time.Second)) || initial.ExpiresAt.After(now.Add(24*time.Hour).Add(time.Second)) {
		t.Fatalf("initial not-tonight expiry = %s, want 24 hours", initial.ExpiresAt)
	}

	readPath := "/api/v1/recommendations/feedback/" + candidateID.String() + "?media_type=movie&simkl_item_id=84"
	read := sendRecommendationFeedbackRead(h, tokens[954], readPath)
	var current feedbackReadResponse
	if read.Code != http.StatusOK || json.Unmarshal(read.Body.Bytes(), &current) != nil || current.Action != "not_tonight" || current.UpdatedAt.IsZero() || current.CandidateImpressionID != candidateID.String() || current.SimklItemID != "84" {
		t.Fatalf("read feedback = %d %s parsed=%#v", read.Code, read.Body.String(), current)
	}
	if got := sendRecommendationFeedbackRead(h, tokens[955], readPath); got.Code != http.StatusNotFound {
		t.Fatalf("foreign read = %d %s, want 404", got.Code, got.Body.String())
	}
	foreignPut := sendRecommendationFeedbackMutation(h, tokens[955], http.MethodPut, candidateID, `{"request_id":"`+uuid.NewString()+`","media_type":"movie","simkl_item_id":"84","action":"loved"}`)
	if foreignPut.Code != http.StatusNotFound {
		t.Fatalf("foreign revision = %d %s, want 404", foreignPut.Code, foreignPut.Body.String())
	}
	foreignDelete := sendRecommendationFeedbackMutation(h, tokens[955], http.MethodDelete, candidateID, `{"request_id":"`+uuid.NewString()+`","media_type":"movie","simkl_item_id":"84"}`)
	if foreignDelete.Code != http.StatusNotFound {
		t.Fatalf("foreign delete = %d %s, want 404", foreignDelete.Code, foreignDelete.Body.String())
	}
	if got := sendRecommendationFeedbackRead(h, tokens[954], "/api/v1/recommendations/feedback/"+candidateID.String()+"?media_type=show&simkl_item_id=84"); got.Code != http.StatusNotFound {
		t.Fatalf("typed read mismatch = %d %s, want 404", got.Code, got.Body.String())
	}

	reviseID := uuid.New()
	revisionTime := now.Add(123456789 * time.Nanosecond)
	h.now = func() time.Time { return revisionTime }
	reviseBody := `{"request_id":"` + reviseID.String() + `","media_type":"movie","simkl_item_id":"84","action":"loved"}`
	revised := sendRecommendationFeedbackMutation(h, tokens[954], http.MethodPut, candidateID, reviseBody)
	if revised.Code != http.StatusOK {
		t.Fatalf("revise feedback = %d %s", revised.Code, revised.Body.String())
	}
	var revision feedbackRevisionResponse
	if err := json.Unmarshal(revised.Body.Bytes(), &revision); err != nil {
		t.Fatal(err)
	}
	if revision.Action != "loved" || revision.Scope != "solo" || revision.ExpiresAt.Before(now.Add(29*24*time.Hour)) {
		t.Fatalf("revision = %#v; expected parent expiry reset", revision)
	}
	if revisionTime.Nanosecond()%1000 == 0 {
		t.Fatal("test clock must have sub-microsecond precision to exercise PostgreSQL timestamp normalization")
	}
	if replay := sendRecommendationFeedbackMutation(h, tokens[954], http.MethodPut, candidateID, reviseBody); replay.Code != revised.Code || replay.Body.String() != revised.Body.String() {
		t.Fatalf("revision replay differs: first=%s replay=%s", revised.Body.String(), replay.Body.String())
	}
	conflictingRevision := sendRecommendationFeedbackMutation(h, tokens[954], http.MethodPut, candidateID, strings.Replace(reviseBody, `"loved"`, `"not_for_me"`, 1))
	if conflictingRevision.Code != http.StatusConflict {
		t.Fatalf("changed revision replay = %d %s, want 409", conflictingRevision.Code, conflictingRevision.Body.String())
	}
	if got := sendRecommendationFeedback(h, tokens[954], postBody); got.Code != created.Code || got.Body.String() != created.Body.String() {
		t.Fatalf("original POST retry after revision differs: first=%s replay=%s", created.Body.String(), got.Body.String())
	}
	read = sendRecommendationFeedbackRead(h, tokens[954], readPath)
	if read.Code != http.StatusOK || json.Unmarshal(read.Body.Bytes(), &current) != nil || current.Action != "loved" || !revision.UpdatedAt.Equal(current.UpdatedAt) || !revision.ExpiresAt.Equal(current.ExpiresAt) {
		t.Fatalf("read after revision = %d %s", read.Code, read.Body.String())
	}

	deleteID := uuid.New()
	deleteBody := `{"request_id":"` + deleteID.String() + `","media_type":"movie","simkl_item_id":"84"}`
	deleted := sendRecommendationFeedbackMutation(h, tokens[954], http.MethodDelete, candidateID, deleteBody)
	if deleted.Code != http.StatusNoContent || deleted.Body.Len() != 0 {
		t.Fatalf("delete feedback = %d body=%q, want empty 204", deleted.Code, deleted.Body.String())
	}
	if replay := sendRecommendationFeedbackMutation(h, tokens[954], http.MethodDelete, candidateID, deleteBody); replay.Code != http.StatusNoContent || replay.Body.Len() != 0 {
		t.Fatalf("delete retry = %d body=%q, want empty 204", replay.Code, replay.Body.String())
	}
	if got := sendRecommendationFeedbackRead(h, tokens[954], readPath); got.Code != http.StatusNotFound {
		t.Fatalf("read after delete = %d %s, want 404", got.Code, got.Body.String())
	}
	if got := sendRecommendationFeedback(h, tokens[954], postBody); got.Code != created.Code || got.Body.String() != created.Body.String() {
		t.Fatalf("original POST retry after delete differs: first=%s replay=%s", created.Body.String(), got.Body.String())
	}
	var active, receipts int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_recommendation_feedback WHERE simkl_user_id=954 AND candidate_impression_id=$1`, candidateID).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_recommendation_feedback_requests WHERE simkl_user_id=954 AND candidate_impression_id=$1`, candidateID).Scan(&receipts); err != nil {
		t.Fatal(err)
	}
	if active != 0 || receipts != 3 {
		t.Fatalf("after delete active=%d receipts=%d, want 0 active and POST/revise/delete receipts", active, receipts)
	}
	if !reflect.DeepEqual(fixture.counts(954), providerCounts) {
		t.Fatalf("feedback routes called SIMKL fixture: before=%v after=%v", providerCounts, fixture.counts(954))
	}

	// A pre-migration active row has no POST receipt; first revision must snapshot
	// its original response so the old request cannot resurrect it.
	legacyParent, legacyCard, legacyPostID := uuid.New(), uuid.New(), uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,expires_at)
VALUES($1,954,$2,$3,decode(repeat('ef',32),'hex'),'{}','{}',false,'discover',$4)`, legacyParent, 954, uuid.New(), now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,954,$2,'show',85,0,'{}')`, legacyCard, legacyParent); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_recommendation_feedback
(simkl_user_id,request_id,candidate_impression_id,media_type,simkl_item_id,action,scope,created_at,updated_at,expires_at)
VALUES(954,$1,$2,'show',85,'loved','solo',$3,$3,$4)`, legacyPostID, legacyCard, now.Add(-time.Hour), now.Add(29*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	legacyPost := `{"request_id":"` + legacyPostID.String() + `","candidate_impression_id":"` + legacyCard.String() + `","media_type":"show","simkl_item_id":"85","action":"loved"}`
	legacyOriginal := recommendationFeedbackResponse{RequestID: legacyPostID.String(), CandidateImpressionID: legacyCard.String(), Action: "loved", Scope: "solo", ExpiresAt: now.Add(29 * 24 * time.Hour)}
	legacyOriginalBody, _ := json.Marshal(legacyOriginal)
	legacyReviseID := uuid.New()
	legacyRevised := sendRecommendationFeedbackMutation(h, tokens[954], http.MethodPut, legacyCard, `{"request_id":"`+legacyReviseID.String()+`","media_type":"show","simkl_item_id":"85","action":"not_for_me","reason":"too_slow"}`)
	if legacyRevised.Code != http.StatusOK {
		t.Fatalf("revision of pre-migration row = %d %s", legacyRevised.Code, legacyRevised.Body.String())
	}
	if replay := sendRecommendationFeedback(h, tokens[954], legacyPost); replay.Code != http.StatusOK || replay.Body.String() != string(append(legacyOriginalBody, '\n')) {
		t.Fatalf("legacy POST replay = %d %s; want original response %s", replay.Code, replay.Body.String(), legacyOriginalBody)
	}
	legacyDelete := sendRecommendationFeedbackMutation(h, tokens[954], http.MethodDelete, legacyCard, `{"request_id":"`+uuid.NewString()+`","media_type":"show","simkl_item_id":"85"}`)
	if legacyDelete.Code != http.StatusNoContent || legacyDelete.Body.Len() != 0 {
		t.Fatalf("delete legacy feedback = %d %q, want empty 204", legacyDelete.Code, legacyDelete.Body.String())
	}
	if replay := sendRecommendationFeedback(h, tokens[954], legacyPost); replay.Code != http.StatusOK || replay.Body.String() != string(append(legacyOriginalBody, '\n')) {
		t.Fatalf("legacy POST retry after delete = %d %s; want original response %s", replay.Code, replay.Body.String(), legacyOriginalBody)
	}
	if _, err := db.Exec(`DELETE FROM public.simkl_tonight_impressions WHERE id=$1`, legacyParent); err != nil {
		t.Fatal(err)
	}
	if replay := sendRecommendationFeedback(h, tokens[954], legacyPost); replay.Code != http.StatusNotFound {
		t.Fatalf("legacy POST replay after parent deletion = %d %s, want 404", replay.Code, replay.Body.String())
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_recommendation_feedback_requests WHERE simkl_user_id=954 AND candidate_impression_id=$1`, legacyCard).Scan(&receipts); err != nil || receipts != 0 {
		t.Fatalf("parent deletion retained %d request receipts (err=%v)", receipts, err)
	}

	groupParent, groupCard := uuid.New(), uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,expires_at)
VALUES($1,954,$2,$3,decode(repeat('12',32),'hex'),'{"together":true}','{}',false,'tonight',$4)`, groupParent, 954, uuid.New(), now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,954,$2,'anime',86,0,'{}')`, groupCard, groupParent); err != nil {
		t.Fatal(err)
	}
	groupPostID := uuid.New()
	groupPostBody := `{"request_id":"` + groupPostID.String() + `","candidate_impression_id":"` + groupCard.String() + `","media_type":"anime","simkl_item_id":"86","action":"loved"}`
	if got := sendRecommendationFeedback(h, tokens[954], groupPostBody); got.Code != http.StatusOK {
		t.Fatalf("group feedback = %d %s", got.Code, got.Body.String())
	}
	groupRevisionID := uuid.New()
	groupRevisionBody := `{"request_id":"` + groupRevisionID.String() + `","media_type":"anime","simkl_item_id":"86","action":"loved"}`
	groupRevisionResults := sendConcurrentFeedbackMutations(h, tokens[954], http.MethodPut, groupCard, groupRevisionBody)
	groupRevision := groupRevisionResults[0]
	var groupResponse feedbackRevisionResponse
	if groupRevision.Code != http.StatusOK || json.Unmarshal(groupRevision.Body.Bytes(), &groupResponse) != nil || groupResponse.Scope != "group_session" || groupResponse.ExpiresAt.Before(now.Add(24*time.Hour).Add(-time.Second)) || groupResponse.ExpiresAt.After(now.Add(24*time.Hour).Add(time.Second)) {
		t.Fatalf("group revision = %d %s parsed=%#v, want group_session and 24-hour cap", groupRevision.Code, groupRevision.Body.String(), groupResponse)
	}
	if groupRevisionResults[1].Code != groupRevision.Code || groupRevisionResults[1].Body.String() != groupRevision.Body.String() {
		t.Fatalf("concurrent same-request PUT differed: first=%d %s second=%d %s", groupRevision.Code, groupRevision.Body.String(), groupRevisionResults[1].Code, groupRevisionResults[1].Body.String())
	}
	groupDeleteID := uuid.New()
	groupDeleteBody := `{"request_id":"` + groupDeleteID.String() + `","media_type":"anime","simkl_item_id":"86"}`
	groupDeleteResults := sendConcurrentFeedbackMutations(h, tokens[954], http.MethodDelete, groupCard, groupDeleteBody)
	for i, result := range groupDeleteResults {
		if result.Code != http.StatusNoContent || result.Body.Len() != 0 {
			t.Fatalf("concurrent same-request DELETE[%d] = %d %q, want empty 204", i, result.Code, result.Body.String())
		}
	}

	// Physical removal of a member account cascades its impressions, active
	// feedback, and request receipts.
	accountParent, accountCard := uuid.New(), uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,expires_at)
VALUES($1,955,955,$2,decode(repeat('34',32),'hex'),'{}','{}',false,'discover',$3)`, accountParent, uuid.New(), now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,955,$2,'movie',87,0,'{}')`, accountCard, accountParent); err != nil {
		t.Fatal(err)
	}
	accountPostBody := `{"request_id":"` + uuid.NewString() + `","candidate_impression_id":"` + accountCard.String() + `","media_type":"movie","simkl_item_id":"87","action":"not_for_me","reason":"too_dark"}`
	if response := sendRecommendationFeedback(h, tokens[955], accountPostBody); response.Code != http.StatusOK {
		t.Fatalf("member feedback before account deletion = %d %s", response.Code, response.Body.String())
	}
	if _, err := db.Exec(`DELETE FROM public.simkl_members WHERE simkl_user_id=955`); err != nil {
		t.Fatal(err)
	}
	for table := range map[string]struct{}{"simkl_tonight_impressions": {}, "simkl_recommendation_feedback": {}, "simkl_recommendation_feedback_requests": {}} {
		var count int
		if err := db.QueryRow(`SELECT count(*) FROM public.` + table + ` WHERE simkl_user_id=955`).Scan(&count); err != nil || count != 0 {
			t.Fatalf("physical account deletion left %d rows in %s (err=%v)", count, table, err)
		}
	}
}

func sendRecommendationFeedback(h *Handler, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/recommendations/feedback", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.SubmitRecommendationFeedback(w, r)
	return w
}

func sendRecommendationFeedbackRead(h *Handler, token, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router := chi.NewRouter()
	router.Get("/api/v1/recommendations/feedback/{candidate_impression_id}", h.GetRecommendationFeedback)
	router.ServeHTTP(w, r)
	return w
}

func sendRecommendationFeedbackMutation(h *Handler, token, method string, candidateID uuid.UUID, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/api/v1/recommendations/feedback/"+candidateID.String(), strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router := chi.NewRouter()
	router.Put("/api/v1/recommendations/feedback/{candidate_impression_id}", h.ReviseRecommendationFeedback)
	router.Delete("/api/v1/recommendations/feedback/{candidate_impression_id}", h.DeleteRecommendationFeedback)
	router.ServeHTTP(w, r)
	return w
}

func sendConcurrentFeedbackMutations(h *Handler, token, method string, candidateID uuid.UUID, body string) [2]*httptest.ResponseRecorder {
	var wg sync.WaitGroup
	results := [2]*httptest.ResponseRecorder{}
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = sendRecommendationFeedbackMutation(h, token, method, candidateID, body)
		}(i)
	}
	wg.Wait()
	return results
}
