package auth

import (
	"context"
	"errors"

	pocketflow "github.com/The-Pocket/PocketFlow-Go"
	"github.com/vasujain275/milo/internal/conversation"
)

type discussionResolution struct {
	Title     catalogTitle
	Found     bool
	HasMore   bool
	Ambiguous bool
}

// discussionAllowedEvidence contains only consented account progress or a
// provider-verified watched episode. There is currently no approved plot-fact
// source, so this stage never carries plot text.
type discussionAllowedEvidence struct {
	Progress string
	Episode  *discussionEpisode
	Source   string
}

type discussionBoundEvidence struct {
	TitleType      string
	TitleID        string
	Progress       string
	Episode        *discussionEpisode
	EvidenceSource string
	SpoilerScope   string
	SpoilersOK     bool
	Reaction       string
}

type discussionReplyKind string

const (
	discussionReplyAskProgress discussionReplyKind = "ask_progress"
	discussionReplyLike        discussionReplyKind = "like"
	discussionReplyDislike     discussionReplyKind = "dislike"
	discussionReplyCompleted   discussionReplyKind = "completed"
	discussionReplyVerified    discussionReplyKind = "verified_episode"
	discussionReplySpoilersOK  discussionReplyKind = "spoilers_opted_in"
)

type discussionFlowHooks struct {
	resolveDiscussionContext       func(context.Context) (discussionResolution, error)
	retrieveAllowedFacts           func(context.Context, discussionResolution) (discussionAllowedEvidence, error)
	buildSpoilerBoundEvidence      func(discussionResolution, discussionAllowedEvidence) discussionBoundEvidence
	generateNonFactualConversation func(discussionBoundEvidence) discussionReplyKind
	validateAndRenderSafeReply     func(discussionBoundEvidence, discussionReplyKind) conversation.Response
}

type discussionFlowState struct {
	hooks      discussionFlowHooks
	resolution discussionResolution
	evidence   discussionAllowedEvidence
	bound      discussionBoundEvidence
	kind       discussionReplyKind
	response   conversation.Response
}

type discussionFlowStateKey struct{}

// runDiscussionFlow is the production typed-discussion workflow. Its generator
// selects only a fixed reply kind; the final renderer owns every output byte.
func runDiscussionFlow(ctx context.Context, hooks discussionFlowHooks) (conversation.Response, error) {
	if ctx == nil || hooks.resolveDiscussionContext == nil || hooks.retrieveAllowedFacts == nil || hooks.buildSpoilerBoundEvidence == nil || hooks.generateNonFactualConversation == nil || hooks.validateAndRenderSafeReply == nil {
		return conversation.Response{}, errors.New("discussion flow hooks are incomplete")
	}
	if err := ctx.Err(); err != nil {
		return conversation.Response{}, err
	}
	state := &discussionFlowState{hooks: hooks}
	flowCtx := pocketflow.WithParam(ctx, map[any]any{discussionFlowStateKey{}: state})
	resolve := discussionFlowNode(func(ctx *pocketflow.PfContext, state *discussionFlowState) (string, error) {
		resolved, err := state.hooks.resolveDiscussionContext(ctx.Context)
		if err != nil {
			return "", err
		}
		state.resolution = resolved
		if !resolved.Found || resolved.HasMore {
			state.response = completedDiscussion(discussionClarificationReply(resolved))
			return "done", nil
		}
		return "continue", nil
	})
	retrieve := discussionFlowNode(func(ctx *pocketflow.PfContext, state *discussionFlowState) (string, error) {
		evidence, err := state.hooks.retrieveAllowedFacts(ctx.Context, state.resolution)
		if err != nil {
			return "", err
		}
		state.evidence = evidence
		return "continue", nil
	})
	bound := discussionFlowNode(func(_ *pocketflow.PfContext, state *discussionFlowState) (string, error) {
		state.bound = state.hooks.buildSpoilerBoundEvidence(state.resolution, state.evidence)
		return "continue", nil
	})
	generate := discussionFlowNode(func(_ *pocketflow.PfContext, state *discussionFlowState) (string, error) {
		state.kind = state.hooks.generateNonFactualConversation(state.bound)
		return "continue", nil
	})
	validate := discussionFlowNode(func(_ *pocketflow.PfContext, state *discussionFlowState) (string, error) {
		state.response = state.hooks.validateAndRenderSafeReply(state.bound, state.kind)
		return "done", nil
	})
	end := discussionFlowNode(func(_ *pocketflow.PfContext, _ *discussionFlowState) (string, error) { return "", nil })
	resolve.Next("continue", retrieve)
	resolve.Next("done", end)
	retrieve.Next("continue", bound)
	bound.Next("continue", generate)
	generate.Next("continue", validate)
	validate.Next("done", end)
	flow := pocketflow.NewFlow(resolve)
	if _, err := flow.Run(flowCtx); err != nil {
		return conversation.Response{}, err
	}
	if err := ctx.Err(); err != nil {
		return conversation.Response{}, err
	}
	return state.response, nil
}

