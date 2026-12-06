package auth

import (
	"context"
	"errors"
	"testing"
)

func TestRunInstructionRouteDispatchesNamedBranch(t *testing.T) {
	calls := 0
	got, err := runInstructionRoute(context.Background(), instructionRoute{Intent: instructionCommandNextUp}, false,
		func(_ context.Context, intent instructionIntent) (instructionDispatchResult[string], error) {
			calls++
			return instructionDispatchResult[string]{Intent: intent, Value: "selected"}, nil
		})
	if err != nil || got != "selected" || calls != 1 {
		t.Fatalf("got (%q, %v), calls %d", got, err, calls)
	}
}

func TestRunInstructionRouteRejectsInvalidIntent(t *testing.T) {
	calls := 0
	_, err := runInstructionRoute(context.Background(), instructionRoute{Intent: "arbitrary"}, true,
		func(context.Context, instructionIntent) (instructionDispatchResult[struct{}], error) {
			calls++
			return instructionDispatchResult[struct{}]{}, nil
		})
	if err == nil || calls != 0 {
		t.Fatalf("invalid intent dispatched: err=%v calls=%d", err, calls)
	}
}

func TestRunInstructionRouteChecksCapabilityBeforeModelBranch(t *testing.T) {
	calls := 0
	_, err := runInstructionRoute(context.Background(), instructionRoute{Intent: instructionOrdinaryConversation, RequiresModel: true}, false,
		func(context.Context, instructionIntent) (instructionDispatchResult[struct{}], error) {
			calls++
			return instructionDispatchResult[struct{}]{}, nil
		})
	if !errors.Is(err, errInstructionDisabled) || calls != 0 {
		t.Fatalf("disabled route dispatched: err=%v calls=%d", err, calls)
	}
}

func TestRunInstructionRoutePreservesCancellationAndDispatchCause(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := runInstructionRoute(ctx, instructionRoute{Intent: instructionRecommendation}, true,
		func(context.Context, instructionIntent) (instructionDispatchResult[struct{}], error) {
			t.Fatal("canceled request dispatched")
			return instructionDispatchResult[struct{}]{}, nil
		})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation cause lost: %v", err)
	}

	cause := errors.New("provider failed")
	_, err = runInstructionRoute(context.Background(), instructionRoute{Intent: instructionOrdinaryConversation, RequiresModel: true}, true,
		func(context.Context, instructionIntent) (instructionDispatchResult[struct{}], error) {
			return instructionDispatchResult[struct{}]{}, cause
		})
	if !errors.Is(err, cause) {
		t.Fatalf("dispatch cause lost: %v", err)
	}
}

func TestRunInstructionRouteRejectsMismatchedResult(t *testing.T) {
	_, err := runInstructionRoute(context.Background(), instructionRoute{Intent: instructionRecommendation}, true,
		func(context.Context, instructionIntent) (instructionDispatchResult[struct{}], error) {
			return instructionDispatchResult[struct{}]{Intent: instructionDiscussion}, nil
		})
	if err == nil {
		t.Fatal("mismatched branch result was accepted")
	}
}
