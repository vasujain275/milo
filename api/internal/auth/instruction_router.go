package auth

import (
	"context"
	"errors"
	"fmt"

	pocketflow "github.com/The-Pocket/PocketFlow-Go"
)

var errInstructionDisabled = errors.New("instruction requires an unavailable AI capability")

type instructionRoute struct {
	Intent        instructionIntent
	RequiresModel bool
}

type instructionDispatchResult[T any] struct {
	Intent instructionIntent
	Value  T
}

type instructionRunState[T any] struct {
	route    instructionRoute
	dispatch func(context.Context, instructionIntent) (instructionDispatchResult[T], error)
	result   T
}

type instructionStateKey struct{}

func runInstructionRoute[T any](ctx context.Context, route instructionRoute, capability bool, dispatch func(context.Context, instructionIntent) (instructionDispatchResult[T], error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if dispatch == nil {
		return zero, errors.New("instruction dispatch is required")
	}
	if !validInstructionIntent(route.Intent) {
		return zero, fmt.Errorf("invalid instruction intent %q", route.Intent)
	}
	if route.RequiresModel && !capability {
		return zero, errInstructionDisabled
	}

	state := &instructionRunState[T]{route: route, dispatch: dispatch}
	flowContext := pocketflow.WithParam(ctx, map[any]any{instructionStateKey{}: state})
	entry := newInstructionNode(func(ctx *pocketflow.PfContext, state *instructionRunState[T]) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return string(state.route.Intent), nil
	})
	flow := pocketflow.NewFlow(entry)
	for _, intent := range instructionIntents {
		branchIntent := intent
		branch := newInstructionNode(func(ctx *pocketflow.PfContext, state *instructionRunState[T]) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if state.route.Intent != branchIntent {
				return "", fmt.Errorf("instruction branch %q received route %q", branchIntent, state.route.Intent)
			}
			result, err := state.dispatch(ctx.Context, branchIntent)
			if err != nil {
				return "", err
			}
			if result.Intent != branchIntent {
				return "", fmt.Errorf("instruction branch %q returned result for %q", branchIntent, result.Intent)
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			state.result = result.Value
			return "", nil
		})
		entry.Next(string(branchIntent), branch)
	}

	if _, err := flow.Run(flowContext); err != nil {
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return state.result, nil
}

var instructionIntents = [...]instructionIntent{
	instructionCancel,
	instructionCommandNextUp,
	instructionCommandMarkWatched,
	instructionRecommendation,
	instructionDiscussion,
	instructionWatchlistProposal,
	instructionEpisodeWatchedProposal,
	instructionMemoryProposal,
	instructionOrdinaryConversation,
	instructionClarify,
	instructionUnsupported,
}

func validInstructionIntent(intent instructionIntent) bool {
	for _, candidate := range instructionIntents {
		if intent == candidate {
			return true
		}
	}
	return false
}

func newInstructionNode[T any](run func(*pocketflow.PfContext, *instructionRunState[T]) (string, error)) *pocketflow.Node {
	node := pocketflow.NewNode().SetRetry(1, 0)
	node.ExecFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		state, ok := ctx.Value(instructionStateKey{}).(*instructionRunState[T])
		if !ok || state == nil {
			return nil, errors.New("instruction request state missing")
		}
		return run(ctx, state)
	}
	node.PostFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any, result any) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		action, ok := result.(string)
		if !ok {
			return "", errors.New("instruction node returned an invalid action")
		}
		return action, nil
	}
	return node
}