func discussionClarificationReply(resolution discussionResolution) string {
	if resolution.Ambiguous {
		return "I found more than one matching version. Add its release year or clarify which version you mean."
	}
	return "I couldn’t identify one exact title. Add its release year or clarify which version you mean."
}

func generateDiscussionReplyKind(evidence discussionBoundEvidence) discussionReplyKind {
	switch evidence.Reaction {
	case "like":
		return discussionReplyLike
	case "dislike":
		return discussionReplyDislike
	}
	if evidence.SpoilersOK {
		return discussionReplySpoilersOK
	}
	switch {
	case evidence.Progress == "complete" && evidence.EvidenceSource == "account_library_completed":
		return discussionReplyCompleted
	case evidence.Progress == "partial" && evidence.EvidenceSource == "account_provider_episode_watch":
		return discussionReplyVerified
	default:
		return discussionReplyAskProgress
	}
}

func renderSafeDiscussionReply(evidence discussionBoundEvidence, kind discussionReplyKind) conversation.Response {
	reply := "I found a matching title. What have you reached so far? I’ll keep the conversation within that point."
	switch kind {
	case discussionReplyLike:
		if evidence.Reaction == "like" {
			reply = "Glad you enjoyed it. What stood out to you?"
		}
	case discussionReplyDislike:
		if evidence.Reaction == "dislike" {
			reply = "Sorry it didn’t land for you. What didn’t work for you?"
		}
	case discussionReplyCompleted:
		if evidence.Progress == "complete" && evidence.EvidenceSource == "account_library_completed" {
			reply = "Your library shows the title as complete. What stood out to you?"
		}
	case discussionReplyVerified:
		if evidence.Progress == "partial" && evidence.EvidenceSource == "account_provider_episode_watch" && evidence.Episode != nil {
			reply = "I verified that episode as watched. What did you think of it?"
		}
	case discussionReplySpoilersOK:
		if evidence.SpoilersOK {
			reply = "I found a matching title. What would you like to discuss?"
		}
	case discussionReplyAskProgress:
		// This is the safe default when progress is unknown or evidence is absent.
	default:
		// Unknown generator output never reaches the user as prose.
	}
	return completedDiscussion(reply)
}

func discussionFlowNode(run func(*pocketflow.PfContext, *discussionFlowState) (string, error)) *pocketflow.Node {
	node := pocketflow.NewNode().SetRetry(1, 0)
	node.ExecFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		state, ok := ctx.Value(discussionFlowStateKey{}).(*discussionFlowState)
		if !ok || state == nil {
			return nil, errors.New("discussion request state is missing")
		}
		return run(ctx, state)
	}
	node.PostFunc = func(ctx *pocketflow.PfContext, _ map[string]any, _ any, result any) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		action, ok := result.(string)
		if !ok {
			return "", errors.New("discussion node returned an invalid action")
		}
		return action, nil
	}
	return node
}
