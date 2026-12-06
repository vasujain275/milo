package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateDiscussionRequest(t *testing.T) {
	season := 2
	tests := []struct {
		name string
		req  conversationTurnRequest
		want bool
	}{
		{name: "movie", req: conversationTurnRequest{Discussion: &discussionRequest{Type: "movie", Title: "A movie"}}},
		{name: "show season episode", req: conversationTurnRequest{Discussion: &discussionRequest{Type: "show", Title: "A show", Episode: &discussionEpisode{Numbering: "season", Season: &season, Number: 3}}}},
		{name: "anime absolute episode", req: conversationTurnRequest{Discussion: &discussionRequest{Type: "anime", Title: "An anime", Episode: &discussionEpisode{Numbering: "absolute", Number: 3}}}},
		{name: "all media type", req: conversationTurnRequest{Discussion: &discussionRequest{Type: "all", Title: "A title"}}, want: true},
		{name: "empty title", req: conversationTurnRequest{Discussion: &discussionRequest{Type: "movie", Title: " "}}, want: true},
		{name: "movie episode", req: conversationTurnRequest{Discussion: &discussionRequest{Type: "movie", Title: "A movie", Episode: &discussionEpisode{Numbering: "absolute", Number: 3}}}, want: true},
		{name: "show absolute numbering", req: conversationTurnRequest{Discussion: &discussionRequest{Type: "show", Title: "A show", Episode: &discussionEpisode{Numbering: "absolute", Number: 3}}}, want: true},
		{name: "anime season numbering", req: conversationTurnRequest{Discussion: &discussionRequest{Type: "anime", Title: "An anime", Episode: &discussionEpisode{Numbering: "season", Season: &season, Number: 3}}}, want: true},
		{name: "zero episode", req: conversationTurnRequest{Discussion: &discussionRequest{Type: "show", Title: "A show", Episode: &discussionEpisode{Numbering: "season", Season: &season}}}, want: true},
		{name: "query overlap", req: conversationTurnRequest{TitleQuery: "A show", TitleType: "show", Discussion: &discussionRequest{Type: "show", Title: "A show"}}, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateDiscussionRequest(test.req)
			if (err != nil) != test.want {
				t.Fatalf("validateDiscussionRequest() error = %v, want error %t", err, test.want)
			}
		})
	}
}

func TestDiscussionReactionIsTitleLocalAndFirstPerson(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{"I liked this episode", "like"},
		{"I love this movie.", "like"},
		{"I didn't like it", "dislike"},
		{"I dislike that show", "dislike"},
		{"I like mysteries", ""},
		{"I like this genre", ""},
		{"We liked this show", ""},
		{"My friend liked this episode", ""},
	}
	for _, test := range tests {
		t.Run(test.text, func(t *testing.T) {
			if got := discussionReaction(test.text); got != test.want {
				t.Fatalf("discussionReaction(%q) = %q, want %q", test.text, got, test.want)
			}
		})
	}
}

func TestConversationTurnRejectsUntrustedDiscussionFields(t *testing.T) {
	for _, body := range []string{
		`{"text":"Discuss","discussion":{"type":"show","title":"Example","id":"123"}}`,
		`{"text":"Discuss","discussion":{"type":"show","title":"Example","progress":"complete"}}`,
		`{"text":"Discuss","discussion":{"type":"show","title":"Example","episode":{"numbering":"season","season":1,"number":2,"evidence":"provider"}}}`,
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/conversation/turn", strings.NewReader(body))
		w := httptest.NewRecorder()
		(&Handler{}).ConversationTurn(w, r)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid_conversation_request") {
			t.Fatalf("forged discussion fields returned %d %s", w.Code, w.Body.String())
		}
	}
}
