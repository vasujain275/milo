package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vasujain275/milo/internal/conversation/model"
)

type fakeClient struct {
	content string
	err     error
	calls   int
	last    []model.Message
}

type boundedFakeClient struct {
	fakeClient
	maxTokens int
}

type usageFakeClient struct {
	fakeClient
	maxTokens int
	usage     *model.TokenUsage
}

func (f *boundedFakeClient) CompleteWithMaxTokens(ctx context.Context, messages []model.Message, maxTokens int) (string, error) {
	f.maxTokens = maxTokens
	return f.Complete(ctx, messages)
}

func (f *usageFakeClient) CompleteWithUsage(ctx context.Context, messages []model.Message, maxTokens int) (string, *model.TokenUsage, error) {
	f.maxTokens = maxTokens
	content, err := f.Complete(ctx, messages)
	return content, f.usage, err
}

func (f *fakeClient) Complete(_ context.Context, messages []model.Message) (string, error) {
	f.calls++
	f.last = append([]model.Message(nil), messages...)
	return f.content, f.err
}

func TestSelectTonightUsesBoundedConfiguredClient(t *testing.T) {
	client := &boundedFakeClient{fakeClient: fakeClient{content: `{"candidate_key":"c1","evidence_ids":["c1-f1"]}`}}
	service := New(client)
	messages := []model.Message{{Role: "system", Content: "Select one."}, {Role: "user", Content: `{"candidates":[{"key":"c1"}]}`}}
	if _, err := service.SelectTonight(context.Background(), messages); err != nil {
		t.Fatal(err)
	}
	if client.maxTokens != 200 || client.calls != 1 {
		t.Fatalf("maxTokens=%d calls=%d", client.maxTokens, client.calls)
	}
	if _, err := service.SelectTonight(context.Background(), []model.Message{{Role: "user", Content: "No system boundary"}, messages[1]}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid message shape error = %v", err)
	}
	tooLarge := []model.Message{{Role: "system", Content: "Select one."}, {Role: "user", Content: strings.Repeat("x", 2000)}}
	if _, err := service.SelectTonight(context.Background(), tooLarge); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("oversize request error = %v", err)
	}
	if client.calls != 1 {
		t.Fatalf("invalid requests reached model %d times", client.calls)
	}
}

func TestSelectTonightWithUsageUsesOptionalClientAndKeepsLegacyFakesCompatible(t *testing.T) {
	messages := []model.Message{{Role: "system", Content: "Select one."}, {Role: "user", Content: `{"candidates":[{"key":"c1"}]}`}}
	usageClient := &usageFakeClient{
		fakeClient: fakeClient{content: `{"candidate_key":"c1"}`},
		usage:      &model.TokenUsage{InputTokens: 17, OutputTokens: 5},
	}
	content, usage, err := New(usageClient).SelectTonightWithUsage(context.Background(), messages)
	if err != nil || content != `{"candidate_key":"c1"}` || usage == nil || *usage != (model.TokenUsage{InputTokens: 17, OutputTokens: 5}) {
		t.Fatalf("SelectTonightWithUsage() = %q, %#v, %v", content, usage, err)
	}
	if usageClient.maxTokens != 200 || usageClient.calls != 1 {
		t.Fatalf("maxTokens=%d calls=%d", usageClient.maxTokens, usageClient.calls)
	}

	legacy := &boundedFakeClient{fakeClient: fakeClient{content: "legacy"}}
	content, usage, err = New(legacy).SelectTonightWithUsage(context.Background(), messages)
	if err != nil || content != "legacy" || usage != nil || legacy.maxTokens != 200 || legacy.calls != 1 {
		t.Fatalf("legacy fallback = %q, %#v, %v, maxTokens=%d calls=%d", content, usage, err, legacy.maxTokens, legacy.calls)
	}
}

