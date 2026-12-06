package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/vasujain275/milo/internal/conversation"
)

func TestRunInstructionActionProposalValidatesBoundedProposal(t *testing.T) {
	validProposal := func(action string) *conversation.ActionProposal {
		return &conversation.ActionProposal{
			Candidate: conversation.Candidate{ID: "91", Type: "show", Title: "Fixture Show"},
			Offer:     conversation.ActionOffer{Action: action},
		}
	}
	tests := []struct {
		name    string
		intent  instructionIntent
		result  conversationResult
		wantErr bool
	}{
		{
			name:   "no proposal remains a safe abstention",
			intent: instructionWatchlistProposal,
			result: conversationResult{Response: conversation.Response{State: "completed"}, Status: 200},
		},
		{
			name:   "provider failure without proposal is preserved",
			intent: instructionEpisodeWatchedProposal,
			result: conversationResult{Response: conversation.Response{State: "unavailable"}, Status: 503, Code: "conversation_unavailable"},
		},
		{
			name:   "valid watchlist proposal",
			intent: instructionWatchlistProposal,
			result: conversationResult{Response: conversation.Response{State: "completed", Proposal: validProposal("watchlist")}, Status: 200},
		},
		{
			name:    "wrong action for route",
			intent:  instructionWatchlistProposal,
			result:  conversationResult{Response: conversation.Response{State: "completed", Proposal: validProposal("episode_watched")}, Status: 200},
			wantErr: true,
		},
		{
			name:    "malformed target",
			intent:  instructionEpisodeWatchedProposal,
			result:  conversationResult{Response: conversation.Response{State: "completed", Proposal: &conversation.ActionProposal{Candidate: conversation.Candidate{ID: "91", Type: "unknown", Title: "Fixture Show"}, Offer: conversation.ActionOffer{Action: "episode_watched"}}}, Status: 200},
			wantErr: true,
		},
		{
			name:    "proposal only accompanies completed response",
			intent:  instructionEpisodeWatchedProposal,
			result:  conversationResult{Response: conversation.Response{State: "failed", Proposal: validProposal("episode_watched")}, Status: 200},
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := runInstructionActionProposal(context.Background(), test.intent, func(context.Context) conversationResult {
				return test.result
			})
			if (err != nil) != test.wantErr {
				t.Fatalf("runInstructionActionProposal() error = %v, wantErr %v", err, test.wantErr)
			}
			if err == nil && (got.Status != test.result.Status || got.Code != test.result.Code || got.Response.State != test.result.Response.State) {
				t.Fatalf("result = %#v, want %#v", got, test.result)
			}
		})
	}
}

func TestRunInstructionActionProposalRejectsInvalidRouteAndHonorsCancellation(t *testing.T) {
	calls := 0
	run := func(context.Context) conversationResult {
		calls++
		return conversationResult{}
	}
	if _, err := runInstructionActionProposal(context.Background(), instructionOrdinaryConversation, run); !errors.Is(err, errInvalidActionProposalRoute) {
		t.Fatalf("invalid route error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runInstructionActionProposal(ctx, instructionWatchlistProposal, run); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context error = %v", err)
	}
	if calls != 0 {
		t.Fatalf("callback calls = %d, want 0", calls)
	}
}

func TestRunInstructionActionProposalStopsAfterCallbackCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	called := false
	_, err := runInstructionActionProposal(ctx, instructionEpisodeWatchedProposal, func(context.Context) conversationResult {
		called = true
		cancel()
		return conversationResult{Response: conversation.Response{State: "completed"}, Status: 200}
	})
	if !called || !errors.Is(err, context.Canceled) {
		t.Fatalf("callback called = %v, error = %v", called, err)
	}
}
