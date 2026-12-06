package auth

import (
	"testing"
	"time"

	"github.com/vasujain275/milo/internal/conversation"
)

func TestInstructionContractVocabularyAndBudgets(t *testing.T) {
	intents := []instructionIntent{
		instructionCancel,
		instructionCommandNextUp,
		instructionCommandMarkWatched,
		instructionRecommendation,
		instructionDiscussion,
		instructionWatchlistProposal,
		instructionEpisodeWatchedProposal,
		instructionMemoryProposal,
		instructionOrdinaryConversation,
		instructionClarify,
		instructionUnsupported,
	}
	if instructionContractVersion != 1 {
		t.Fatalf("contract version = %d, want 1", instructionContractVersion)
	}
	if len(intents) != 11 {
		t.Fatalf("contract has %d intents, want 11", len(intents))
	}
	if instructionMaxModelCalls != 1 || instructionMaxReads != 3 || instructionMaxOutputTokens != 200 || instructionRequestDeadline != 8*time.Second {
		t.Fatalf("unexpected router ceilings: calls=%d reads=%d output=%d deadline=%s", instructionMaxModelCalls, instructionMaxReads, instructionMaxOutputTokens, instructionRequestDeadline)
	}
	if instructionMaxGeneralInputTokens != 1200 || instructionMaxRecommendationInputTokens != 2000 {
		t.Fatalf("unexpected input ceilings: general=%d recommendation=%d", instructionMaxGeneralInputTokens, instructionMaxRecommendationInputTokens)
	}
}

func TestInstructionInventoryMatchesCurrentCommandPhrases(t *testing.T) {
	tests := []struct {
		text   string
		intent commandIntent
	}{
		{"cancel", commandCancel},
		{"cancel that", commandCancel},
		{"never mind", commandCancel},
		{"nevermind", commandCancel},
		{"stop", commandCancel},
		{"what's next", commandNextUp},
		{"what is next", commandNextUp},
		{"what's next up", commandNextUp},
		{"what is next up", commandNextUp},
		{"what comes next", commandNextUp},
		{"mark this episode watched", commandContextualMark},
		{"mark it watched", commandContextualMark},
		{"watch this episode", commandContextualMark},
		{"mark that episode watched", commandContextualMark},
		{"mark Arcane watched", commandMark},
		{"set Arcane watched", commandMark},
		{"don't mark Arcane watched", commandUnsupported},
		{"mark Arcane watched and add it to my watchlist", commandUnsupported},
	}
	for _, test := range tests {
		t.Run(test.text, func(t *testing.T) {
			got, _, _ := parseCommand(test.text)
			if got != test.intent {
				t.Fatalf("parseCommand(%q) = %v, want %v", test.text, got, test.intent)
			}
		})
	}
}

func TestInstructionInventoryMatchesCurrentConversationPrecedence(t *testing.T) {
	phrases := []string{"what next", "what should i watch next", "what should i watch", "what do you recommend next", "recommend something to watch next"}
	for _, phrase := range phrases {
		t.Run(phrase, func(t *testing.T) {
			if _, ok := (conversationTurnRequest{Request: conversation.Request{Text: phrase}}).nextPickIntent(); !ok {
				t.Fatalf("current next-pick phrase %q was not recognized", phrase)
			}
		})
	}

	structured := &nextPickRequest{Genre: "comedy"}
	req := conversationTurnRequest{Request: conversation.Request{Text: "ordinary chat"}, NextPick: structured}
	got, ok := req.nextPickIntent()
	if !ok || got != structured {
		t.Fatalf("structured next_pick did not take precedence: got=%#v ok=%v", got, ok)
	}
	if _, ok := (conversationTurnRequest{Request: conversation.Request{Text: "what should I watch tomorrow?"}}).nextPickIntent(); ok {
		t.Fatal("unsupported paraphrase unexpectedly became next-pick")
	}
}
