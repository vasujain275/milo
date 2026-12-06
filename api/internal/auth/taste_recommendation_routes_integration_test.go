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
	"github.com/vasujain275/milo/internal/conversation/model"
)

func TestTasteMemoryRecommendationAndConversationRoutesPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), RecommendationRankerEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 941, 942)
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	sections := []discoverySection{
		{Type: "movie", Items: []discoveryItem{
			{ID: "1", Type: "movie", Title: "First drama", genres: genrePointer("Drama")},
			{ID: "2", Type: "movie", Title: "Science fiction pick", genres: genrePointer("Science Fiction")},
		}},
		{Type: "show", Items: []discoveryItem{}},
		{Type: "anime", Items: []discoveryItem{}},
	}
	h.discovery = newDiscoveryState()
	h.discovery.sections = sections
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now

	baseline := routeRecommendationTitles(t, h, tokens[941])
	if len(baseline) < 2 || baseline[0] != "First drama" || baseline[1] != "Science fiction pick" {
		t.Fatalf("baseline recommendation order = %v", baseline)
	}
	setTasteMemoryRoute(t, h, tokens[941], true)
	created := sendTastePreferenceRequest(t, h, http.MethodPost, "/api/v1/taste-preferences", tokens[941], tastePreferenceRequest{
		Scope: "all", Key: "genre", Value: "sci-fi", Polarity: "like", Source: "user_explicit",
	})
	var preference tastePreference
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &preference) != nil {
		t.Fatalf("create saved preference = %d %s", created.Code, created.Body.String())
	}
	personalized := routeRecommendationResponse(t, h, tokens[941])
	if len(personalized.Items) < 2 || personalized.Items[0].ID != "2" || personalized.Items[0].ReasonKey != "taste.preference.like" || personalized.Items[0].Reason != "Reflects a saved genre preference." {
		t.Fatalf("saved owner preference did not rank with a server reason: %#v", personalized.Items)
	}
	telemetryRows := h.DrainRecommendationTelemetry()
	if len(telemetryRows) != 2 {
		t.Fatalf("recommendation telemetry cohorts = %#v, want memory-off and memory-on", telemetryRows)
	}
	var offRow, onRow *RecommendationTelemetrySnapshot
	for i := range telemetryRows {
		switch telemetryRows[i].Cohort {
		case RecommendationCohortMemoryOff:
			offRow = &telemetryRows[i]
		case RecommendationCohortMemoryOn:
			onRow = &telemetryRows[i]
		}
	}
	if offRow == nil || offRow.SuccessfulResponses != 1 || offRow.ShownOutputs != 1 || onRow == nil || onRow.SuccessfulResponses != 1 || onRow.ShownOutputs != 1 || onRow.PreferenceRetrievals != 1 || onRow.TasteReasonLike != 1 {
		t.Fatalf("recommendation telemetry did not reflect actual route responses: %#v", telemetryRows)
	}
	otherAccount := routeRecommendationTitles(t, h, tokens[942])
	if len(otherAccount) < 2 || otherAccount[0] != "First drama" {
		t.Fatalf("preference crossed account boundary: %v", otherAccount)
	}
	setTasteMemoryRoute(t, h, tokens[941], false)
	if got := routeRecommendationTitles(t, h, tokens[941]); len(got) < 2 || got[0] != "First drama" {
		t.Fatalf("disabling taste memory did not restore baseline: %v", got)
	}
	setTasteMemoryRoute(t, h, tokens[941], true)
	deleted := sendTastePreferenceRequest(t, h, http.MethodDelete, "/api/v1/taste-preferences/"+preference.ID, tokens[941], nil)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete saved preference = %d %s", deleted.Code, deleted.Body.String())
	}
	if got := routeRecommendationTitles(t, h, tokens[941]); len(got) < 2 || got[0] != "First drama" {
		t.Fatalf("deleting preference did not restore baseline: %v", got)
	}

	// Re-save the preference and traverse the stateless conversation route. The
	// model asks for the first card and supplies a deliberately misleading reason;
	// the returned explanation must remain the ranker's safe reason.
	created = sendTastePreferenceRequest(t, h, http.MethodPost, "/api/v1/taste-preferences", tokens[941], tastePreferenceRequest{
		Scope: "all", Key: "genre", Value: "sci-fi", Polarity: "like", Source: "user_explicit",
	})
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &preference) != nil {
		t.Fatalf("recreate saved preference = %d %s", created.Code, created.Body.String())
	}
	modelClient := &conversationCaptureModel{content: `{"reply":"Here is one.","recommendations":[{"key":"c1","reason":"Model supplied private explanation."}]}`}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true
	h.config.AIWorkflowsEnabled = true
	turn := conversationRequest(h, tokens[941], `{"text":"Recommend something","library_consent":false}`)
	var conversationResult conversation.Response
	if turn.Code != http.StatusOK || json.Unmarshal(turn.Body.Bytes(), &conversationResult) != nil || len(conversationResult.Recommendations) != 1 {
		t.Fatalf("saved preference conversation = %d %s", turn.Code, turn.Body.String())
	}
	card := conversationResult.Recommendations[0]
	if card.ID != "2" || card.ReasonKey != "taste.preference.like" || card.Reason != "Reflects a saved genre preference." {
		t.Fatalf("conversation rank/reason = %#v", card)
	}
	modelPrompt := conversationMessages(modelClient.calls[0])
	if strings.Contains(modelPrompt, preference.ID) || strings.Contains(strings.ToLower(modelPrompt), "sci-fi") || strings.Contains(modelPrompt, "Model supplied private explanation") {
		t.Fatalf("private preference data or model reason entered the prompt: %s", modelPrompt)
	}

	// SIMKL rating signals require both consents and a fresh snapshot. The
	// private library title is intentionally different from the public cached
	// discovery title; neither title nor rating nor evidence UUID belongs in the
	// model prompt or conversation response.
	setTasteMemoryRoute(t, h, tokens[942], true)
	ratingPrefID := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at,last_attempt_at) VALUES(942,$1,$1)`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status,user_rating) VALUES(942,'movie',10,'Private library title sentinel','completed',10)`); err != nil {
		t.Fatal(err)
	}
	ratedSections := []discoverySection{{Type: "movie", Items: []discoveryItem{
		{ID: "10", Type: "movie", Title: "Public rated source", genres: genrePointer("Comedy")},
		{ID: "11", Type: "movie", Title: "First drama", genres: genrePointer("Drama")},
		{ID: "12", Type: "movie", Title: "Rated comedy match", genres: genrePointer("Comedy")},
	}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	h.discovery.sections = ratedSections
	if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source) VALUES($1,942,942,'all','genre','private marker value','like','user_explicit')`, ratingPrefID); err != nil {
		t.Fatal(err)
	}
	// The marker preference is an unsupported genre and must not influence the
	// baseline. Library consent off also keeps the rating and private title out.
	noLibraryConsent := conversationRequest(h, tokens[942], `{"text":"Recommend something new","library_consent":false}`)
	if noLibraryConsent.Code != http.StatusOK {
		t.Fatalf("no-library-consent conversation = %d %s", noLibraryConsent.Code, noLibraryConsent.Body.String())
	}
	noConsentPrompt := conversationMessages(modelClient.calls[len(modelClient.calls)-1])
	if strings.Contains(noConsentPrompt, ratingPrefID) || strings.Contains(noConsentPrompt, "private marker value") || strings.Contains(noConsentPrompt, "Private library title sentinel") || strings.Contains(noConsentPrompt, "user_rating") {
		t.Fatalf("private library/rating data entered no-consent prompt: %s", noConsentPrompt)
	}
	var noConsentResult conversation.Response
	if err := json.Unmarshal(noLibraryConsent.Body.Bytes(), &noConsentResult); err != nil || len(noConsentResult.Recommendations) != 1 || noConsentResult.Recommendations[0].ReasonKey == "taste.preference.simkl_rating" {
		t.Fatalf("no-consent response used rating evidence: %#v err=%v", noConsentResult, err)
	}

	withConsent := conversationRequest(h, tokens[942], `{"text":"Recommend something new","library_consent":true}`)
	var ratedResult conversation.Response
	if withConsent.Code != http.StatusOK || json.Unmarshal(withConsent.Body.Bytes(), &ratedResult) != nil || len(ratedResult.Recommendations) != 1 {
		t.Fatalf("consented rating conversation = %d %s", withConsent.Code, withConsent.Body.String())
	}
	if ratedResult.Recommendations[0].ID != "12" || ratedResult.Recommendations[0].ReasonKey != "taste.preference.simkl_rating" || ratedResult.Recommendations[0].Reason != "Reflects a pattern in your linked ratings." {
		t.Fatalf("fresh consented rating did not affect rank/reason: %#v", ratedResult.Recommendations[0])
	}
	ratingPrompt := conversationMessages(modelClient.calls[len(modelClient.calls)-1])
	if strings.Contains(ratingPrompt, ratingPrefID) || strings.Contains(ratingPrompt, "private marker value") || strings.Contains(ratingPrompt, "Private library title sentinel") || strings.Contains(ratingPrompt, "user_rating") {
		t.Fatalf("private preference/rating data entered consented prompt: %s", ratingPrompt)
	}
	if strings.Contains(withConsent.Body.String(), ratingPrefID) || strings.Contains(withConsent.Body.String(), "Private library title sentinel") {
		t.Fatalf("private preference/library data entered conversation response: %s", withConsent.Body.String())
	}
}

func routeRecommendationResponse(t *testing.T, h *Handler, token string) recommendationsResponse {
	t.Helper()
	w := recommendationsRequest(h, token)
	var response recommendationsResponse
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &response) != nil {
		t.Fatalf("recommendations route = %d %s", w.Code, w.Body.String())
	}
	return response
}

func routeRecommendationTitles(t *testing.T, h *Handler, token string) []string {
	t.Helper()
	response := routeRecommendationResponse(t, h, token)
	titles := make([]string, 0, len(response.Items))
	for _, item := range response.Items {
		titles = append(titles, item.Title)
	}
	return titles
}

func setTasteMemoryRoute(t *testing.T, h *Handler, token string, enabled bool) {
	t.Helper()
	response := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-memory", token, map[string]bool{"enabled": enabled})
	if response.Code != http.StatusOK {
		t.Fatalf("set taste memory %t = %d %s", enabled, response.Code, response.Body.String())
	}
}

func genrePointer(value string) *[]string {
	genres := []string{value}
	return &genres
}

func conversationMessages(messages []model.Message) string {
	var builder strings.Builder
	for _, message := range messages {
		builder.WriteString(message.Content)
		builder.WriteByte('\n')
	}
	return builder.String()
}
