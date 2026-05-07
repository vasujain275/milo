package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	pf "github.com/The-Pocket/PocketFlow-Go"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider"
	"github.com/zendev-sh/goai/provider/openai"
)

const defaultSystemPrompt = `You are Milo, a concise movie, series, and anime recommendation assistant.

Core behavior:
- Answer directly and keep it short.
- When the user asks about, compares, recommends, or mentions any concrete movie, series, or anime title, use available title/recommendation tools before the final answer.
- If your final answer names concrete movie, series, or anime titles, those titles must come from tool results in this turn.
- Do not invent title metadata. Prefer canonical Milo title records from tool results.
- Use web_search whenever local/catalog/provider tools do not have enough information, or when facts may be recent, external, or uncertain.
- Keep rationale concise; the app will render title cards from structured tool title references.`

type toolEventDeduper struct {
	mu   sync.Mutex
	seen map[string]bool
}

func newToolEventDeduper() *toolEventDeduper {
	return &toolEventDeduper{seen: make(map[string]bool)}
}

func (d *toolEventDeduper) Allow(event Event) bool {
	key, ok := toolEventKey(event)
	if !ok {
		return true
	}
	hasRefs := false
	if event.Type == "tool_result" && event.ToolResult != nil {
		hasRefs = len(event.ToolResult.TitleRefs) > 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if seenRefs, exists := d.seen[key]; exists {
		if !seenRefs && hasRefs {
			d.seen[key] = true
			return true
		}
		return false
	}
	d.seen[key] = hasRefs
	return true
}

type toolCallMemoizer struct {
	mu      sync.Mutex
	entries map[string]*toolCallMemoEntry
}

type toolCallMemoEntry struct {
	ready  chan struct{}
	output string
	err    error
}

func newToolCallMemoizer() *toolCallMemoizer {
	return &toolCallMemoizer{entries: make(map[string]*toolCallMemoEntry)}
}

func (m *toolCallMemoizer) WrapTools(tools []goai.Tool) []goai.Tool {
	if len(tools) == 0 {
		return tools
	}
	wrapped := make([]goai.Tool, len(tools))
	for i, tool := range tools {
		wrapped[i] = tool
		if tool.Execute == nil {
			continue
		}
		execute := tool.Execute
		toolName := tool.Name
		wrapped[i].Execute = func(ctx context.Context, input json.RawMessage) (string, error) {
			return m.Do(toolName, input, func() (string, error) {
				return execute(ctx, input)
			})
		}
	}
	return wrapped
}

func (m *toolCallMemoizer) Do(name string, input json.RawMessage, run func() (string, error)) (string, error) {
	key := toolMemoKey(name, input)
	m.mu.Lock()
	if m.entries == nil {
		m.entries = make(map[string]*toolCallMemoEntry)
	}
	if entry, ok := m.entries[key]; ok {
		ready := entry.ready
		m.mu.Unlock()
		<-ready
		return entry.output, entry.err
	}
	entry := &toolCallMemoEntry{ready: make(chan struct{})}
	m.entries[key] = entry
	m.mu.Unlock()

	output, err := run()
	entry.output = output
	entry.err = err
	close(entry.ready)
	return output, err
}

func toolMemoKey(name string, input json.RawMessage) string {
	return strings.TrimSpace(name) + "\x00" + normalizeToolInput(input)
}

func normalizeToolInput(input json.RawMessage) string {
	raw := bytes.TrimSpace([]byte(input))
	if len(raw) == 0 {
		return ""
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return string(raw)
	}
	normalized, err := json.Marshal(value)
	if err != nil {
		return string(raw)
	}
	return string(normalized)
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
		model = "gpt-5.4-mini"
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
		return fmt.Errorf("chat provider not configured: OPENAI_API_KEY is missing")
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

			model := openai.Chat(r.model, openai.WithAPIKey(r.apiKey))
			toolOpts := make([]goai.Option, 0, 2)
			if r.registry != nil {
				tools := r.registry.Tools()
				if len(tools) > 0 {
					tools = newToolCallMemoizer().WrapTools(tools)
					toolOpts = append(toolOpts, goai.WithTools(tools...), goai.WithMaxSteps(5))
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
			titleRefsMu := sync.Mutex{}
			titleRefsByCallID := make(map[string][]TitleReference)
			storeTitleRefs := func(callID string, refs []TitleReference) {
				if strings.TrimSpace(callID) == "" || len(refs) == 0 {
					return
				}
				titleRefsMu.Lock()
				titleRefsByCallID[callID] = cloneTitleRefs(refs)
				titleRefsMu.Unlock()
			}
			loadTitleRefs := func(callID string) []TitleReference {
				if strings.TrimSpace(callID) == "" {
					return nil
				}
				titleRefsMu.Lock()
				refs := titleRefsByCallID[callID]
				titleRefsMu.Unlock()
				return cloneTitleRefs(refs)
			}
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
						refs := titleRefsForToolOutput(info.Output)
						storeTitleRefs(info.ToolCallID, refs)
						send(Event{Type: "tool_result", ToolResult: &ToolResult{ID: info.ToolCallID, Name: info.ToolName, Step: info.Step, Output: info.Output, Error: toolErr, Skipped: info.Skipped, TitleRefs: refs}})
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
					send(Event{Type: "tool_result", ToolResult: &ToolResult{ID: chunk.ToolCallID, Name: chunk.ToolName, TitleRefs: loadTitleRefs(chunk.ToolCallID)}})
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
