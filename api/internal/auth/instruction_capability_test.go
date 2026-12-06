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

func TestTonightAICapability(t *testing.T) {
	client, err := model.New(model.Config{Provider: "openai", APIKey: "fixture-key", Model: "fixture-model"})
	if err != nil {
		t.Fatal(err)
	}
	disabledClient, err := model.New(model.Config{Provider: "disabled"})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		handler *Handler
		want    TonightAICapability
	}{
		{name: "default disabled", handler: &Handler{}, want: TonightAIDisabled},
		{name: "enabled without client is misconfigured", handler: &Handler{config: Config{TonightAIEnabled: true}}, want: TonightAIMisconfigured},
		{name: "enabled with usable client", handler: &Handler{config: Config{TonightAIEnabled: true}, conversation: conversation.New(client), conversationEnabled: true}, want: TonightAIAvailable},
		{name: "disabled provider is misconfigured", handler: &Handler{config: Config{TonightAIEnabled: true}, conversation: conversation.New(disabledClient)}, want: TonightAIMisconfigured},
		{name: "disabled despite usable client", handler: &Handler{conversation: conversation.New(client), conversationEnabled: true}, want: TonightAIDisabled},
		{name: "ordinary AI flag does not enable tonight AI", handler: &Handler{config: Config{AIWorkflowsEnabled: true}, conversation: conversation.New(client), conversationEnabled: true}, want: TonightAIDisabled},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := test.handler.TonightAICapability()
			if got != test.want {
				t.Fatalf("TonightAICapability() = %q, want %q", got, test.want)
			}
		})
	}

	// Tonight's Pick is an independent opt-in; its flag does not enable shared AI workflows.
	h := &Handler{config: Config{TonightAIEnabled: true}, conversation: conversation.New(client), conversationEnabled: true}
	if got := h.TonightAICapability(); got != TonightAIAvailable {
		t.Fatalf("TonightAICapability() = %q, want available", got)
	}
	if got := h.AIWorkflowsCapability(); got != AIWorkflowsDisabled {
		t.Fatalf("AIWorkflowsCapability() = %q, want disabled", got)
	}
}
