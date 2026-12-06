package auth

import (
	"context"
	"testing"

	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

func TestSavedExactActionWithoutLibraryConsentGuidesWithoutCallingModel(t *testing.T) {
	client := &countingConversationModel{}
	h := &Handler{conversation: conversation.New(client), conversationEnabled: true}
	for _, text := range []string{
		"Add movie The Grand Budapest Hotel to my watchlist",
		"Mark the show Fixture Catalog Collision S2E4 watched",
	} {
		response, status, code := h.runConversation(context.Background(), 1, "", conversationTurnRequest{Request: conversation.Request{Text: text}}, nil, nil, nil, nil, false, false, true)
		if status != 200 || code != "" || response.State != "completed" || response.Proposal != nil || len(response.Recommendations) != 0 {
			t.Fatalf("runConversation(%q) = %#v, %d, %q", text, response, status, code)
		}
		if response.Reply != `Turn on “Use my SIMKL library” for this conversation so I can check the exact title and prepare a confirmation.` {
			t.Fatalf("runConversation(%q) reply = %q", text, response.Reply)
		}
	}
	if client.calls != 0 {
		t.Fatalf("model called %d times without library consent", client.calls)
	}
}

type countingConversationModel struct{ calls int }

func (m *countingConversationModel) Complete(context.Context, []model.Message) (string, error) {
	m.calls++
	return `{"reply":"unexpected model call"}`, nil
}

func TestFallbackConversationActionRequiresSingleExactConsentedOffer(t *testing.T) {
	intent := parseConversationActionIntent("Add show Fixture Catalog Collision to my watchlist")
	candidate := conversation.Candidate{
		ID: "9111", Type: "show", Title: "Fixture Catalog Collision",
		Offer: &conversation.ActionOffer{Action: "watchlist", Status: "plantowatch"},
	}
	req := conversation.Request{Text: "Add show Fixture Catalog Collision to my watchlist", LibraryConsent: true}
	proposal := fallbackConversationAction(req, intent, []conversation.Candidate{candidate})
	if proposal == nil || proposal.Candidate.ID != "9111" || proposal.Offer.Action != "watchlist" {
		t.Fatalf("fallback proposal = %#v", proposal)
	}
	if got := conversationActionConfirmation(proposal); got != "I can add Fixture Catalog Collision to your Watchlist after you confirm." {
		t.Fatalf("confirmation = %q", got)
	}

	for name, test := range map[string]struct {
		req        conversation.Request
		intent     conversationActionIntent
		candidates []conversation.Candidate
	}{
		"no consent":        {req: conversation.Request{Text: req.Text}, intent: intent, candidates: []conversation.Candidate{candidate}},
		"no exact action":   {req: req, intent: conversationActionIntent{}, candidates: []conversation.Candidate{candidate}},
		"unknown action":    {req: req, intent: conversationActionIntent{action: "delete"}, candidates: []conversation.Candidate{candidate}},
		"mismatched title":  {req: req, intent: parseConversationActionIntent("Add show Other Title to my watchlist"), candidates: []conversation.Candidate{candidate}},
		"ambiguous offers":  {req: req, intent: intent, candidates: []conversation.Candidate{candidate, {ID: "9112", Type: "show", Title: "Other", Offer: candidate.Offer}}},
		"mismatched action": {req: req, intent: intent, candidates: []conversation.Candidate{{ID: "9111", Type: "show", Title: "Fixture Catalog Collision", Offer: &conversation.ActionOffer{Action: "episode_watched"}}}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := fallbackConversationAction(test.req, test.intent, test.candidates); got != nil {
				t.Fatalf("fallback proposal = %#v, want nil", got)
			}
		})
	}
}

func TestParseConversationEpisodeActionIntent(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		season    int
		episode   int
		mediaType string
	}{
		{name: "compact", text: "Mark Breaking Bad S1E3 watched", season: 1, episode: 3},
		{name: "spelled out", text: "Mark Breaking Bad season 1 episode 3 watched.", season: 1, episode: 3},
		{name: "spelled out with type and question mark", text: "Mark the show Breaking Bad season 1 episode 3 watched?", season: 1, episode: 3, mediaType: "show"},
		{name: "compact with exclamation mark", text: "Mark Breaking Bad S1E3 watched!", season: 1, episode: 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := parseConversationActionIntent(test.text)
			if got.action != "episode_watched" || got.title != "Breaking Bad" || got.mediaType != test.mediaType || got.season == nil || *got.season != test.season || got.number != test.episode {
				t.Fatalf("parseConversationActionIntent(%q) = %#v", test.text, got)
			}
		})
	}

	for _, text := range []string{
		"Mark Breaking Bad season 1 watched",
		"Breaking Bad season 1 episode 3 watched",
		"Mark Breaking Bad season 1 episode 3",
	} {
		if got := parseConversationActionIntent(text); got.action != "" {
			t.Errorf("parseConversationActionIntent(%q) = %#v, want no action", text, got)
		}
	}

	for _, text := range []string{"Mark this episode watched.", "Mark the next episode watched?"} {
		if got := parseConversationActionIntent(text); got.action != "episode_watched" || got.title != "" || got.season != nil || got.number != 0 {
			t.Errorf("parseConversationActionIntent(%q) = %#v, want context episode intent", text, got)
		}
	}
}
