package auth

import (
	"context"
	"net/http"
	"testing"

	"github.com/vasujain275/milo/internal/conversation"
)

func TestConversationClarificationRoutesUnsafeCompounds(t *testing.T) {
	tests := []struct {
		name string
		text string
		want instructionIntent
	}{
		{name: "read then write", text: "What should I watch next and add it to my watchlist?", want: instructionClarify},
		{name: "read and incomplete write", text: "Find a movie and maybe add it to my watchlist", want: instructionClarify},
		{name: "two writes", text: "Add Arrival to my watchlist and mark Spirited Away watched", want: instructionClarify},
		{name: "noisy compound", text: "Tell me about Dune, and then please add it to my watchlist", want: instructionClarify},
		{name: "two reads", text: "Find Dune and tell me about Arrival", want: instructionClarify},
		{name: "oversized bundle", text: "Find Dune and tell me about Arrival and show me Alien and recommend Blade Runner and add it to my watchlist", want: instructionClarify},
		{name: "title connector remains one read", text: "Tell me about Love and Monsters", want: instructionOrdinaryConversation},
		{name: "valid title connector remains one write", text: "Add Love and Monsters to my watchlist", want: instructionWatchlistProposal},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := conversationTurnRequest{Request: conversation.Request{Text: test.text}}
			got := conversationRoute(req, true)
			if got.Intent != test.want {
				t.Fatalf("route = %q, want %q", got.Intent, test.want)
			}
			if got.Intent == instructionClarify && got.RequiresModel {
				t.Fatal("clarification branch unexpectedly requires a model")
			}
		})
	}
}

func TestConversationClarificationUsesExplicitStructuredSelection(t *testing.T) {
	req := conversationTurnRequest{
		Request:  conversation.Request{Text: "What should I watch next and add it to my watchlist?"},
		NextPick: &nextPickRequest{Genre: "Comedy", MediaType: "movie"},
	}
	if got := conversationRoute(req, true).Intent; got != instructionRecommendation {
		t.Fatalf("typed selection route = %q, want recommendation", got)
	}
	req = conversationTurnRequest{Request: conversation.Request{Text: "Find Dune and add it to my watchlist?"}, TitleQuery: "Dune", TitleType: "movie"}
	if got := conversationRoute(req, true).Intent; got != instructionOrdinaryConversation {
		t.Fatalf("typed search route = %q, want ordinary conversation", got)
	}
}

func TestUnsafeCompoundRunsClarifyBranchWithoutModelOrProposal(t *testing.T) {
	for _, text := range []string{
		"What should I watch next and add it to my watchlist?",
		"Find Dune and tell me about Arrival",
		"Find Dune and tell me about Arrival and show me Alien and recommend Blade Runner and add it to my watchlist",
	} {
		t.Run(text, func(t *testing.T) {
			modelClient := &countingConversationModel{}
			h := &Handler{config: Config{AIWorkflowsEnabled: true}, conversation: conversation.New(modelClient), conversationEnabled: true}
			req := conversationTurnRequest{Request: conversation.Request{Text: text, LibraryConsent: true}}
			response, status, code := h.runConversation(context.Background(), 1, "", req, nil, nil, nil, nil, false, false, true)
			if status != http.StatusOK || code != "" || response.State != "completed" || response.Reply != "Which one should I handle first?" || response.Proposal != nil || len(response.Recommendations) != 0 {
				t.Fatalf("clarification response = (%#v, %d, %q)", response, status, code)
			}
			if modelClient.calls != 0 {
				t.Fatalf("unsafe bundle called the model %d times", modelClient.calls)
			}
		})
	}
}
