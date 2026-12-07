package auth

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
)

func TestConversationTonightRequestIDIsStableAndOwnerScoped(t *testing.T) {
	threadID, turnID := uuid.New(), uuid.New()
	chat := conversationTurnRequest{threadID: threadID, TurnID: turnID.String()}
	first, err := conversationTonightRequestID(chat, 10)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := conversationTonightRequestID(chat, 10)
	if err != nil || first != replay {
		t.Fatalf("saved retry ID changed: first=%s replay=%s err=%v", first, replay, err)
	}
	otherOwner, err := conversationTonightRequestID(chat, 11)
	if err != nil || first == otherOwner {
		t.Fatalf("saved receipt ID crossed owners: first=%s other=%s err=%v", first, otherOwner, err)
	}
}

func TestConversationTonightFailureIsTypedAndNeverClaimsAIResult(t *testing.T) {
	response := conversationResponseFromTonightAI(conversation.Response{State: "completed", Recommendations: []conversation.Recommendation{}}, tonightAIErrorResponse("provider_unavailable"), uuid.Nil)
	if response.NextPickSource != "" || response.NextPickStatus != "provider_unavailable" || len(response.Recommendations) != 0 || response.Reply == "" {
		t.Fatalf("provider failure response was not honest and typed: %#v", response)
	}
}

func TestTonightRequestAbsentAIFieldsPreserveLegacyJSON(t *testing.T) {
	req := tonightRequest{RequestID: "request-1"}
	encoded, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"request_id":"request-1","media_types":null,"constraints":{"available_minutes":null,"episode_count":null,"mood":null,"together":null,"viewer_count":null,"content_limits":null,"group_prompt":null},"use_taste_profile":false,"clear_constraints":null,"refine_from":null,"refinement_kind":""}`
	if string(encoded) != want {
		t.Fatalf("legacy Tonight request JSON changed:\n got %s\nwant %s", encoded, want)
	}
}

func TestAdmitTonightAIIsBoundedPerAccountAndInstance(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	h := &Handler{now: func() time.Time { return now }}
	for i := 0; i < 4; i++ {
		if !h.admitTonightAI(101) {
			t.Fatalf("account request %d unexpectedly rejected", i+1)
		}
	}
	if h.admitTonightAI(101) {
		t.Fatal("fifth request for one account was admitted")
	}
	if !h.admitTonightAI(102) {
		t.Fatal("another account was incorrectly rate limited")
	}
	for i := 0; i < 55; i++ {
		if !h.admitTonightAI(int64(200 + i)) {
			t.Fatalf("instance request %d unexpectedly rejected", i+1)
		}
	}
	if h.admitTonightAI(999) {
		t.Fatal("instance request limit was not enforced")
	}
	now = now.Add(time.Minute)
	if !h.admitTonightAI(101) {
		t.Fatal("expired starts continued to consume account quota")
	}
}

func TestTonightAIStatusHTTPMapping(t *testing.T) {
	cases := map[string]int{
		"success":               200,
		"no_fit":                200,
		"insufficient_evidence": 200,
		"invalid_model_output":  200,
		"disabled":              503,
		"misconfigured":         503,
		"provider_unavailable":  503,
		"timeout":               504,
		"stale_evidence":        409,
		"conflict":              409,
		"in_progress":           409,
		"indeterminate":         409,
	}
	for status, want := range cases {
		if got := tonightAIHTTPStatus(status); got != want {
			t.Errorf("tonightAIHTTPStatus(%q) = %d, want %d", status, got, want)
		}
	}
}
