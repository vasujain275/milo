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

func TestInstructionEntryRoutesPreserveStructuredAndDeterministicPrecedence(t *testing.T) {
	season := 1
	tests := []struct {
		name       string
		request    conversationTurnRequest
		fallback   bool
		wantIntent instructionIntent
		wantModel  bool
	}{
		{name: "ordinary chat is model backed", request: conversationTurnRequest{Request: conversation.Request{Text: "Tell me something"}}, wantIntent: instructionOrdinaryConversation, wantModel: true},
		{name: "exact next pick is deterministic", request: conversationTurnRequest{Request: conversation.Request{Text: "What should I watch next?"}}, wantIntent: instructionRecommendation},
		{name: "structured discussion outranks text", request: conversationTurnRequest{Request: conversation.Request{Text: "What should I watch next?"}, Discussion: &discussionRequest{Type: "show", Title: "Example", Episode: &discussionEpisode{Numbering: "season", Season: &season, Number: 2}}}, wantIntent: instructionDiscussion},
		{name: "structured discussion outranks cancel text", request: conversationTurnRequest{Request: conversation.Request{Text: "cancel"}, Discussion: &discussionRequest{Type: "movie", Title: "Example"}}, wantIntent: instructionDiscussion},
		{name: "structured next pick outranks cancel text", request: conversationTurnRequest{Request: conversation.Request{Text: "cancel"}, NextPick: &nextPickRequest{Genre: "Comedy"}}, wantIntent: instructionRecommendation},
		{name: "structured search outranks text", request: conversationTurnRequest{Request: conversation.Request{Text: "What should I watch next?"}, TitleQuery: "Example", TitleType: "movie"}, wantIntent: instructionOrdinaryConversation, wantModel: true},
		{name: "consented action proposal is model backed", request: conversationTurnRequest{Request: conversation.Request{Text: "Add Example to my watchlist", LibraryConsent: true}}, fallback: true, wantIntent: instructionWatchlistProposal, wantModel: true},
		{name: "unconsented action guidance remains deterministic", request: conversationTurnRequest{Request: conversation.Request{Text: "Add Example to my watchlist"}}, fallback: true, wantIntent: instructionWatchlistProposal},
		{name: "saved taste statement remains deterministic", request: conversationTurnRequest{Request: conversation.Request{Text: "I love comedy"}}, fallback: true, wantIntent: instructionMemoryProposal},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := conversationRoute(test.request, test.fallback)
			if got.Intent != test.wantIntent || got.RequiresModel != test.wantModel {
				t.Fatalf("route = (%q, requiresModel=%t), want (%q, requiresModel=%t)", got.Intent, got.RequiresModel, test.wantIntent, test.wantModel)
			}
		})
	}
}

func TestStructuredDiscussionPhraseDoesNotBecomeRecommendation(t *testing.T) {
	req := conversationTurnRequest{Request: conversation.Request{Text: "What should I watch next?"}, Discussion: &discussionRequest{Type: "movie", Title: "Example"}}
	if _, ok := req.nextPickIntent(); ok {
		t.Fatal("discussion text was interpreted as a next-pick request")
	}
	if err := validateNextPick(conversationTurnRequest{Request: req.Request, Discussion: req.Discussion, NextPick: &nextPickRequest{Genre: "Comedy"}}); err == nil {
		t.Fatal("conflicting structured discussion and next-pick fields were accepted")
	}
}

func TestResolveCommandCancelTraversesProductionRouter(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/commands/resolve", strings.NewReader(`{"text":"cancel"}`))
	response := httptest.NewRecorder()
	(&Handler{}).ResolveCommand(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var result commandResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.State != "canceled" {
		t.Fatalf("state = %q, want canceled", result.State)
	}
}

func TestConversationTurnRoutesNextPickToSpecialistWhenAIIsDisabled(t *testing.T) {
	now := time.Now().UTC()
	genres := []string{"Comedy"}
	h := &Handler{now: func() time.Time { return now }, discovery: discoveryState{
		hasSnapshot: true,
		fetchedAt:   now,
		sections:    []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "42", Type: "movie", Title: "Verified comedy", genres: &genres}}}},
	}}
	req := conversationTurnRequest{Request: conversation.Request{Text: "What should I watch next?", LibraryConsent: true}, NextPick: &nextPickRequest{Genre: "Comedy", MediaType: "movie"}}
	response, status, code := h.runConversation(context.Background(), 1, "", req, nil, nil, nil, nil, false, true, false)
	if status != http.StatusOK || code != "" || response.State != "completed" || len(response.Recommendations) != 1 || response.Recommendations[0].ID != "42" {
		t.Fatalf("next-pick route = (%#v, %d, %q), want the verified deterministic specialist result", response, status, code)
	}
}

