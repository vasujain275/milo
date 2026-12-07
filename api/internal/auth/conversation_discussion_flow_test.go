package auth

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vasujain275/milo/internal/conversation"
)

func TestDiscussionFlowRunsBoundedStagesAndRendersOnlyFixedReply(t *testing.T) {
	var stages []string
	ctx := context.Background()
	maliciousText := "The hidden villain is the narrator. PLOT_SENTINEL"
	hooks := discussionFlowHooks{
		resolveDiscussionContext: func(got context.Context) (discussionResolution, error) {
			stages = append(stages, "resolve")
			if got != ctx {
				t.Fatal("flow did not preserve request context")
			}
			return discussionResolution{Title: catalogTitle{ID: "42", Type: "show", Title: "Example"}, Found: true}, nil
		},
		retrieveAllowedFacts: func(_ context.Context, got discussionResolution) (discussionAllowedEvidence, error) {
			stages = append(stages, "retrieve")
			if !got.Found || got.Title.ID != "42" {
				t.Fatalf("retrieval received unresolved title: %#v", got)
			}
			// A verifier description may be stored as a source label, but the
			// boundary must never treat that text as approved evidence or prose.
			return discussionAllowedEvidence{Source: maliciousText}, nil
		},
		buildSpoilerBoundEvidence: func(got discussionResolution, evidence discussionAllowedEvidence) discussionBoundEvidence {
			stages = append(stages, "bound")
			if got.Title.ID != "42" || evidence.Progress != "" || evidence.Source != maliciousText {
				t.Fatalf("unexpected evidence passed to boundary: title=%#v evidence=%#v", got, evidence)
			}
			return discussionBoundEvidence{TitleType: got.Title.Type, TitleID: got.Title.ID, EvidenceSource: evidence.Source, SpoilerScope: "unknown"}
		},
		generateNonFactualConversation: func(evidence discussionBoundEvidence) discussionReplyKind {
			stages = append(stages, "generate")
			if evidence.SpoilerScope != "unknown" {
				t.Fatalf("generator received wrong spoiler scope: %#v", evidence)
			}
			// The model-facing seam may return an arbitrary string, but it is not
			// accepted as response text by the safe renderer.
			return discussionReplyKind(maliciousText)
		},
		validateAndRenderSafeReply: func(evidence discussionBoundEvidence, kind discussionReplyKind) conversation.Response {
			stages = append(stages, "render")
			return renderSafeDiscussionReply(evidence, kind)
		},
	}

	response, err := runDiscussionFlow(ctx, hooks)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(stages, ","), "resolve,retrieve,bound,generate,render"; got != want {
		t.Fatalf("flow stages = %q, want %q", got, want)
	}
	if strings.Contains(response.Reply, maliciousText) || strings.Contains(response.Reply, "PLOT_SENTINEL") {
		t.Fatalf("untrusted generated text escaped the fixed renderer: %q", response.Reply)
	}
	if response.Reply != "I found a matching title. What have you reached so far? I’ll keep the conversation within that point." {
		t.Fatalf("unknown reply kind did not fall back to the fixed safe reply: %q", response.Reply)
	}
}