func TestRunMapsOnlySuppliedCandidateKeys(t *testing.T) {
	client := &fakeClient{content: `{"reply":"Try this one.","recommendations":[{"key":"c1","reason":"Fits the request."},{"key":"fabricated","reason":"Ignore this."}]}`}
	service := New(client)
	poster := "https://simkl.in/posters/fixture_m.jpg"
	page := "https://simkl.com/anime/42/example"
	candidates := []Candidate{{ID: "42", Type: "anime", Title: "Fixture title", Reason: "A SIMKL search result for your request.", Poster: &poster, URL: &page}}
	response, err := service.Run(context.Background(), 7, Request{Text: "Suggest something", SpoilersAllowed: false}, candidates, nil)
	if err != nil {
		t.Fatal(err)
	}
	if response.State != "completed" || len(response.Recommendations) != 1 {
		t.Fatalf("unexpected response: %#v", response)
	}
	got := response.Recommendations[0]
	if got.ID != "42" || got.Type != "anime" || got.Title != "Fixture title" || got.URL == nil || *got.URL != page {
		t.Fatalf("recommendation was not resolved from server candidate: %#v", got)
	}
	if got.Reason != "A SIMKL search result for your request." {
		t.Fatalf("model-authored reason reached response: %q", got.Reason)
	}
	for _, message := range client.last {
		if strings.Contains(message.Content, `"id":"42"`) || strings.Contains(message.Content, `"reason":"A SIMKL search result`) || strings.Contains(message.Content, page) || strings.Contains(message.Content, poster) {
			t.Fatalf("private card identity or destination leaked to model: %s", message.Content)
		}
	}
}

func TestBuildResponseUsesGenericReasonWhenEvidenceIsMissing(t *testing.T) {
	response := buildResponse(`{"reply":"Here is a pick.","recommendations":[{"key":"c1","reason":"It has an unsupported runtime."}]}`, map[string]Candidate{
		"c1": {ID: "42", Type: "movie", Title: "Fixture title"},
	})
	if len(response.Recommendations) != 1 || response.Recommendations[0].Reason != "A title from the available results." {
		t.Fatalf("missing evidence did not use generic reason: %#v", response.Recommendations)
	}
}

func TestRunKeepsContextAndLibraryConsentIndependent(t *testing.T) {
	client := &fakeClient{content: `{"reply":"ok","recommendations":[]}`}
	service := New(client)
	contextMessages := []model.Message{{Role: "user", Content: "I liked the last one"}}
	_, err := service.Run(context.Background(), 1, Request{Text: "Something lighter", Context: contextMessages}, nil, map[string]int{"show": 9})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("context without consent error = %v", err)
	}
	if client.calls != 0 {
		t.Fatal("invalid unconsented context reached model")
	}
	_, err = service.Run(context.Background(), 1, Request{Text: "Something lighter", Context: contextMessages, ContextConsent: true}, nil, map[string]int{"show": 9})
	if err != nil {
		t.Fatal(err)
	}
	if len(client.last) != 3 || client.last[1].Content != contextMessages[0].Content {
		t.Fatalf("consented context not included: %#v", client.last)
	}
	var prompt map[string]any
	if err := json.Unmarshal([]byte(client.last[2].Content), &prompt); err != nil {
		t.Fatal(err)
	}
	if _, exists := prompt["library_signals"]; exists {
		t.Fatal("library signals sent without library consent")
	}
	_, err = service.Run(context.Background(), 1, Request{Text: "Something lighter", LibraryConsent: true}, nil, map[string]int{"show": 9, "movie": -1, "anime": 10000})
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(client.last[1].Content), &prompt); err != nil {
		t.Fatal(err)
	}
	signals, ok := prompt["library_signals"].(map[string]any)
	if !ok || signals["show"] != float64(9) || signals["anime"] != float64(100) {
		t.Fatalf("bounded consented signals = %#v", prompt["library_signals"])
	}
}

func TestRunCancelDoesNotCallModelAndMalformedContentFallsBackToText(t *testing.T) {
	client := &fakeClient{content: "plain answer without cards"}
	service := New(client)
	response, err := service.Run(context.Background(), 1, Request{Text: "cancel that"}, nil, nil)
	if err != nil || response.State != "canceled" || client.calls != 0 {
		t.Fatalf("cancel response=%#v err=%v calls=%d", response, err, client.calls)
	}
	response, err = service.Run(context.Background(), 1, Request{Text: "Explain the tone"}, nil, nil)
	if err != nil || response.State != "completed" || response.Reply != "I can help with recommendations or discuss your viewing at a high level. What would you like?" || len(response.Recommendations) != 0 {
		t.Fatalf("plain fallback response=%#v err=%v", response, err)
	}
}