func TestConversationModelGateDistinguishesDisabledAndMisconfigured(t *testing.T) {
	req := conversationTurnRequest{Request: conversation.Request{Text: "Tell me something"}}
	for _, test := range []struct {
		name      string
		config    Config
		wantState string
	}{
		{name: "operator disabled", config: Config{}, wantState: "disabled"},
		{name: "operator enabled without usable client", config: Config{AIWorkflowsEnabled: true}, wantState: "misconfigured"},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := &Handler{config: test.config}
			response, status, code := h.runConversation(context.Background(), 1, "", req, nil, nil, nil, nil, false, false, false)
			if status != http.StatusServiceUnavailable || code != "" || response.State != test.wantState {
				t.Fatalf("model gate = (%#v, %d, %q), want state %q and service unavailable", response, status, code, test.wantState)
			}
		})
	}
}

type unavailableInstructionModel struct{}

func (unavailableInstructionModel) Complete(context.Context, []model.Message) (string, error) {
	return "", model.ErrUnavailable
}

func TestConversationModelProviderFailureIsUnavailable(t *testing.T) {
	now := time.Now().UTC()
	h := &Handler{
		config:              Config{AIWorkflowsEnabled: true},
		conversation:        conversation.New(unavailableInstructionModel{}),
		conversationEnabled: true,
		now:                 func() time.Time { return now },
		discovery: discoveryState{
			hasSnapshot: true,
			fetchedAt:   now,
			updatedAt:   now,
			sections:    []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "42", Type: "movie", Title: "Verified title"}}}},
		},
	}
	response, status, code := h.runConversation(context.Background(), 1, "", conversationTurnRequest{Request: conversation.Request{Text: "Tell me something"}}, nil, nil, nil, nil, false, true, false)
	if status != http.StatusServiceUnavailable || code != "" || response.State != "unavailable" || len(response.Recommendations) != 0 {
		t.Fatalf("provider failure = (%#v, %d, %q), want unavailable without a fallback", response, status, code)
	}
}

func TestSavedTurnReplayRedactsOnlyUnavailableModelDerivedOutput(t *testing.T) {
	modelTurn := savedConversationTurn{State: "completed", Reply: "private model reply", Recommendations: []conversation.Recommendation{{ID: "7", Title: "Private title"}}, Proposal: &conversationProposalDTO{}}
	redactUnavailableModelTurn(&modelTurn, conversationTurnRequest{Request: conversation.Request{Text: "Suggest a show", LibraryConsent: true}}, AIWorkflowsDisabled)
	if modelTurn.State != "disabled" || modelTurn.Reply != "" || len(modelTurn.Recommendations) != 0 || modelTurn.Proposal != nil || !modelTurn.modelOutputRedacted {
		t.Fatalf("model-derived replay was not fully redacted: %#v", modelTurn)
	}

	deterministic := savedConversationTurn{State: "completed", Reply: "grounded pick", Recommendations: []conversation.Recommendation{{ID: "42", Title: "Verified comedy"}}}
	request := conversationTurnRequest{Request: conversation.Request{Text: "What should I watch next?", LibraryConsent: true}, NextPick: &nextPickRequest{Genre: "Comedy", MediaType: "movie"}}
	redactUnavailableModelTurn(&deterministic, request, AIWorkflowsDisabled)
	if deterministic.State != "completed" || deterministic.Reply != "grounded pick" || len(deterministic.Recommendations) != 1 || deterministic.modelOutputRedacted {
		t.Fatalf("deterministic replay was incorrectly redacted: %#v", deterministic)
	}

	misconfigured := savedConversationTurn{State: "completed", Reply: "private model reply"}
	redactUnavailableModelTurn(&misconfigured, conversationTurnRequest{Request: conversation.Request{Text: "Suggest a show"}}, AIWorkflowsMisconfigured)
	if misconfigured.State != "misconfigured" || misconfigured.Reply != "" {
		t.Fatalf("misconfigured replay state = %#v, want redacted misconfigured state", misconfigured)
	}
}
