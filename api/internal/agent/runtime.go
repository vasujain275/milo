package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	pf "github.com/The-Pocket/PocketFlow-Go"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider"
	"github.com/zendev-sh/goai/provider/google"
)

const defaultSystemPrompt = "You are Milo, a concise movie and anime recommendation assistant. Answer directly and keep it short."

type toolEventDeduper struct {
	mu   sync.Mutex
	seen map[string]struct{}
}

func newToolEventDeduper() *toolEventDeduper {
	return &toolEventDeduper{seen: make(map[string]struct{})}
}

func (d *toolEventDeduper) Allow(event Event) bool {
	key, ok := toolEventKey(event)
	if !ok {
		return true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, exists := d.seen[key]; exists {
		return false
	}
	d.seen[key] = struct{}{}
	return true
}

func toolEventKey(event Event) (string, bool) {
	switch event.Type {
	case "tool_call":
		if event.ToolCall == nil {
			return "", false
		}
		toolCall := event.ToolCall
		if id := strings.TrimSpace(toolCall.ID); id != "" {
			return "tool_call:id:" + id, true
		}
		if input := strings.TrimSpace(string(toolCall.Input)); input != "" {
			return "tool_call:fallback:" + strings.TrimSpace(toolCall.Name) + "|" + input, true
		}
		if name := strings.TrimSpace(toolCall.Name); name != "" {
			return "tool_call:name:" + name, true
		}
	case "tool_result":
		if event.ToolResult == nil {
			return "", false
		}
		toolResult := event.ToolResult
		if id := strings.TrimSpace(toolResult.ID); id != "" {
			return "tool_result:id:" + id, true
		}
		if name := strings.TrimSpace(toolResult.Name); name != "" {
			return "tool_result:name:" + name, true
		}
	}
	return "", false
}

type streamHandle interface {
	Stream() <-chan provider.StreamChunk
	Err() error
}

type streamTextFunc func(ctx context.Context, model provider.LanguageModel, opts ...goai.Option) (streamHandle, error)

type Runtime struct {
	model      string
	apiKey     string
	registry   *Registry
	streamText streamTextFunc
	logger     *logging.Logger
}

func NewRuntime(model, apiKey string) *Runtime {
	if strings.TrimSpace(model) == "" {
		model = "gemini-2.5-flash"
	}
	return &Runtime{
		model:  model,
		apiKey: apiKey,
		streamText: func(ctx context.Context, model provider.LanguageModel, opts ...goai.Option) (streamHandle, error) {
			return goai.StreamText(ctx, model, opts...)
		},
	}
}

func (r *Runtime) SetRegistry(registry *Registry) {
	r.registry = registry
}

func (r *Runtime) SetLogger(logger *logging.Logger) {
	r.logger = logger
}

func (r *Runtime) Stream(ctx context.Context, req Request, emit func(Event) error) error {
	message := strings.TrimSpace(req.Message)
	promptContext := strings.TrimSpace(req.Context)
	if message == "" {
		return fmt.Errorf("message is required")
	}
	if strings.TrimSpace(r.apiKey) == "" {
		if r.logger != nil {
			r.logger.Warn("chat provider not configured")
		}
		return fmt.Errorf("chat provider not configured: GOOGLE_GENERATIVE_AI_API_KEY or GEMINI_API_KEY is missing")
	}
	if r.streamText == nil {
		r.streamText = func(ctx context.Context, model provider.LanguageModel, opts ...goai.Option) (streamHandle, error) {
			return goai.StreamText(ctx, model, opts...)
		}
	}

	var failureMu sync.Mutex
	var failureErr error
	haveFailure := func() error {
		failureMu.Lock()
		defer failureMu.Unlock()
		return failureErr
	}

	start := pf.NewNode().
		SetPrep(func(_ *pf.PfContext, params map[string]any) (any, error) {
			message, _ := params["message"].(string)
			message = strings.TrimSpace(message)
			if message == "" {
				return nil, fmt.Errorf("message is required")
			}
			params["message"] = message
			return nil, nil
		}).
		SetExec(func(_ *pf.PfContext, params map[string]any, _ any) (any, error) {
			message, _ := params["message"].(string)
			promptContext, _ := params["context"].(string)
			if strings.TrimSpace(promptContext) != "" {
				message = strings.TrimSpace(promptContext) + "\n\nuser_message: |\n  " + strings.ReplaceAll(message, "\n", "\n  ")
			}
			streamCtx, cancel := context.WithCancel(ctx)
			defer cancel()

			model := google.Chat(r.model, google.WithAPIKey(r.apiKey))
			toolOpts := make([]goai.Option, 0, 2)
			if r.registry != nil {
				tools := r.registry.Tools()
				if len(tools) > 0 {
					toolOpts = append(toolOpts, goai.WithTools(tools...), goai.WithMaxSteps(3))
				}
			}

			var mu sync.Mutex
			var emitErr error
			setErr := func(err error) {
				if err == nil {
					return
				}
				mu.Lock()
				if emitErr == nil {
					emitErr = err
					cancel()
				}
				mu.Unlock()
			}
			haveErr := func() error {
				mu.Lock()
				defer mu.Unlock()
				return emitErr
			}
			setFailure := func(err error) error {
				if err == nil {
					return nil
				}
				failureMu.Lock()
				if failureErr == nil {
					failureErr = err
					cancel()
				}
				err = failureErr
				failureMu.Unlock()
				return err
			}
			haveFailure := func() error {
				failureMu.Lock()
				defer failureMu.Unlock()
				return failureErr
			}
			deduper := newToolEventDeduper()
			send := func(event Event) {
				if haveErr() != nil || haveFailure() != nil {
					return
				}
				if !deduper.Allow(event) {
					return
				}
				if err := emit(event); err != nil {
					setErr(err)
				}
			}
			handleStreamErr := func(stage string, err error) (any, error) {
				if err == nil {
					return nil, nil
				}
				if r.logger != nil {
					r.logger.Warn("chat provider stream failed", "stage", stage, "error", err)
				}
				return nil, setFailure(&StreamFailureError{Stage: stage, Err: err})
			}

			stream, err := r.streamText(streamCtx, model,
				append([]goai.Option{
					goai.WithSystem(defaultSystemPrompt),
					goai.WithPrompt(message),
					goai.WithOnToolCallStart(func(info goai.ToolCallStartInfo) {
						send(Event{Type: "tool_call", ToolCall: &ToolCall{ID: info.ToolCallID, Name: info.ToolName, Step: info.Step, Input: info.Input}})
					}),
					goai.WithOnToolCall(func(info goai.ToolCallInfo) {
						toolErr := ""
						if info.Error != nil {
							toolErr = info.Error.Error()
						}
						send(Event{Type: "tool_result", ToolResult: &ToolResult{ID: info.ToolCallID, Name: info.ToolName, Step: info.Step, Output: info.Output, Error: toolErr, Skipped: info.Skipped}})
					}),
				}, toolOpts...)...,
			)
			if err != nil {
				return handleStreamErr("stream_create", err)
			}

			for chunk := range stream.Stream() {
				if err := haveErr(); err != nil {
					return nil, err
				}
				switch chunk.Type {
				case provider.ChunkText:
					if chunk.Text != "" {
						send(Event{Type: "delta", Text: chunk.Text})
					}
				case provider.ChunkToolCall:
					if chunk.ToolName != "" || chunk.ToolCallID != "" {
						send(Event{Type: "tool_call", ToolCall: &ToolCall{ID: chunk.ToolCallID, Name: chunk.ToolName, Input: json.RawMessage(chunk.ToolInput)}})
					}
				case provider.ChunkToolResult:
					send(Event{Type: "tool_result", ToolResult: &ToolResult{ID: chunk.ToolCallID, Name: chunk.ToolName}})
				case provider.ChunkError:
					if chunk.Error != nil {
						return handleStreamErr("chunk_error", chunk.Error)
					}
				}
			}

			if err := haveErr(); err != nil {
				return nil, err
			}
			if err := stream.Err(); err != nil {
				return handleStreamErr("stream_err", err)
			}
			return nil, nil
		}).
		SetPost(func(_ *pf.PfContext, _ map[string]any, _ any, _ any) (string, error) {
			if haveFailure() != nil {
				return pf.DefaultAction, nil
			}
			if err := emit(Event{Type: "done"}); err != nil {
				return "", err
			}
			return pf.DefaultAction, nil
		})

	flow := pf.NewFlow(start)
	flow.SetParams(map[string]any{"message": message, "context": promptContext})
	_, err := flow.Run(pf.WithParam(ctx, nil))
	return err
}
