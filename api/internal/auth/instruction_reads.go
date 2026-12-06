package auth

import (
	"context"
	"errors"
	"sync"

	pocketflow "github.com/The-Pocket/PocketFlow-Go"
)

type instructionReadCapability string

const (
	instructionReadAccountContext      instructionReadCapability = "account_context"
	instructionReadDiscovery           instructionReadCapability = "discovery"
	instructionReadTitleSearch         instructionReadCapability = "title_search"
	instructionReadEpisodeVerification instructionReadCapability = "episode_verification"
)

type instructionReadBudgetKey struct{}
type instructionEvidenceStateKey struct{}

type instructionEvidenceState struct {
	load func(context.Context) error
}

type instructionReadBudget struct {
	mu    sync.Mutex
	count int
}

func withInstructionReadBudget(ctx context.Context) context.Context {
	if _, ok := ctx.Value(instructionReadBudgetKey{}).(*instructionReadBudget); ok {
		return ctx
	}
	return context.WithValue(ctx, instructionReadBudgetKey{}, &instructionReadBudget{})
}

func takeInstructionRead(ctx context.Context, capability instructionReadCapability) error {
	switch capability {
	case instructionReadAccountContext, instructionReadDiscovery, instructionReadTitleSearch, instructionReadEpisodeVerification:
	default:
		return errors.New("unsupported instruction read capability")
	}
	budget, ok := ctx.Value(instructionReadBudgetKey{}).(*instructionReadBudget)
	if !ok || budget == nil {
		return errors.New("instruction read budget is missing")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	budget.mu.Lock()
	defer budget.mu.Unlock()
	if budget.count >= instructionMaxReads {
		return errors.New("instruction read budget exceeded")
	}
	budget.count++
	return nil
}

// runInstructionEvidence loads the account-scoped context before dispatching a
// specialist. The caller supplies only the existing deterministic Go reader.
func runInstructionEvidence(ctx context.Context, load func(context.Context) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if load == nil {
		return errors.New("instruction evidence loader is required")
	}
	flowContext := pocketflow.WithParam(ctx, map[any]any{instructionEvidenceStateKey{}: instructionEvidenceState{load: load}})
	entry := pocketflow.NewNode().SetRetry(1, 0)
	entry.ExecFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return "load_evidence", nil
	}
	entry.PostFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any, result any) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		action, ok := result.(string)
		if !ok {
			return "", errors.New("instruction evidence route missing")
		}
		return action, nil
	}
	loader := pocketflow.NewNode().SetRetry(1, 0)
	loader.ExecFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		stored, ok := ctx.Value(instructionEvidenceStateKey{}).(instructionEvidenceState)
		if !ok || stored.load == nil {
			return nil, errors.New("instruction evidence state missing")
		}
		if err := takeInstructionRead(ctx.Context, instructionReadAccountContext); err != nil {
			return nil, err
		}
		return nil, stored.load(ctx.Context)
	}
	loader.PostFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any, _ any) (string, error) {
		return "", ctx.Err()
	}
	entry.Next("load_evidence", loader)
	_, err := pocketflow.NewFlow(entry).Run(flowContext)
	return err
}
