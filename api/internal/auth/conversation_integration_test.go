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

	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

func TestConversationPostgresWatchedDiscussionAndNewTitleExclusion(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 891)
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES
		(891,'show',991,'Watched queried title','completed'),
		(891,'show',992,'Currently watching title','watching'),
		(891,'show',993,'Planned title','plantowatch')`); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.hasSnapshot = true
	h.discovery.updatedAt = now
	h.discovery.fetchedAt = now
	h.discovery.sections = []discoverySection{
		{Type: "movie", Items: []discoveryItem{}},
		{Type: "show", Items: []discoveryItem{
			{ID: "991", Type: "show", Title: "Watched queried title"},
			{ID: "992", Type: "show", Title: "Currently watching title"},
			{ID: "993", Type: "show", Title: "Planned title"},
			{ID: "994", Type: "show", Title: "Fresh title"},
		}},
		{Type: "anime", Items: []discoveryItem{{ID: "991", Type: "anime", Title: "Same numeric ID, different type"}}},
	}

	queryKey := "conversation:show:watched title"
	h.catalogCachePut(queryKey, []catalogTitle{{ID: "991", Type: "show", Title: "Watched queried title"}}, false, time.Hour)
	modelClient := &conversationCaptureModel{}
	h.conversation = conversation.New(modelClient)
	h.conversationEnabled = true

	// A watched explicit-query candidate remains discussion context, but never resolves to a recommendation card.
	h.discovery.hasSnapshot = false
	feed := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer feed.Close()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL
	modelClient.content = `{"reply":"It is a serialized drama.","recommendations":[{"key":"c1","reason":"A fit."}]}`
	queryRequest := conversationRequest(h, tokens[891], `{"text":"Can you tell me a little about it?","title_query":"Watched title","title_type":"show","library_consent":true}`)
	if queryRequest.Code != http.StatusOK {
		t.Fatalf("watched title discussion = %d %s", queryRequest.Code, queryRequest.Body.String())
	}
	var discussion conversation.Response
	if err := json.Unmarshal(queryRequest.Body.Bytes(), &discussion); err != nil || discussion.Reply != "It is a serialized drama." || len(discussion.Recommendations) != 0 {
		t.Fatalf("watched title was not discussion-only: response=%#v err=%v", discussion, err)
	}
	if len(modelClient.calls) != 1 || !strings.Contains(modelClient.calls[0][1].Content, "Watched queried title") || !strings.Contains(modelClient.calls[0][1].Content, `"discussion_only":true`) {
		t.Fatalf("title-search candidate did not reach model: %#v", modelClient.calls)
	}

	// A paraphrase that does not match the new-title heuristic still cannot surface a watched result as a card.
	paraphraseRequest := conversationRequest(h, tokens[891], `{"text":"What would you suggest after seeing this series?","title_query":"Watched title","title_type":"show","library_consent":true}`)
	if paraphraseRequest.Code != http.StatusOK {
		t.Fatalf("watched-title paraphrase = %d %s", paraphraseRequest.Code, paraphraseRequest.Body.String())
	}
	if err := json.Unmarshal(paraphraseRequest.Body.Bytes(), &discussion); err != nil || len(discussion.Recommendations) != 0 {
		t.Fatalf("paraphrase returned watched recommendation card: response=%#v err=%v", discussion, err)
	}
	if len(modelClient.calls) != 2 || !strings.Contains(modelClient.calls[1][1].Content, "Watched queried title") {
		t.Fatalf("paraphrase lost watched title discussion context: %#v", modelClient.calls)
	}

	// New-title requests exclude completed/watching rows, but not planned rows or a cross-type ID collision.
	h.discovery.hasSnapshot = true
	h.discovery.fetchedAt = now
	newRequest := conversationRequest(h, tokens[891], `{"text":"Recommend something new to watch","library_consent":true}`)
	if newRequest.Code != http.StatusOK {
		t.Fatalf("new-title recommendations = %d %s", newRequest.Code, newRequest.Body.String())
	}
	var prompted struct {
		Candidates []struct {
			Type  string `json:"type"`
			Title string `json:"title"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(modelClient.calls[2][len(modelClient.calls[2])-1].Content), &prompted); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, candidate := range prompted.Candidates {
		got[candidate.Type+":"+candidate.Title] = true
	}
	if got["show:Watched queried title"] || got["show:Currently watching title"] || !got["show:Planned title"] || !got["show:Fresh title"] || !got["anime:Same numeric ID, different type"] {
		t.Fatalf("new-title candidates do not apply typed watched-only exclusion: %#v", prompted.Candidates)
	}

	queryNewRequest := conversationRequest(h, tokens[891], `{"text":"Recommend something new like this","title_query":"Watched title","title_type":"show","library_consent":true}`)
	if queryNewRequest.Code != http.StatusOK {
		t.Fatalf("new-title query = %d %s", queryNewRequest.Code, queryNewRequest.Body.String())
	}
	if err := json.Unmarshal([]byte(modelClient.calls[3][len(modelClient.calls[3])-1].Content), &prompted); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range prompted.Candidates {
		if candidate.Type == "show" && candidate.Title == "Watched queried title" {
			t.Fatalf("explicit query ignored a clear new-title constraint: %#v", prompted.Candidates)
		}
	}
}

type conversationCaptureModel struct {
	calls   [][]model.Message
	content string
}

func (m *conversationCaptureModel) Complete(_ context.Context, messages []model.Message) (string, error) {
	m.calls = append(m.calls, append([]model.Message(nil), messages...))
	if m.content != "" {
		return m.content, nil
	}
	return `{"reply":"Here is a pick.","recommendations":[{"key":"c1","reason":"A match."}]}`, nil
}

func conversationRequest(h *Handler, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/conversation/turn", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ConversationTurn(w, r)
	return w
}
