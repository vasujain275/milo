package auth

import (
	"context"
	"errors"
	"fmt"

	pocketflow "github.com/The-Pocket/PocketFlow-Go"
)

var errInvalidActionProposalRoute = errors.New("invalid action proposal route")

type actionProposalRunState struct {
	intent instructionIntent
	run    func(context.Context) conversationResult
	result conversationResult
}

type actionProposalStateKey struct{}

func runInstructionActionProposal(ctx context.Context, intent instructionIntent, run func(context.Context) conversationResult) (conversationResult, error) {
	if err := ctx.Err(); err != nil {
		return conversationResult{}, err
	}
	if run == nil || (intent != instructionWatchlistProposal && intent != instructionEpisodeWatchedProposal) {
		return conversationResult{}, errInvalidActionProposalRoute
	}
	state := &actionProposalRunState{intent: intent, run: run}
	flowContext := pocketflow.WithParam(ctx, map[any]any{actionProposalStateKey{}: state})
	validateIntent := newActionProposalNode(func(ctx *pocketflow.PfContext, state *actionProposalRunState) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if state.intent != instructionWatchlistProposal && state.intent != instructionEpisodeWatchedProposal {
			return "", errInvalidActionProposalRoute
		}
		return "prepare", nil
	})
	prepareProposal := newActionProposalNode(func(ctx *pocketflow.PfContext, state *actionProposalRunState) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		state.result = state.run(ctx.Context)
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return "validate", nil
	})
	validateProposal := newActionProposalNode(func(ctx *pocketflow.PfContext, state *actionProposalRunState) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		proposal := state.result.Response.Proposal
		if proposal == nil {
			return "", nil
		}
		wantAction := "watchlist"
		if state.intent == instructionEpisodeWatchedProposal {
			wantAction = "episode_watched"
		}
		if state.result.Response.State != "completed" || state.result.Status != 200 || proposal.Offer.Action != wantAction {
			return "", errInvalidActionProposalRoute
		}
		if _, err := proposalFromAction(proposal); err != nil {
			return "", fmt.Errorf("%w: %v", errInvalidActionProposalRoute, err)
		}
		return "", nil
	})
	validateIntent.Next("prepare", prepareProposal)
	prepareProposal.Next("validate", validateProposal)
	flow := pocketflow.NewFlow(validateIntent)
	if _, err := flow.Run(flowContext); err != nil {
		return conversationResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return conversationResult{}, err
	}
	return state.result, nil
}

func newActionProposalNode(run func(*pocketflow.PfContext, *actionProposalRunState) (string, error)) *pocketflow.Node {
	node := pocketflow.NewNode().SetRetry(1, 0)
	node.ExecFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		state, ok := ctx.Value(actionProposalStateKey{}).(*actionProposalRunState)
		if !ok || state == nil {
			return nil, errors.New("action proposal request state missing")
		}
		return run(ctx, state)
	}
	node.PostFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any, result any) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		action, ok := result.(string)
		if !ok {
			return "", errors.New("action proposal node returned an invalid action")
		}
		return action, nil
	}
	return node
}
