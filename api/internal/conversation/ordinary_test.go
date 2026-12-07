package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/vasujain275/milo/internal/conversation/model"
)

func TestPrepareOrdinaryBoundsSerializedMessagesAndKeepsConsentOffFieldsAbsent(t *testing.T) {
	client := &fakeClient{}
	service := New(client)
	contextMessages := []model.Message{
		{Role: "user", Content: strings.Repeat("界", 600)},
		{Role: "assistant", Content: strings.Repeat("🙂", 100)},
	}
	candidates := make([]Candidate, maxCandidates)
	for i := range candidates {
		candidates[i] = Candidate{ID: strconvTestID(i + 1), Type: "movie", Title: strings.Repeat("映", 80), Reason: "private evidence"}
	}
	prepared, err := service.PrepareOrdinary(Request{
		Text: "What should I watch?", Context: contextMessages, ContextConsent: true,
	}, candidates, map[string]int{"movie": 12})
	if err != nil {
		t.Fatal(err)
	}
	serialized, err := json.Marshal(prepared.messages)
	if err != nil {
		t.Fatal(err)
	}
	if len(serialized) > ordinaryMessageBudget || len(serialized)+ordinaryFramingReserve > ordinaryInputBudgetBytes {
		t.Fatalf("serialized messages exceed budget: %d bytes", len(serialized))
	}
	var prompt map[string]json.RawMessage
	if err := json.Unmarshal([]byte(prepared.messages[len(prepared.messages)-1].Content), &prompt); err != nil {
		t.Fatal(err)
	}
	if _, exists := prompt["library_signals"]; exists {
		t.Fatal("library signals included without library consent")
	}
	if _, exists := prepared.allowed["c1"]; !exists {
		t.Fatal("first candidate was dropped before later optional context/candidates")
	}
	var promptCandidates struct {
		Candidates []Candidate `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(prepared.messages[len(prepared.messages)-1].Content), &promptCandidates); err != nil {
		t.Fatal(err)
	}
	if len(promptCandidates.Candidates) == 0 || promptCandidates.Candidates[0].Title != strings.Repeat("映", 64) {
		t.Fatalf("multibyte candidate title was not rune-trimmed: %#v", promptCandidates.Candidates)
	}
	for key, candidate := range prepared.allowed {
		if strings.HasPrefix(key, "c") && candidate.ID == "" {
			t.Fatalf("candidate key lost verified identity: %q %#v", key, candidate)
		}
	}
}

func TestPrepareOrdinaryKeepsCandidateIdentityAndConsentGatedSignals(t *testing.T) {
	service := New(&fakeClient{})
	prepared, err := service.PrepareOrdinary(Request{Text: "Pick one", LibraryConsent: true}, []Candidate{
		{ID: "42", Type: "show", Title: "Original title", Reason: "verified reason"},
	}, map[string]int{"show": 9, "movie": -1})
	if err != nil {
		t.Fatal(err)
	}
	var prompt struct {
		LibrarySignals map[string]int `json:"library_signals"`
		Candidates     []Candidate    `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(prepared.messages[len(prepared.messages)-1].Content), &prompt); err != nil {
		t.Fatal(err)
	}
	if len(prompt.Candidates) != 1 || prompt.Candidates[0].Key != "c1" || prompt.Candidates[0].Title != "Original title" {
		t.Fatalf("candidate prompt = %#v", prompt.Candidates)
	}
	if prompt.LibrarySignals["show"] != 9 || len(prompt.LibrarySignals) != 1 {
		t.Fatalf("consented signals = %#v", prompt.LibrarySignals)
	}
	resolved := service.ValidateOrdinaryOutput(prepared, `{"reply":"ignored","recommendations":[{"key":"c1","reason":"invented"}]}`)
	if len(resolved.Recommendations) != 1 || resolved.Recommendations[0].ID != "42" || resolved.Recommendations[0].Reason != "verified reason" {
		t.Fatalf("server candidate/evidence was not retained: %#v", resolved)
	}
}

func TestSelectOrdinaryUsesOneBoundedModelCall(t *testing.T) {
	client := &boundedFakeClient{fakeClient: fakeClient{content: `{"recommendations":[]}`}}
	service := New(client)
	prepared, err := service.PrepareOrdinary(Request{Text: "Explain this"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SelectOrdinary(context.Background(), prepared); err != nil {
		t.Fatal(err)
	}
	if client.maxTokens != 200 || client.calls != 1 {
		t.Fatalf("ordinary selector maxTokens=%d calls=%d", client.maxTokens, client.calls)
	}
}

func TestOrdinaryStagesRejectRequiredTextOverBudgetAndPreserveCancellation(t *testing.T) {
	client := &fakeClient{}
	service := New(client)
	if _, err := service.PrepareOrdinary(Request{Text: strings.Repeat("界", 500)}, nil, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("oversize required text error = %v", err)
	}
	if client.calls != 0 {
		t.Fatalf("oversize input reached model %d times", client.calls)
	}
	prepared, err := service.PrepareOrdinary(Request{Text: "Explain this"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client.err = context.Canceled
	if _, err := service.SelectOrdinary(ctx, prepared); !errors.Is(err, context.Canceled) {
		t.Fatalf("selector cancellation error = %v", err)
	}
	response, err := service.Run(ctx, 5, Request{Text: "Explain this"}, nil, nil)
	if err != nil || response.State != "canceled" {
		t.Fatalf("Run cancellation response=%#v err=%v", response, err)
	}
}

func strconvTestID(value int) string {
	return strconv.Itoa(value)
}
