package auth

import (
	"context"
	"errors"

	pocketflow "github.com/The-Pocket/PocketFlow-Go"
	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

// conversationPersistHook is supplied by the saved-thread handler. It runs
// only after the ordinary response has passed Go validation.
type conversationPersistHook func(context.Context, conversationResult) (conversationResult, error)

type ordinaryConversationFlowHooks struct {
	validateTurn func(context.Context) (func(), conversationResult, error)
	assemble     func(context.Context) (conversation.Request, map[string]int, error)
	retrieve     func(context.Context, conversation.Request, map[string]int) ([]conversation.Candidate, conversationResult, error)
	prepare      func(conversation.Request, []conversation.Candidate, map[string]int) (conversation.PreparedOrdinaryTurn, error)
	selectOutput func(context.Context, conversation.PreparedOrdinaryTurn) (string, error)
	validate     func(conversation.PreparedOrdinaryTurn, string) conversation.Response
	persist      conversationPersistHook
}

type ordinaryConversationFlowState struct {
	hooks      ordinaryConversationFlowHooks
	release    func()
	request    conversation.Request
	signals    map[string]int
	candidates []conversation.Candidate
	prepared   conversation.PreparedOrdinaryTurn
	rawOutput  string
	response   conversation.Response
	result     conversationResult
}

type ordinaryConversationFlowStateKey struct{}

// runOrdinaryConversationFlow is the production ordinary-chat graph. Retrieval
// and consent assembly stay in auth; the conversation service owns bounded
// prompt preparation, one selector call, and structured-output grounding.
func runOrdinaryConversationFlow(ctx context.Context, hooks ordinaryConversationFlowHooks) (conversationResult, error) {
	if ctx == nil || hooks.validateTurn == nil || hooks.assemble == nil || hooks.retrieve == nil || hooks.prepare == nil || hooks.selectOutput == nil || hooks.validate == nil {
		return conversationResult{}, errors.New("ordinary conversation flow hooks are incomplete")
	}
	if err := ctx.Err(); err != nil {
		return conversationResult{}, err
	}
	state := &ordinaryConversationFlowState{hooks: hooks}
	flowContext := pocketflow.WithParam(ctx, map[any]any{ordinaryConversationFlowStateKey{}: state})
	validateTurn := ordinaryConversationFlowNode(func(ctx *pocketflow.PfContext, state *ordinaryConversationFlowState) (string, error) {
		release, result, err := state.hooks.validateTurn(ctx.Context)
		if err != nil {
			return "", err
		}
		state.release = release
		if result.Status != 0 {
			state.result = result
			return "done", nil
		}
		return "continue", nil
	})
	assemble := ordinaryConversationFlowNode(func(ctx *pocketflow.PfContext, state *ordinaryConversationFlowState) (string, error) {
		request, signals, err := state.hooks.assemble(ctx.Context)
		if err != nil {
			return "", err
		}
		state.request, state.signals = request, signals
		return "continue", nil
	})
	retrieve := ordinaryConversationFlowNode(func(ctx *pocketflow.PfContext, state *ordinaryConversationFlowState) (string, error) {
		candidates, terminal, err := state.hooks.retrieve(ctx.Context, state.request, state.signals)
		if err != nil {
			return "", err
		}
		if terminal.Status != 0 {
			state.result = terminal
			return "done", nil
		}
		state.candidates = candidates
		return "continue", nil
	})
	selectOutput := ordinaryConversationFlowNode(func(ctx *pocketflow.PfContext, state *ordinaryConversationFlowState) (string, error) {
		prepared, err := state.hooks.prepare(state.request, state.candidates, state.signals)
		if err != nil {
			if errors.Is(err, conversation.ErrInvalidInput) {
				state.result = conversationResult{Status: 400, Code: "invalid_conversation_request"}
				return "done", nil
			}
			return "", err
		}
		state.prepared = prepared
		content, err := state.hooks.selectOutput(ctx.Context, prepared)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			state.response = ordinaryConversationModelFailure(err)
			state.result = conversationResult{Response: state.response, Status: ordinaryConversationStatus(state.response.State)}
			return "done", nil
		}
		state.rawOutput = content
		return "continue", nil
	})
	validateOutput := ordinaryConversationFlowNode(func(_ *pocketflow.PfContext, state *ordinaryConversationFlowState) (string, error) {
		state.response = state.hooks.validate(state.prepared, state.rawOutput)
		return "continue", nil
	})
	persistTurn := ordinaryConversationFlowNode(func(ctx *pocketflow.PfContext, state *ordinaryConversationFlowState) (string, error) {
		state.result = conversationResult{Response: state.response, Status: ordinaryConversationStatus(state.response.State)}
		if state.response.State != "completed" || state.hooks.persist == nil {
			return "done", nil
		}
		result, err := state.hooks.persist(ctx.Context, state.result)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", err
		}
		state.result = result
		return "done", nil
	})
	end := ordinaryConversationFlowNode(func(_ *pocketflow.PfContext, _ *ordinaryConversationFlowState) (string, error) { return "", nil })
	validateTurn.Next("continue", assemble)
	validateTurn.Next("done", end)
	assemble.Next("continue", retrieve)
	retrieve.Next("continue", selectOutput)
	retrieve.Next("done", end)
	selectOutput.Next("continue", validateOutput)
	selectOutput.Next("done", end)
	validateOutput.Next("continue", persistTurn)
	persistTurn.Next("done", end)
	flow := pocketflow.NewFlow(validateTurn)
	_, runErr := flow.Run(flowContext)
	if state.release != nil {
		state.release()
	}
	if runErr != nil {
		if ctx.Err() != nil {
			return conversationResult{Response: conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}}, Status: 503}, nil
		}
		return conversationResult{}, runErr
	}
	if err := ctx.Err(); err != nil {
		return conversationResult{Response: conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}}, Status: 503}, nil
	}
	return state.result, nil
}

func ordinaryConversationModelFailure(err error) conversation.Response {
	state := "failed"
	switch {
	case errors.Is(err, model.ErrDisabled):
		state = "disabled"
	case errors.Is(err, model.ErrUnavailable), errors.Is(err, model.ErrTimeout):
		state = "unavailable"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		state = "canceled"
	}
	return conversation.Response{State: state, Recommendations: []conversation.Recommendation{}}
}

func ordinaryConversationStatus(state string) int {
	switch state {
	case "completed", "canceled":
		return 200
	case "disabled", "unavailable":
		return 503
	case "failed":
		return 500
	default:
		return 500
	}
}

func ordinaryConversationFlowNode(run func(*pocketflow.PfContext, *ordinaryConversationFlowState) (string, error)) *pocketflow.Node {
	node := pocketflow.NewNode().SetRetry(1, 0)
	node.ExecFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		state, ok := ctx.Value(ordinaryConversationFlowStateKey{}).(*ordinaryConversationFlowState)
		if !ok || state == nil {
			return nil, errors.New("ordinary conversation request state is missing")
		}
		return run(ctx, state)
	}
	node.PostFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any, result any) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		action, ok := result.(string)
		if !ok {
			return "", errors.New("ordinary conversation node returned an invalid action")
		}
		return action, nil
	}
	return node
}
