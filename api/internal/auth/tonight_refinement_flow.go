package auth

import (
	"context"
	"errors"
	"strconv"

	pocketflow "github.com/The-Pocket/PocketFlow-Go"
)

type tonightRefinementHooks struct {
	LoadSource   func(context.Context) (*tonightRefinementSource, error)
	ReadSnapshot func(context.Context, tonightRequest) error
	Discovery    func(context.Context) (discoveryResponse, error)
}

type tonightRefinementResult struct {
	Request   tonightRequest
	Kind      string
	Source    *tonightRefinementSource
	Target    *discoveryItem
	Discovery discoveryResponse
}

type tonightRefinementState struct {
	hooks  tonightRefinementHooks
	result tonightRefinementResult
}

type tonightRefinementStateKey struct{}

func runTonightRefinementFlow(ctx context.Context, req tonightRequest, hooks tonightRefinementHooks) (tonightRefinementResult, error) {
	if ctx == nil || hooks.LoadSource == nil || hooks.ReadSnapshot == nil || hooks.Discovery == nil {
		return tonightRefinementResult{}, errors.New("Tonight refinement hooks are incomplete")
	}
	state := &tonightRefinementState{hooks: hooks, result: tonightRefinementResult{Request: req}}
	flowContext := pocketflow.WithParam(ctx, map[any]any{tonightRefinementStateKey{}: state})
	validateOwnedRefinement := tonightRefinementNode(func(ctx *pocketflow.PfContext, state *tonightRefinementState) (string, error) {
		kind, err := tonightRefinementKind(state.result.Request)
		if err != nil {
			if errors.Is(err, errTonightRefinementUnsupported) {
				return "", err
			}
			return "", errTonightRefinementInvalid
		}
		source, err := state.hooks.LoadSource(ctx.Context)
		if err != nil {
			return "", err
		}
		if source != nil {
			if err := inheritTonightControls(&state.result.Request, source.Controls); err != nil {
				return "", errTonightRefinementInvalid
			}
		}
		if err := validateEffectiveTonightControls(state.result.Request); err != nil {
			return "", errTonightRefinementInvalid
		}
		state.result.Kind = kind
		state.result.Source = source
		if err := state.hooks.ReadSnapshot(ctx.Context, state.result.Request); err != nil {
			return "", err
		}
		return "resolve_verified_target", nil
	})
	resolveVerifiedTarget := tonightRefinementNode(func(ctx *pocketflow.PfContext, state *tonightRefinementState) (string, error) {
		discovery, err := state.hooks.Discovery(ctx.Context)
		if err != nil {
			return "", err
		}
		state.result.Discovery = discovery
		if state.result.Source == nil {
			return "complete", nil
		}
		target := findTonightDiscoveryItem(discovery, state.result.Source.MediaType, strconv.FormatInt(state.result.Source.ItemID, 10))
		state.result.Target = target
		if state.result.Kind == "shorter" {
			if target == nil || target.runtimeMinutes == nil || *target.runtimeMinutes < 2 {
				return "", errTonightRuntimeUnknown
			}
			limit := *target.runtimeMinutes - 1
			if state.result.Request.Constraints.AvailableMinutes == nil || limit < *state.result.Request.Constraints.AvailableMinutes {
				state.result.Request.Constraints.AvailableMinutes = &limit
			}
		}
		return "complete", nil
	})
	end := tonightRefinementNode(func(_ *pocketflow.PfContext, _ *tonightRefinementState) (string, error) { return "", nil })
	validateOwnedRefinement.Next("resolve_verified_target", resolveVerifiedTarget)
	resolveVerifiedTarget.Next("complete", end)
	flow := pocketflow.NewFlow(validateOwnedRefinement)
	if _, err := flow.Run(flowContext); err != nil {
		return tonightRefinementResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return tonightRefinementResult{}, err
	}
	return state.result, nil
}

func tonightRefinementNode(run func(*pocketflow.PfContext, *tonightRefinementState) (string, error)) *pocketflow.Node {
	node := pocketflow.NewNode().SetRetry(1, 0)
	node.ExecFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any) (any, error) {
		state, ok := ctx.Value(tonightRefinementStateKey{}).(*tonightRefinementState)
		if !ok || state == nil {
			return nil, errors.New("Tonight refinement request state is missing")
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return run(ctx, state)
	}
	node.PostFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any, result any) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		action, ok := result.(string)
		if !ok {
			return "", errors.New("Tonight refinement node returned an invalid action")
		}
		return action, nil
	}
	return node
}
