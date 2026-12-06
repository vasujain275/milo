package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

func TestInstructionReadBudgetAllowsThreeTypedCapabilities(t *testing.T) {
	ctx := withInstructionReadBudget(context.Background())
	for _, capability := range []instructionReadCapability{
		instructionReadAccountContext,
		instructionReadDiscovery,
		instructionReadTitleSearch,
	} {
		if err := takeInstructionRead(ctx, capability); err != nil {
			t.Fatalf("take %q: %v", capability, err)
		}
	}
	if err := takeInstructionRead(ctx, instructionReadEpisodeVerification); err == nil {
		t.Fatal("fourth logical read exceeded neither budget nor error")
	}
	if err := takeInstructionRead(ctx, "unregistered"); err == nil {
		t.Fatal("unregistered capability was accepted")
	}
}

type instructionProposalFixtureModel struct{}

func (instructionProposalFixtureModel) Complete(context.Context, []model.Message) (string, error) {
	return `{"reply":"","recommendations":[],"proposal":{"key":"c1"}}`, nil
}

func TestStatelessConversationCannotReturnModelActionProposal(t *testing.T) {
	now := time.Now().UTC()
	h := &Handler{
		config:              Config{AIWorkflowsEnabled: true},
		conversation:        conversation.New(instructionProposalFixtureModel{}),
		conversationEnabled: true,
		discovery: discoveryState{hasSnapshot: true, fetchedAt: now, sections: []discoverySection{
			{Type: "movie", Items: []discoveryItem{}},
			{Type: "show", Items: []discoveryItem{}},
			{Type: "anime", Items: []discoveryItem{}},
		}},
		catalogCache: make(map[string]catalogCacheEntry),
		now:          func() time.Time { return now },
	}
	h.catalogCachePut("conversation:all:example", []catalogTitle{{ID: "71", Type: "movie", Title: "Example"}}, false, time.Minute)
	req := conversationTurnRequest{Request: conversation.Request{Text: "Add Example to my watchlist", LibraryConsent: true}}
	response, status, code := h.runConversation(context.Background(), 71, "", req, nil, nil, nil, nil, false, false, false)
	if status != 200 || code != "" || response.Proposal != nil {
		t.Fatalf("stateless action proposal = status %d code %q response %#v", status, code, response)
	}
}

func TestInstructionEvidenceHonorsCancellationAndPropagatesReadError(t *testing.T) {
	ctx, cancel := context.WithCancel(withInstructionReadBudget(context.Background()))
	cancel()
	calls := 0
	if err := runInstructionEvidence(ctx, func(context.Context) error { calls++; return nil }); !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatalf("canceled evidence load: err=%v calls=%d", err, calls)
	}

	cause := errors.New("snapshot read failed")
	err := runInstructionEvidence(withInstructionReadBudget(context.Background()), func(context.Context) error {
		calls++
		return cause
	})
	if !errors.Is(err, cause) || calls != 1 {
		t.Fatalf("evidence read error: err=%v calls=%d", err, calls)
	}
}
