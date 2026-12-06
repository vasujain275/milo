//go:build integration

package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
)

func TestConversationDiscussionTargetIsTypedScopedAndReplayablePostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 1101, 1102)
	modelClient := &conversationCaptureModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.catalogCachePut("discussion:show:fixture discussion show", []catalogTitle{{ID: "11021", Type: "show", Title: "Fixture Discussion Show"}}, false, time.Hour)

	// A same-ID row owned by another account cannot establish progress for account 1101.
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES(1102,'show',11021,'Fixture Discussion Show','completed')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES(1102,$1)`, now); err != nil {
		t.Fatal(err)
	}
	body := `{"text":"Talk about this show","library_consent":true,"discussion":{"type":"show","title":"Fixture Discussion Show"}}`
	response := conversationRequest(h, tokens[1101], body)
	var result conversation.Response
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.State != "completed" || !strings.Contains(result.Reply, "What have you reached so far?") || len(result.Recommendations) != 0 {
		t.Fatalf("cross-account library progress affected discussion: %d %s", response.Code, response.Body.String())
	}
	if len(modelClient.calls) != 0 {
		t.Fatalf("typed discussion called model %d times", len(modelClient.calls))
	}

	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES(1101,'show',11021,'Fixture Discussion Show','completed')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES(1101,$1) ON CONFLICT (simkl_user_id) DO UPDATE SET last_success_at=EXCLUDED.last_success_at,last_attempt_at=NULL,retry_at=NULL`, now); err != nil {
		t.Fatal(err)
	}
	noConsent := conversationRequest(h, tokens[1101], strings.Replace(body, `"library_consent":true,`, `"library_consent":false,`, 1))
	if noConsent.Code != http.StatusOK || json.Unmarshal(noConsent.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "What have you reached so far?") {
		t.Fatalf("library progress was used without consent: %d %s", noConsent.Code, noConsent.Body.String())
	}
	complete := conversationRequest(h, tokens[1101], body)
	if complete.Code != http.StatusOK || json.Unmarshal(complete.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "Your library shows the title as complete") || len(result.Recommendations) != 0 {
		t.Fatalf("fresh owner completion was not used: %d %s", complete.Code, complete.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_library_sync SET last_success_at=$1 WHERE simkl_user_id=1101`, now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	stale := conversationRequest(h, tokens[1101], body)
	if stale.Code != http.StatusOK || json.Unmarshal(stale.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "What have you reached so far?") {
		t.Fatalf("stale completion established progress: %d %s", stale.Code, stale.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_library_sync SET last_success_at=$1 WHERE simkl_user_id=1101`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE public.simkl_library_items SET status='watching',next_watch_state='ready',next_watch_marker='S01E02',next_watch_numbering='season',next_watch_season=1,next_watch_number=2 WHERE simkl_user_id=1101 AND media_type='show' AND simkl_item_id=11021`); err != nil {
		t.Fatal(err)
	}
	watching := conversationRequest(h, tokens[1101], body)
	if watching.Code != http.StatusOK || json.Unmarshal(watching.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "What have you reached so far?") {
		t.Fatalf("watching status or Next Up established progress: %d %s", watching.Code, watching.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_library_items SET status='completed',next_watch_state='unsupported',next_watch_marker=NULL,next_watch_numbering=NULL,next_watch_season=NULL,next_watch_number=NULL WHERE simkl_user_id=1101 AND media_type='show' AND simkl_item_id=11021`); err != nil {
		t.Fatal(err)
	}
	// Use a fresh in-memory rate limiter after the boundary cases above.
	h.conversation = conversation.New(modelClient)
	const plotText = "PLOT_SENTINEL: the finale reveals the hidden identity"
	modelClient.content = `{"reply":"` + plotText + `","recommendations":[]}`
	spoilersAllowed := conversationRequest(h, tokens[1101], strings.Replace(body, `"discussion"`, `"spoilers_allowed":true,"discussion"`, 1))
	if spoilersAllowed.Code != http.StatusOK || json.Unmarshal(spoilersAllowed.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "What would you like to discuss?") || strings.Contains(spoilersAllowed.Body.String(), plotText) {
		t.Fatalf("current-turn spoiler permission was ignored: %d %s", spoilersAllowed.Code, spoilersAllowed.Body.String())
	}
	withoutPermission := conversationRequest(h, tokens[1101], body)
	if withoutPermission.Code != http.StatusOK || json.Unmarshal(withoutPermission.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "Your library shows the title as complete") {
		t.Fatalf("spoiler permission persisted to the next turn: %d %s", withoutPermission.Code, withoutPermission.Body.String())
	}

	threadID, turnID := uuid.NewString(), uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1101], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create discussion thread = %d %s", created.Code, created.Body.String())
	}
	threadPath := "/api/v1/conversation/threads/" + threadID + "/turns"
	threadBody := `{"turn_id":"` + turnID + `","text":"Talk about this show","library_consent":true,"discussion":{"type":"show","title":"Fixture Discussion Show"}}`
	first := conversationThreadHTTP(h, http.MethodPost, threadPath, tokens[1101], threadBody)
	replay := conversationThreadHTTP(h, http.MethodPost, threadPath, tokens[1101], threadBody)
	var firstTurn, replayTurn savedConversationTurn
	if first.Code != http.StatusOK || replay.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &firstTurn) != nil || json.Unmarshal(replay.Body.Bytes(), &replayTurn) != nil || firstTurn.State != replayTurn.State || firstTurn.Reply != replayTurn.Reply {
		t.Fatalf("saved discussion replay changed result: first=%d %s replay=%d %s", first.Code, first.Body.String(), replay.Code, replay.Body.String())
	}
	if len(modelClient.calls) != 0 {
		t.Fatalf("saved typed discussion called model %d times", len(modelClient.calls))
	}
	firstYear, secondYear := 2020, 2022
	h.catalogCachePut("discussion:show:fixture version show", []catalogTitle{
		{ID: "11022", Type: "show", Title: "Fixture Version Show", Year: &firstYear},
		{ID: "11023", Type: "show", Title: "Fixture Version Show", Year: &secondYear},
	}, false, time.Hour)
	ambiguous := conversationRequest(h, tokens[1101], `{"text":"Discuss this show","discussion":{"type":"show","title":"Fixture Version Show"}}`)
	if ambiguous.Code != http.StatusOK || json.Unmarshal(ambiguous.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "more than one matching version") {
		t.Fatalf("ambiguous title was resolved without clarification: %d %s", ambiguous.Code, ambiguous.Body.String())
	}
	dated := conversationRequest(h, tokens[1101], `{"text":"Discuss this show","discussion":{"type":"show","title":"Fixture Version Show","year":2020}}`)
	if dated.Code != http.StatusOK || json.Unmarshal(dated.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "What have you reached so far?") {
		t.Fatalf("release year did not resolve one exact title: %d %s", dated.Code, dated.Body.String())
	}
}

func TestConversationDiscussionMovieProgressPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 1251)
	modelClient := &conversationCaptureModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.catalogCachePut("discussion:movie:fixture discussion movie", []catalogTitle{{ID: "125101", Type: "movie", Title: "Fixture Discussion Movie"}}, false, time.Hour)
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES(1251,'movie',125101,'Fixture Discussion Movie','completed')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES(1251,$1)`, now); err != nil {
		t.Fatal(err)
	}
	body := `{"text":"Talk about this movie","library_consent":true,"discussion":{"type":"movie","title":"Fixture Discussion Movie"}}`
	var result conversation.Response
	complete := conversationRequest(h, tokens[1251], body)
	if complete.Code != http.StatusOK || json.Unmarshal(complete.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "Your library shows the title as complete") || len(result.Recommendations) != 0 {
		t.Fatalf("fresh owner movie completion was not used: %d %s", complete.Code, complete.Body.String())
	}
	if _, err := db.Exec(`DELETE FROM public.simkl_library_items WHERE simkl_user_id=1251 AND media_type='movie' AND simkl_item_id=125101`); err != nil {
		t.Fatal(err)
	}
	unknown := conversationRequest(h, tokens[1251], body)
	if unknown.Code != http.StatusOK || json.Unmarshal(unknown.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "What have you reached so far?") || len(result.Recommendations) != 0 {
		t.Fatalf("movie progress without an owner library row was not kept unknown: %d %s", unknown.Code, unknown.Body.String())
	}
	if len(modelClient.calls) != 0 {
		t.Fatalf("typed movie discussion called model %d times", len(modelClient.calls))
	}
}

func TestTypedDiscussionReactionDoesNotWriteTastePostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 1231)
	modelClient := &conversationCaptureModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=true WHERE simkl_user_id=1231`); err != nil {
		t.Fatal(err)
	}
	h.catalogCachePut("discussion:show:fixture reflection show", []catalogTitle{{ID: "12311", Type: "show", Title: "Fixture Reflection Show"}}, false, time.Hour)
	threadID := uuid.NewString()
	if created := conversationThreadHTTP(h, http.MethodPost, "/api/v1/conversation/threads", tokens[1231], `{"thread_id":"`+threadID+`"}`); created.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", created.Code, created.Body.String())
	}
	threadPath := "/api/v1/conversation/threads/" + threadID
	turnID := uuid.NewString()
	body := `{"turn_id":"` + turnID + `","text":"I liked this episode","discussion":{"type":"show","title":"Fixture Reflection Show"}}`
	turn := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1231], body)
	var result struct {
		Reply         string            `json:"reply"`
		TasteProposal *tasteProposalDTO `json:"taste_proposal"`
	}
	if turn.Code != http.StatusOK || json.Unmarshal(turn.Body.Bytes(), &result) != nil || result.TasteProposal != nil || !strings.Contains(result.Reply, "Glad you enjoyed it") {
		t.Fatalf("typed reaction = %d %s", turn.Code, turn.Body.String())
	}
	if len(modelClient.calls) != 0 {
		t.Fatalf("typed reaction called model %d times", len(modelClient.calls))
	}
	var preferences, proposals int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=1231`).Scan(&preferences); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_proposals WHERE simkl_user_id=1231`).Scan(&proposals); err != nil {
		t.Fatal(err)
	}
	if preferences != 0 || proposals != 0 {
		t.Fatalf("title reaction wrote taste data: preferences=%d proposals=%d", preferences, proposals)
	}

	groupTurn := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1231], `{"turn_id":"`+uuid.NewString()+`","text":"My friends liked this show","discussion":{"type":"show","title":"Fixture Reflection Show"}}`)
	if groupTurn.Code != http.StatusOK {
		t.Fatalf("group discussion = %d %s", groupTurn.Code, groupTurn.Body.String())
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=1231`).Scan(&preferences); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_proposals WHERE simkl_user_id=1231`).Scan(&proposals); err != nil {
		t.Fatal(err)
	}
	if preferences != 0 || proposals != 0 {
		t.Fatalf("group discussion wrote taste data: preferences=%d proposals=%d", preferences, proposals)
	}

	if deleted := conversationThreadHTTP(h, http.MethodDelete, threadPath, tokens[1231], ""); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete thread = %d %s", deleted.Code, deleted.Body.String())
	}
	deletedTurn := conversationThreadHTTP(h, http.MethodPost, threadPath+"/turns", tokens[1231], `{"turn_id":"`+uuid.NewString()+`","text":"I liked this show","discussion":{"type":"show","title":"Fixture Reflection Show"}}`)
	if deletedTurn.Code != http.StatusNotFound {
		t.Fatalf("deleted thread accepted reaction: %d %s", deletedTurn.Code, deletedTurn.Body.String())
	}
}

