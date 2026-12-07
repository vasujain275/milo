package auth

import (
	"context"
	"errors"

	pocketflow "github.com/The-Pocket/PocketFlow-Go"
)

type tasteProposalCandidate struct {
	Statement tasteStatement
}

type tasteProposalValidation struct {
	Candidate             tasteProposalCandidate
	Enabled               bool
	CorrectionPreference  *string
	CorrectionSourceFound bool
}

type tasteProposalFlowResult struct {
	Handled bool
}

type tasteProposalFlowHooks struct {
	detectProposalIntent        func(context.Context, string) (tasteStatement, bool, error)
	extractAllowlistedCandidate func(context.Context, tasteStatement) (tasteProposalCandidate, bool, error)
	validateSourceAndConsent    func(context.Context, tasteProposalCandidate) (tasteProposalValidation, error)
	presentProposal             func(context.Context, tasteProposalValidation) error
}

type tasteProposalFlowState struct {
	hooks      tasteProposalFlowHooks
	text       string
	statement  tasteStatement
	candidate  tasteProposalCandidate
	validation tasteProposalValidation
	result     tasteProposalFlowResult
}

type tasteProposalFlowStateKey struct{}

// runTasteProposalFlow is the saved free-text proposal workflow. Parsing and
// normalization are deterministic; the final stage only presents a pending
// proposal and never saves a preference.
func runTasteProposalFlow(ctx context.Context, text string, hooks tasteProposalFlowHooks) (tasteProposalFlowResult, error) {
	if ctx == nil || hooks.detectProposalIntent == nil || hooks.extractAllowlistedCandidate == nil || hooks.validateSourceAndConsent == nil || hooks.presentProposal == nil {
		return tasteProposalFlowResult{}, errors.New("taste proposal flow hooks are incomplete")
	}
	if err := ctx.Err(); err != nil {
		return tasteProposalFlowResult{}, err
	}
	state := &tasteProposalFlowState{hooks: hooks, text: text}
	flowContext := pocketflow.WithParam(ctx, map[any]any{tasteProposalFlowStateKey{}: state})
	detect := tasteProposalFlowNode(func(ctx *pocketflow.PfContext, state *tasteProposalFlowState) (string, error) {
		statement, matched, err := state.hooks.detectProposalIntent(ctx.Context, state.text)
		if err != nil {
			return "", err
		}
		if !matched {
			return "skip", nil
		}
		state.statement = statement
		state.result.Handled = true
		return "continue", nil
	})
	extract := tasteProposalFlowNode(func(ctx *pocketflow.PfContext, state *tasteProposalFlowState) (string, error) {
		candidate, ok, err := state.hooks.extractAllowlistedCandidate(ctx.Context, state.statement)
		if err != nil {
			return "", err
		}
		if !ok {
			candidate = tasteProposalCandidate{Statement: tasteStatement{kind: "clarification"}}
		}
		state.candidate = candidate
		return "continue", nil
	})
	validate := tasteProposalFlowNode(func(ctx *pocketflow.PfContext, state *tasteProposalFlowState) (string, error) {
		validation, err := state.hooks.validateSourceAndConsent(ctx.Context, state.candidate)
		if err != nil {
			return "", err
		}
		state.validation = validation
		return "continue", nil
	})
	present := tasteProposalFlowNode(func(ctx *pocketflow.PfContext, state *tasteProposalFlowState) (string, error) {
		if err := state.hooks.presentProposal(ctx.Context, state.validation); err != nil {
			return "", err
		}
		return "done", nil
	})
	end := tasteProposalFlowNode(func(_ *pocketflow.PfContext, _ *tasteProposalFlowState) (string, error) { return "", nil })
	detect.Next("continue", extract)
	detect.Next("skip", end)
	extract.Next("continue", validate)
	validate.Next("continue", present)
	present.Next("done", end)
	flow := pocketflow.NewFlow(detect)
	if _, err := flow.Run(flowContext); err != nil {
		return tasteProposalFlowResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return tasteProposalFlowResult{}, err
	}
	return state.result, nil
}

func extractAllowlistedTasteCandidate(statement tasteStatement) (tasteProposalCandidate, bool) {
	switch statement.kind {
	case "temporary", "clarification":
		return tasteProposalCandidate{Statement: statement}, true
	case "explicit", "inferred":
		value, ok := normalizeTasteGenre(statement.value)
		if !ok || (statement.polarity != "like" && statement.polarity != "avoid") {
			return tasteProposalCandidate{}, false
		}
		statement.value = value
		return tasteProposalCandidate{Statement: statement}, true
	case "correction":
		previous, previousOK := normalizeTasteGenre(statement.previous)
		value, valueOK := normalizeTasteGenre(statement.value)
		if !previousOK || !valueOK || statement.polarity != "like" {
			return tasteProposalCandidate{}, false
		}
		statement.previous, statement.value = previous, value
		return tasteProposalCandidate{Statement: statement}, true
	default:
		return tasteProposalCandidate{}, false
	}
}

func tasteProposalFlowNode(run func(*pocketflow.PfContext, *tasteProposalFlowState) (string, error)) *pocketflow.Node {
	node := pocketflow.NewNode().SetRetry(1, 0)
	node.ExecFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		state, ok := ctx.Value(tasteProposalFlowStateKey{}).(*tasteProposalFlowState)
		if !ok || state == nil {
			return nil, errors.New("taste proposal request state is missing")
		}
		return run(ctx, state)
	}
	node.PostFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any, result any) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		action, ok := result.(string)
		if !ok {
			return "", errors.New("taste proposal node returned an invalid action")
		}
		return action, nil
	}
	return node
}