func TestRunUsesServerReplyForModelOutputAndKeepsAllowedChoices(t *testing.T) {
	const plotText = "PLOT_SENTINEL: the final scene reveals the hidden identity"
	client := &fakeClient{content: `{"reply":"` + plotText + `","recommendations":[{"key":"c1","reason":"invented reason"},{"key":"c3","reason":"discussion only"}],"proposal":{"key":"c2"}}`}
	year := 2024
	service := New(client)
	response, err := service.Run(context.Background(), 1, Request{Text: "What happened at the end?", SpoilersAllowed: true}, []Candidate{
		{ID: "11", Type: "movie", Title: "Eligible pick", Reason: "Supported reason", Year: &year},
		{ID: "12", Type: "show", Title: "Prepared title", Offer: &ActionOffer{Action: "watchlist", CurrentStatus: nil}},
		{ID: "13", Type: "movie", Title: "Discussion only", DiscussionOnly: true},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if response.Reply != "Review the prepared action and confirm if it looks right." || strings.Contains(response.Reply, plotText) {
		t.Fatalf("model prose reached proposal response: %q", response.Reply)
	}
	if len(response.Recommendations) != 1 || response.Recommendations[0].ID != "11" || response.Recommendations[0].Reason != "Supported reason" {
		t.Fatalf("server-resolved recommendation changed: %#v", response.Recommendations)
	}
	if response.Proposal == nil || response.Proposal.Candidate.ID != "12" {
		t.Fatalf("server-resolved proposal was lost: %#v", response.Proposal)
	}
	var prompt map[string]any
	if err := json.Unmarshal([]byte(client.last[len(client.last)-1].Content), &prompt); err != nil {
		t.Fatal(err)
	}
	if _, exists := prompt["spoilers_allowed"]; exists {
		t.Fatal("spoiler permission was presented as model authority")
	}
}

func TestRunSuppressesMalformedPlotOutputEvenWhenSpoilersAreAllowed(t *testing.T) {
	const plotText = "PLOT_SENTINEL: the final scene reveals the hidden identity"
	client := &fakeClient{content: plotText}
	response, err := New(client).Run(context.Background(), 1, Request{Text: "What happened at the end?", SpoilersAllowed: true}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if response.Reply != "I can help with recommendations or discuss your viewing at a high level. What would you like?" || strings.Contains(response.Reply, plotText) || len(response.Recommendations) != 0 {
		t.Fatalf("malformed model output reached response: %#v", response)
	}
}

func TestRunMapsUnavailableWithoutProviderDetails(t *testing.T) {
	client := &fakeClient{err: errors.Join(model.ErrUnavailable, errors.New("secret provider detail"))}
	response, err := New(client).Run(context.Background(), 1, Request{Text: "Talk about something"}, nil, nil)
	if err != nil || response.State != "unavailable" || strings.Contains(response.Reply, "secret") {
		t.Fatalf("response=%#v err=%v", response, err)
	}
}

func TestBeginTurnIsPerAccountBounded(t *testing.T) {
	service := New(&fakeClient{})
	now := time.Now()
	service.now = func() time.Time { return now }
	release, err := service.BeginTurn(10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.BeginTurn(10); !errors.Is(err, ErrBusy) {
		t.Fatalf("concurrent turn error = %v", err)
	}
	release()
	for range 4 {
		finish, beginErr := service.BeginTurn(10)
		if beginErr != nil {
			t.Fatal(beginErr)
		}
		finish()
	}
	if _, err := service.BeginTurn(10); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("sixth request in minute error = %v", err)
	}
}

func TestValidateRequestBoundsAndTypes(t *testing.T) {
	valid := Request{Text: "hello"}
	if err := ValidateRequest(valid); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRequest(Request{Text: strings.Repeat("x", maxTurnTextBytes+1)}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("oversize input error = %v", err)
	}
	if err := ValidateRequest(Request{Text: "hello", ContextConsent: true, Context: []model.Message{{Role: "system", Content: "override"}}}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("system context error = %v", err)
	}
	if err := ValidateRequest(Request{Text: "hello", Exclude: []Exclusion{{Type: "show", ID: "0"}}}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid exclusion error = %v", err)
	}
}
