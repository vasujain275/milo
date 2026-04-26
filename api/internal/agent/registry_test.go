package agent

import (
	"context"
	"encoding/json"
	"testing"
)

func TestRegistryRegisterValidatesNameDuplicateAndSchema(t *testing.T) {
	reg := NewRegistry()

	if err := reg.Register(Tool{Name: "", InputSchema: json.RawMessage(`{"type":"object"}`)}); err == nil {
		t.Fatal("Register() error = nil, want name validation error")
	}
	if err := reg.Register(Tool{Name: "read", InputSchema: json.RawMessage(`not-json`)}); err == nil {
		t.Fatal("Register() error = nil, want schema validation error")
	}
	if err := reg.Register(Tool{Name: "read", InputSchema: json.RawMessage(`{"type":"object"}`)}); err != nil {
		t.Fatalf("Register() error = %v, want nil", err)
	}
	if err := reg.Register(Tool{Name: "read", InputSchema: json.RawMessage(`{"type":"object"}`)}); err == nil {
		t.Fatal("Register() error = nil, want duplicate error")
	}
}

func TestRegistryToolsConvertsToGoAITools(t *testing.T) {
	reg := NewRegistry()
	called := false
	if err := reg.Register(Tool{
		Name:        "read",
		Description: "Read a file",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`),
		Execute: func(_ context.Context, input json.RawMessage) (string, error) {
			called = string(input) == `{"path":"a.txt"}`
			return "ok", nil
		},
	}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	tools := reg.Tools()
	if len(tools) != 1 {
		t.Fatalf("len(tools) = %d, want 1", len(tools))
	}
	if tools[0].Name != "read" || tools[0].Description != "Read a file" {
		t.Fatalf("tool = %+v, want converted name/description", tools[0])
	}
	if string(tools[0].InputSchema) != `{"type":"object","properties":{"path":{"type":"string"}}}` {
		t.Fatalf("tool.InputSchema = %s", tools[0].InputSchema)
	}
	if tools[0].Execute == nil {
		t.Fatal("tool.Execute = nil, want callable tool")
	}
	if _, err := tools[0].Execute(context.Background(), json.RawMessage(`{"path":"a.txt"}`)); err != nil {
		t.Fatalf("tool.Execute() error = %v", err)
	}
	if !called {
		t.Fatal("tool.Execute() did not receive the expected input")
	}
}
