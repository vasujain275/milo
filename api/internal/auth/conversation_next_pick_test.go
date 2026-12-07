package auth

import (
	"context"
	"testing"
	"time"

	"github.com/vasujain275/milo/internal/conversation"
)

func TestValidateNextPickCanonicalizesBoundedOptions(t *testing.T) {
	request := conversationTurnRequest{NextPick: &nextPickRequest{Genre: " science   fiction ", MediaType: "anime"}}
	if err := validateNextPick(request); err != nil {
		t.Fatal(err)
	}
	if request.NextPick.Genre != "Science Fiction" {
		t.Fatalf("canonical genre = %q", request.NextPick.Genre)
	}
	for _, invalid := range []conversationTurnRequest{
		{NextPick: &nextPickRequest{Genre: "horror"}},
		{NextPick: &nextPickRequest{MediaType: "all"}},
		{NextPick: &nextPickRequest{Genre: "Comedy"}, TitleQuery: "Some title"},
		{NextPickMode: "surprise"},
	} {
		if err := validateNextPick(invalid); err == nil {
			t.Fatalf("invalid next-pick request accepted: %#v", invalid)
		}
	}
}

func TestNextPickUsesVerifiedGenreAndClassifiesHardExclusionsAsNoFit(t *testing.T) {
	now := time.Now().UTC()
	genres := []string{"Comedy"}
	item := discoveryItem{ID: "42", Type: "movie", Title: "Verified comedy", genres: &genres}
	h := &Handler{now: func() time.Time { return now }, discovery: discoveryState{
		hasSnapshot: true, fetchedAt: now,
		sections: []discoverySection{{Type: "movie", Items: []discoveryItem{item}}},
	}}
	req := conversationTurnRequest{Request: conversation.Request{LibraryConsent: true}}
	pick := &nextPickRequest{Genre: "Comedy", MediaType: "movie"}
	response := h.runNextPick(context.Background(), "", req, nil, nil, nil, false, true, pick)
	if len(response.Recommendations) != 1 || response.Recommendations[0].Reason != "Matches the Comedy genre you asked for." {
		t.Fatalf("verified direct genre did not ground a pick: %#v", response)
	}
	avoided := []tasteSignal{{Kind: "genre", Value: "Comedy", Weight: 1, Scope: "all", Polarity: "avoid", Hard: true, Source: "user_explicit", EvidenceID: "private-evidence"}}
	response = h.runNextPick(context.Background(), "", req, nil, avoided, []directFeedbackSignal{{MediaType: "movie", ItemID: 42, Action: "not_for_me"}}, true, true, pick)
	if len(response.Recommendations) != 0 || response.Reply != nextPickNoFitReply {
		t.Fatalf("fully excluded genre candidate did not return no_fit: %#v", response)
	}
}

func TestNextPickIntentUsesOnlyBoundedExactPhrases(t *testing.T) {
	for _, text := range []string{"what next?", "What should I watch next?", "what do you recommend next"} {
		if _, ok := (conversationTurnRequest{Request: conversation.Request{Text: text}}).nextPickIntent(); !ok {
			t.Fatalf("bounded request %q not recognized", text)
		}
	}
	for _, text := range []string{"we liked that movie", "I like comedy", "What happens next in the finale?"} {
		if _, ok := (conversationTurnRequest{Request: conversation.Request{Text: text}}).nextPickIntent(); ok {
			t.Fatalf("non-request text %q recognized as next pick", text)
		}
	}
}
