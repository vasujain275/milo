package auth

import (
	"context"
	"reflect"
	"testing"

	"github.com/vasujain275/milo/internal/conversation"
)

func TestOrdinaryConversationFlowRunsBoundedStagesBeforePersistence(t *testing.T) {
	var stages []string
	released := false
	flowResult, err := runOrdinaryConversationFlow(context.Background(), ordinaryConversationFlowHooks{
		validateTurn: func(context.Context) (func(), conversationResult, error) {
			stages = append(stages, "ValidateTurn")
			return func() { released = true }, conversationResult{}, nil
		},
		assemble: func(context.Context) (conversation.Request, map[string]int, error) {
			stages = append(stages, "AssembleConsentedContext")
			return conversation.Request{Text: "explain this"}, map[string]int{}, nil
		},
		retrieve: func(_ context.Context, _ conversation.Request, _ map[string]int) ([]conversation.Candidate, conversationResult, error) {
			stages = append(stages, "RetrieveCandidates")
			return []conversation.Candidate{{ID: "1", Type: "show", Title: "Example"}}, conversationResult{}, nil
		},
		prepare: func(_ conversation.Request, _ []conversation.Candidate, _ map[string]int) (conversation.PreparedOrdinaryTurn, error) {
			stages = append(stages, "SelectBoundedResponse.prepare")
			return conversation.PreparedOrdinaryTurn{}, nil
		},
		selectOutput: func(context.Context, conversation.PreparedOrdinaryTurn) (string, error) {
			stages = append(stages, "SelectBoundedResponse.select")
			return "raw output", nil
		},
		validate: func(_ conversation.PreparedOrdinaryTurn, raw string) conversation.Response {
			stages = append(stages, "ValidateOutput")
			if raw != "raw output" {
				t.Fatalf("ValidateOutput got %q", raw)
			}
			return conversation.Response{State: "completed", Reply: "grounded response", Recommendations: []conversation.Recommendation{}}
		},
		persist: func(_ context.Context, result conversationResult) (conversationResult, error) {
			stages = append(stages, "PersistTurn")
			if result.Response.Reply != "grounded response" {
				t.Fatalf("persist saw unvalidated response: %#v", result.Response)
			}
			result.Response.Reply = "persisted response"
			return result, nil
		},
	})
	if err != nil {
		t.Fatalf("runOrdinaryConversationFlow() error = %v", err)
	}
	want := []string{"ValidateTurn", "AssembleConsentedContext", "RetrieveCandidates", "SelectBoundedResponse.prepare", "SelectBoundedResponse.select", "ValidateOutput", "PersistTurn"}
	if !reflect.DeepEqual(stages, want) {
		t.Fatalf("stages = %v, want %v", stages, want)
	}
	if !released {
		t.Fatal("conversation turn release was not called")
	}
	if flowResult.Response.Reply != "persisted response" || flowResult.Status != 200 {
		t.Fatalf("flow result = %#v", flowResult)
	}
}

func TestOrdinaryConversationFlowSkipsPersistenceForInvalidTerminalResponse(t *testing.T) {
	persisted := false
	flowResult, err := runOrdinaryConversationFlow(context.Background(), ordinaryConversationFlowHooks{
		validateTurn: func(context.Context) (func(), conversationResult, error) { return nil, conversationResult{}, nil },
		assemble:     func(context.Context) (conversation.Request, map[string]int, error) { return conversation.Request{Text: "hello"}, nil, nil },
		retrieve:     func(context.Context, conversation.Request, map[string]int) ([]conversation.Candidate, conversationResult, error) { return nil, conversationResult{}, nil },
		prepare:      func(conversation.Request, []conversation.Candidate, map[string]int) (conversation.PreparedOrdinaryTurn, error) { return conversation.PreparedOrdinaryTurn{}, nil },
		selectOutput: func(context.Context, conversation.PreparedOrdinaryTurn) (string, error) { return "raw", nil },
		validate:     func(conversation.PreparedOrdinaryTurn, string) conversation.Response { return conversation.Response{State: "failed", Recommendations: []conversation.Recommendation{}} },
		persist: func(context.Context, conversationResult) (conversationResult, error) {
			persisted = true
			return conversationResult{}, nil
		},
	})
	if err != nil {
		t.Fatalf("runOrdinaryConversationFlow() error = %v", err)
	}
	if persisted {
		t.Fatal("persistence ran for a non-completed model response")
	}
	if flowResult.Response.State != "failed" || flowResult.Status != 500 {
		t.Fatalf("flow result = %#v", flowResult)
	}
}
