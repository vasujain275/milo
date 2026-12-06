package auth

import (
	"testing"

	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

func TestAIWorkflowsCapability(t *testing.T) {
	client, err := model.New(model.Config{Provider: "openai", APIKey: "fixture-key", Model: "fixture-model"})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		handler *Handler
		want    AIWorkflowsCapability
	}{
		{name: "default disabled", handler: &Handler{}, want: AIWorkflowsDisabled},
		{name: "opted in without client", handler: &Handler{config: Config{AIWorkflowsEnabled: true}}, want: AIWorkflowsMisconfigured},
		{name: "opted in with provider", handler: &Handler{config: Config{AIWorkflowsEnabled: true}, conversation: conversation.New(client), conversationEnabled: true}, want: AIWorkflowsAvailable},
		{name: "disabled despite provider", handler: &Handler{conversation: conversation.New(client), conversationEnabled: true}, want: AIWorkflowsDisabled},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.handler.AIWorkflowsCapability(); got != test.want {
				t.Fatalf("AIWorkflowsCapability() = %q, want %q", got, test.want)
			}
			if got := test.handler.AIWorkflowsAvailable(); got != (test.want == AIWorkflowsAvailable) {
				t.Fatalf("AIWorkflowsAvailable() = %t", got)
			}
		})
	}
}