func TestConversationDiscussionVerifiesShowAndNativeAnimeEpisodesPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 1201)
	modelClient := &conversationCaptureModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	now := time.Now().UTC()
	h.now = func() time.Time { return now }

	// The full sync snapshots contain only account-owned watching rows. Episode
	// evidence comes from the provider's dedicated full readback endpoint.
	for _, row := range []struct {
		media string
		id    int64
		title string
	}{{"show", 22001, "Fixture Episode Show"}, {"anime", 22002, "Fixture Native Anime"}, {"anime", 22003, "Fixture Mapped Anime"}} {
		if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES(1201,$1,$2,$3,'watching')`, row.media, row.id, row.title); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at) VALUES(1201,$1)`, now); err != nil {
		t.Fatal(err)
	}
	showCacheKey := "discussion:show:fixture episode show"
	animeCacheKey := "discussion:anime:fixture native anime"
	mappedCacheKey := "discussion:anime:fixture mapped anime"
	h.catalogCachePut(showCacheKey, []catalogTitle{{ID: "22001", Type: "show", Title: "Fixture Episode Show"}}, false, time.Hour)
	h.catalogCachePut(animeCacheKey, []catalogTitle{{ID: "22002", Type: "anime", Title: "Fixture Native Anime"}}, false, time.Hour)
	h.catalogCachePut(mappedCacheKey, []catalogTitle{{ID: "22003", Type: "anime", Title: "Fixture Mapped Anime"}}, false, time.Hour)

	readbacks := map[string]int{}
	providerFixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected provider method: %s", r.Method)
		}
		query, _ := url.ParseQuery(r.URL.RawQuery)
		if query.Get("extended") != "full" || query.Get("include_all_episodes") != "original" || query.Get("episode_watched_at") != "yes" {
			t.Errorf("episode verification omitted full watched readback parameters: %s", r.URL.RawQuery)
		}
		readbacks[r.URL.Path]++
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/sync/all-items/shows":
			_, _ = w.Write([]byte(`{"shows":[{"show":{"ids":{"simkl":22001}},"seasons":[{"number":1,"episodes":[{"number":2,"watched_at":"2026-12-05T00:00:00Z"}]}]}]}`))
		case "/sync/all-items/anime":
			_, _ = w.Write([]byte(`{"anime":[{"anime":{"ids":{"simkl":22002}},"episodes":[{"number":403,"watched_at":"2026-12-05T00:00:00Z"}]},{"anime":{"ids":{"simkl":22003}},"seasons":[{"number":1,"episodes":[{"number":403,"watched_at":"2026-12-05T00:00:00Z"}]},{"number":2,"episodes":[]}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer providerFixture.Close()
	h.provider.apiBase = providerFixture.URL

	// Without consent, the handler must not read a library snapshot or ask the
	// provider for episode evidence, even when the request supplies a coordinate.
	before := fixture.counts(1201)
	noConsent := conversationRequest(h, tokens[1201], `{"text":"Discuss the show","discussion":{"type":"show","title":"Fixture Episode Show","episode":{"numbering":"season","season":1,"number":2}}}`)
	var result conversation.Response
	if noConsent.Code != http.StatusOK || json.Unmarshal(noConsent.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, "What have you reached so far?") {
		t.Fatalf("episode progress was used without library consent: %d %s", noConsent.Code, noConsent.Body.String())
	}
	after := fixture.counts(1201)
	if after["all-items/shows"] != before["all-items/shows"] || after["all-items/anime"] != before["all-items/anime"] || len(readbacks) != 0 {
		t.Fatalf("no-consent discussion caused a full library/readback request: before=%#v after=%#v readbacks=%#v", before, after, readbacks)
	}

	for _, test := range []struct {
		name, body, want string
	}{
		{"show season coordinate", `{"text":"Discuss the show","library_consent":true,"discussion":{"type":"show","title":"Fixture Episode Show","episode":{"numbering":"season","season":1,"number":2}}}`, "I verified that episode as watched."},
		{"native anime absolute coordinate", `{"text":"Discuss the anime","library_consent":true,"discussion":{"type":"anime","title":"Fixture Native Anime","episode":{"numbering":"absolute","number":403}}}`, "I verified that episode as watched."},
		{"mapped anime seasons stay unknown", `{"text":"Discuss the anime","library_consent":true,"discussion":{"type":"anime","title":"Fixture Mapped Anime","episode":{"numbering":"absolute","number":403}}}`, "What have you reached so far?"},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := conversationRequest(h, tokens[1201], test.body)
			if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || !strings.Contains(result.Reply, test.want) {
				t.Fatalf("unexpected typed episode discussion: %d %s", response.Code, response.Body.String())
			}
			if len(result.Recommendations) != 0 {
				t.Fatalf("typed discussion returned recommendation cards: %#v", result.Recommendations)
			}
		})
	}
	if readbacks["/sync/all-items/shows"] != 1 || readbacks["/sync/all-items/anime"] != 2 {
		t.Fatalf("unexpected episode verification readbacks: %#v", readbacks)
	}
	if len(modelClient.calls) != 0 {
		t.Fatalf("typed episode discussions called model %d times", len(modelClient.calls))
	}
}
