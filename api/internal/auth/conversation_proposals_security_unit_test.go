package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestConversationProposalReceiptOmitsModelSelectedTarget(t *testing.T) {
	operationID := uuid.NewString()
	item := conversationProposalDTO{
		ID: "proposal-id", State: "claimed", Action: "watchlist",
		Target:    conversationProposalTarget{Type: "movie", ID: "123", Title: "Private title"},
		ExpiresAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), OperationID: &operationID,
	}
	receipt, err := json.Marshal(conversationProposalReceipt(item))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(receipt), "Private title") || strings.Contains(string(receipt), `"target"`) || strings.Contains(string(receipt), `"action"`) {
		t.Fatalf("receipt disclosed AI-selected proposal data: %s", receipt)
	}
	if !strings.Contains(string(receipt), operationID) || !strings.Contains(string(receipt), `"state":"claimed"`) {
		t.Fatalf("receipt lost durable operation status: %s", receipt)
	}
}

func TestConversationProposalCapabilityErrorStatus(t *testing.T) {
	h := &Handler{config: Config{AIWorkflowsEnabled: true}}
	recorder := httptest.NewRecorder()
	h.writeConversationProposalCapabilityError(recorder)
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), "ai_workflows_misconfigured") {
		t.Fatalf("misconfigured capability response = %d %s", recorder.Code, recorder.Body.String())
	}
}