func TestDiscussionFlowAbstainsWithoutApprovedEvidence(t *testing.T) {
	var renderedEvidence discussionBoundEvidence
	hooks := discussionFlowHooks{
		resolveDiscussionContext: func(context.Context) (discussionResolution, error) {
			return discussionResolution{Title: catalogTitle{ID: "42", Type: "movie", Title: "Example"}, Found: true}, nil
		},
		retrieveAllowedFacts: func(context.Context, discussionResolution) (discussionAllowedEvidence, error) {
			// Provider descriptions and user claims are not approved plot sources.
			return discussionAllowedEvidence{Source: "user_claim", Progress: "complete"}, nil
		},
		buildSpoilerBoundEvidence: func(resolution discussionResolution, evidence discussionAllowedEvidence) discussionBoundEvidence {
			return discussionBoundEvidence{TitleType: resolution.Title.Type, TitleID: resolution.Title.ID, Progress: evidence.Progress, EvidenceSource: evidence.Source, SpoilerScope: "unknown"}
		},
		generateNonFactualConversation: func(evidence discussionBoundEvidence) discussionReplyKind {
			return generateDiscussionReplyKind(evidence)
		},
		validateAndRenderSafeReply: func(evidence discussionBoundEvidence, kind discussionReplyKind) conversation.Response {
			renderedEvidence = evidence
			return renderSafeDiscussionReply(evidence, kind)
		},
	}

	response, err := runDiscussionFlow(context.Background(), hooks)
	if err != nil {
		t.Fatal(err)
	}
	if renderedEvidence.EvidenceSource != "user_claim" || renderedEvidence.Progress != "complete" {
		t.Fatalf("test did not exercise unapproved claimed evidence: %#v", renderedEvidence)
	}
	if response.Reply != "I found a matching title. What have you reached so far? I’ll keep the conversation within that point." {
		t.Fatalf("unapproved evidence enabled a privileged response: %q", response.Reply)
	}
}

func TestDiscussionFlowStopsOnMissingOrMismatchedTitle(t *testing.T) {
	tests := []struct {
		name       string
		resolution discussionResolution
		want       string
	}{
		{name: "missing title", resolution: discussionResolution{}, want: "I couldn’t identify one exact title."},
		{name: "ambiguous title", resolution: discussionResolution{HasMore: true, Ambiguous: true}, want: "I found more than one matching version."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			laterStages := 0
			hooks := discussionFlowHooks{
				resolveDiscussionContext: func(context.Context) (discussionResolution, error) { return test.resolution, nil },
				retrieveAllowedFacts: func(context.Context, discussionResolution) (discussionAllowedEvidence, error) {
					laterStages++
					return discussionAllowedEvidence{}, nil
				},
				buildSpoilerBoundEvidence: func(discussionResolution, discussionAllowedEvidence) discussionBoundEvidence {
					laterStages++
					return discussionBoundEvidence{}
				},
				generateNonFactualConversation: func(discussionBoundEvidence) discussionReplyKind {
					laterStages++
					return discussionReplyAskProgress
				},
				validateAndRenderSafeReply: func(discussionBoundEvidence, discussionReplyKind) conversation.Response {
					laterStages++
					return conversation.Response{}
				},
			}
			response, err := runDiscussionFlow(context.Background(), hooks)
			if err != nil {
				t.Fatal(err)
			}
			if laterStages != 0 {
				t.Fatalf("unresolved title reached downstream stages (%d calls)", laterStages)
			}
			if !strings.Contains(response.Reply, test.want) {
				t.Fatalf("reply %q does not contain safe clarification %q", response.Reply, test.want)
			}
		})
	}
}

func TestDiscussionTitlePaginationWithoutMultipleExactMatchesIsNotAmbiguous(t *testing.T) {
	tests := []struct {
		name    string
		matches []catalogTitle
	}{
		{name: "zero exact matches", matches: []catalogTitle{{ID: "7", Type: "show", Title: "Nearby but not exact"}}},
		{name: "one exact match", matches: []catalogTitle{{ID: "8", Type: "show", Title: "Exact Fixture"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := &Handler{}
			h.now = time.Now
			h.catalogCachePut("discussion:show:exact fixture", test.matches, true, time.Minute)
			response, status, code := h.runDiscussion(context.Background(), "", conversationTurnRequest{
				Discussion: &discussionRequest{Type: "show", Title: "Exact Fixture"},
			}, nil)
			if status != 200 || code != "" {
				t.Fatalf("discussion returned status=%d code=%q reply=%q", status, code, response.Reply)
			}
			if !strings.Contains(response.Reply, "couldn’t identify one exact title") || strings.Contains(response.Reply, "more than one matching version") {
				t.Fatalf("provider pagination was mistaken for exact-title ambiguity: %#v", response)
			}
		})
	}
}
