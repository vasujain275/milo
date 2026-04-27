package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/memory"
	"gopkg.in/yaml.v3"
)

type fakeMemoryService struct {
	fact           memory.Fact
	contextResult  memory.RetrievalResult
	summaries      []memory.Summary
	proposal       memory.Proposal
	updatedFact    memory.Fact
	reindexRecords []memory.MemoryEmbeddingRecord
	compactState   memory.SessionCompactionResult

	getFactUserID     uuid.UUID
	getFactID         uuid.UUID
	getContextUserID  uuid.UUID
	getContextQuery   string
	getContextLimit   int
	searchUserID      uuid.UUID
	searchQuery       string
	searchLimit       int
	listSummariesUser uuid.UUID
	recordUserID      uuid.UUID
	recordInput       memory.FactInput
	proposeUserID     uuid.UUID
	proposeInput      memory.FactInput
	updateUserID      uuid.UUID
	updateFactID      uuid.UUID
	updateInput       memory.FactUpdate
	deleteUserID      uuid.UUID
	deleteFactID      uuid.UUID
	deleteConfirmed   bool
	refreshUserID     uuid.UUID
	refreshTypes      []memory.SummaryType
	reindexUserID     uuid.UUID
	reindexConfig     memory.EmbeddingConfig
	compactUserID     uuid.UUID
	compactQuery      string
	compactLimit      int
}

func (f *fakeMemoryService) GetMemoryFact(_ context.Context, userID uuid.UUID, factID uuid.UUID) (memory.Fact, error) {
	f.getFactUserID = userID
	f.getFactID = factID
	return f.fact, nil
}

func (f *fakeMemoryService) GetMemoryContext(_ context.Context, userID uuid.UUID, query string, limit int) (memory.RetrievalResult, error) {
	f.getContextUserID = userID
	f.getContextQuery = query
	f.getContextLimit = limit
	return f.contextResult, nil
}

func (f *fakeMemoryService) SearchMemory(_ context.Context, userID uuid.UUID, query string, limit int) (memory.RetrievalResult, error) {
	f.searchUserID = userID
	f.searchQuery = query
	f.searchLimit = limit
	return f.contextResult, nil
}

func (f *fakeMemoryService) ListMemorySummaries(_ context.Context, userID uuid.UUID) ([]memory.Summary, error) {
	f.listSummariesUser = userID
	return append([]memory.Summary(nil), f.summaries...), nil
}

func (f *fakeMemoryService) RecordExplicitMemory(_ context.Context, userID uuid.UUID, input memory.FactInput) (memory.Fact, error) {
	f.recordUserID = userID
	f.recordInput = input
	return f.fact, nil
}

func (f *fakeMemoryService) ProposeInferredMemory(_ context.Context, userID uuid.UUID, input memory.FactInput) (memory.Proposal, error) {
	f.proposeUserID = userID
	f.proposeInput = input
	return f.proposal, nil
}

func (f *fakeMemoryService) UpdateMemoryFact(_ context.Context, userID uuid.UUID, factID uuid.UUID, input memory.FactUpdate) (memory.Fact, error) {
	f.updateUserID = userID
	f.updateFactID = factID
	f.updateInput = input
	return f.updatedFact, nil
}

func (f *fakeMemoryService) DeleteMemoryFact(_ context.Context, userID uuid.UUID, factID uuid.UUID, confirmed bool) error {
	f.deleteUserID = userID
	f.deleteFactID = factID
	f.deleteConfirmed = confirmed
	return nil
}

func (f *fakeMemoryService) RefreshMemorySummaries(_ context.Context, userID uuid.UUID, types ...memory.SummaryType) error {
	f.refreshUserID = userID
	f.refreshTypes = append([]memory.SummaryType(nil), types...)
	return nil
}

func (f *fakeMemoryService) ReindexUser(_ context.Context, userID uuid.UUID, config memory.EmbeddingConfig) ([]memory.MemoryEmbeddingRecord, error) {
	f.reindexUserID = userID
	f.reindexConfig = config
	return append([]memory.MemoryEmbeddingRecord(nil), f.reindexRecords...), nil
}

func (f *fakeMemoryService) CompactSessionState(_ context.Context, userID uuid.UUID, query string, limit int) (memory.SessionCompactionResult, error) {
	f.compactUserID = userID
	f.compactQuery = query
	f.compactLimit = limit
	return f.compactState, nil
}

func TestMemoryToolsRegistered(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{MemoryService: &fakeMemoryService{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	want := map[string]struct{}{
		"get_memory_context":       {},
		"search_memory":            {},
		"get_memory_fact":          {},
		"list_memory_summaries":    {},
		"record_explicit_memory":   {},
		"propose_inferred_memory":  {},
		"update_memory_fact":       {},
		"delete_memory_fact":       {},
		"refresh_memory_summaries": {},
		"reindex_memory":           {},
		"compact_session_state":    {},
	}
	for name := range want {
		if _, ok := reg.Get(name); !ok {
			t.Fatalf("tool %q not registered", name)
		}
	}
}

func TestMemoryToolsRequireAuth(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{MemoryService: &fakeMemoryService{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tests := map[string]json.RawMessage{
		"get_memory_context":       json.RawMessage(`{"query":"anime"}`),
		"search_memory":            json.RawMessage(`{"query":"anime"}`),
		"get_memory_fact":          json.RawMessage(`{"fact_id":"` + uuid.New().String() + `"}`),
		"list_memory_summaries":    json.RawMessage(`{}`),
		"record_explicit_memory":   json.RawMessage(`{"category":"anime_taste","sensitivity":"normal","source_type":"explicit","confidence":0.5,"importance":0.5}`),
		"propose_inferred_memory":  json.RawMessage(`{"category":"anime_taste","sensitivity":"normal","source_type":"inferred","confidence":0.5,"importance":0.5}`),
		"update_memory_fact":       json.RawMessage(`{"fact_id":"` + uuid.New().String() + `"}`),
		"delete_memory_fact":       json.RawMessage(`{"fact_id":"` + uuid.New().String() + `","confirmed":true}`),
		"refresh_memory_summaries": json.RawMessage(`{}`),
		"reindex_memory":           json.RawMessage(`{}`),
		"compact_session_state":    json.RawMessage(`{"query":"anime"}`),
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			tool, ok := reg.Get(name)
			if !ok {
				t.Fatalf("tool %q missing", name)
			}
			if _, err := tool.Execute(context.Background(), input); err == nil || !strings.Contains(err.Error(), "authenticated user is required") {
				t.Fatalf("Execute() error = %v, want authenticated user is required", err)
			}
		})
	}
}

func TestMemoryToolsUseMemoryService(t *testing.T) {
	userID := uuid.New()
	factID := uuid.New()
	summaryID := uuid.New()
	proposalID := uuid.New()
	updatedID := uuid.New()
	service := &fakeMemoryService{
		fact: memory.Fact{ID: factID, UserID: userID, Category: memory.CategoryAnimeTaste, Confidence: 0.9},
		contextResult: memory.RetrievalResult{
			Facts:     []memory.RetrievedFact{{Fact: memory.Fact{ID: factID, UserID: userID, Category: memory.CategoryAnimeTaste}, Score: 0.8}},
			Summaries: []memory.RetrievedSummary{{Summary: memory.Summary{ID: summaryID, UserID: userID, SummaryType: memory.SummaryTypeAnimeTaste, SummaryText: "anime taste"}, Score: 0.6}},
		},
		summaries:      []memory.Summary{{ID: summaryID, UserID: userID, SummaryType: memory.SummaryTypeAnimeTaste, SummaryText: "anime taste"}},
		proposal:       memory.Proposal{ID: proposalID, UserID: userID, Status: memory.ProposalStatusPending},
		updatedFact:    memory.Fact{ID: updatedID, UserID: userID, Category: memory.CategoryWesternTaste},
		reindexRecords: []memory.MemoryEmbeddingRecord{{ID: uuid.New(), UserID: userID}, {ID: uuid.New(), UserID: userID}},
		compactState:   memory.SessionCompactionResult{UserID: userID, Summary: "compact summary", FactRefs: []uuid.UUID{factID}, SummaryRefs: []uuid.UUID{summaryID}},
	}
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{MemoryService: service})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	ctx := auth.WithUserID(context.Background(), userID)

	t.Run("get_memory_context", func(t *testing.T) {
		tool, _ := reg.Get("get_memory_context")
		got, err := tool.Execute(ctx, json.RawMessage(`{"query":"anime","limit":3}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if service.getContextQuery != "anime" || service.getContextLimit != 3 {
			t.Fatalf("context call = %q/%d", service.getContextQuery, service.getContextLimit)
		}
		var out struct {
			Query string                 `yaml:"query"`
			Limit int                    `yaml:"limit"`
			Data  memory.RetrievalResult `yaml:"data"`
		}
		if err := yaml.Unmarshal([]byte(got), &out); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		if out.Query != "anime" || out.Limit != 3 || len(out.Data.Facts) != 1 {
			t.Fatalf("unexpected output: %+v", out)
		}
	})

	t.Run("search_memory", func(t *testing.T) {
		tool, _ := reg.Get("search_memory")
		if _, err := tool.Execute(ctx, json.RawMessage(`{"query":"anime","limit":2}`)); err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if service.searchQuery != "anime" || service.searchLimit != 2 {
			t.Fatalf("search call = %q/%d, want anime/2", service.searchQuery, service.searchLimit)
		}
	})

	t.Run("get_memory_fact", func(t *testing.T) {
		tool, _ := reg.Get("get_memory_fact")
		got, err := tool.Execute(ctx, json.RawMessage(`{"fact_id":"`+factID.String()+`"}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if service.getFactID != factID {
			t.Fatalf("fact id = %s, want %s", service.getFactID, factID)
		}
		if !strings.Contains(got, factID.String()) {
			t.Fatalf("yaml output missing fact id: %s", got)
		}
	})

	t.Run("list_memory_summaries", func(t *testing.T) {
		tool, _ := reg.Get("list_memory_summaries")
		got, err := tool.Execute(ctx, json.RawMessage(`{"limit":1}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		var out memoryListSummariesOutput
		if err := yaml.Unmarshal([]byte(got), &out); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		if len(out.Items) != 1 || out.Items[0].ID != summaryID {
			t.Fatalf("unexpected summaries: %+v", out)
		}
	})

	t.Run("record_explicit_memory", func(t *testing.T) {
		tool, _ := reg.Get("record_explicit_memory")
		got, err := tool.Execute(ctx, json.RawMessage(`{"category":"anime_taste","sensitivity":"normal","source_type":"explicit","confidence":0.9,"importance":0.8}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if service.recordUserID != userID || service.recordInput.SourceType != memory.SourceTypeExplicit {
			t.Fatalf("record call = %+v", service.recordInput)
		}
		if !strings.Contains(got, factID.String()) {
			t.Fatalf("yaml output missing fact: %s", got)
		}
	})

	t.Run("propose_inferred_memory", func(t *testing.T) {
		tool, _ := reg.Get("propose_inferred_memory")
		got, err := tool.Execute(ctx, json.RawMessage(`{"category":"anime_taste","sensitivity":"normal","source_type":"inferred","confidence":0.7,"importance":0.6}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if service.proposeUserID != userID || service.proposeInput.SourceType != memory.SourceTypeInferred {
			t.Fatalf("propose call = %+v", service.proposeInput)
		}
		if !strings.Contains(got, proposalID.String()) {
			t.Fatalf("yaml output missing proposal: %s", got)
		}
	})

	t.Run("update_memory_fact", func(t *testing.T) {
		tool, _ := reg.Get("update_memory_fact")
		got, err := tool.Execute(ctx, json.RawMessage(`{"fact_id":"`+factID.String()+`","normalized_value":"drama","confidence":0.95}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if service.updateFactID != factID || service.updateInput.NormalizedValue == nil || *service.updateInput.NormalizedValue != "drama" {
			t.Fatalf("update call = %+v", service.updateInput)
		}
		if !strings.Contains(got, updatedID.String()) {
			t.Fatalf("yaml output missing updated fact: %s", got)
		}
	})

	t.Run("delete_memory_fact_guard", func(t *testing.T) {
		tool, _ := reg.Get("delete_memory_fact")
		if _, err := tool.Execute(ctx, json.RawMessage(`{"fact_id":"`+factID.String()+`","confirmed":false}`)); err == nil || !strings.Contains(err.Error(), "confirmed=true is required") {
			t.Fatalf("Execute() error = %v, want confirmed guard", err)
		}
	})

	t.Run("delete_memory_fact", func(t *testing.T) {
		tool, _ := reg.Get("delete_memory_fact")
		got, err := tool.Execute(ctx, json.RawMessage(`{"fact_id":"`+factID.String()+`","confirmed":true}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if service.deleteFactID != factID || !service.deleteConfirmed {
			t.Fatalf("delete call = %+v", service)
		}
		if !strings.Contains(got, "deleted: true") {
			t.Fatalf("yaml output missing deletion flag: %s", got)
		}
	})

	t.Run("refresh_memory_summaries", func(t *testing.T) {
		tool, _ := reg.Get("refresh_memory_summaries")
		got, err := tool.Execute(ctx, json.RawMessage(`{"summary_types":["anime_taste","western_taste"]}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if len(service.refreshTypes) != 2 {
			t.Fatalf("refresh types = %+v", service.refreshTypes)
		}
		if !strings.Contains(got, "anime_taste") || !strings.Contains(got, "western_taste") {
			t.Fatalf("yaml output missing summary types: %s", got)
		}
	})

	t.Run("reindex_memory", func(t *testing.T) {
		tool, _ := reg.Get("reindex_memory")
		got, err := tool.Execute(ctx, json.RawMessage(`{}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if service.reindexUserID != userID {
			t.Fatalf("reindex user = %s, want %s", service.reindexUserID, userID)
		}
		if !strings.Contains(got, "truncated: false") {
			t.Fatalf("yaml output missing truncation flag: %s", got)
		}
	})

	t.Run("compact_session_state", func(t *testing.T) {
		tool, _ := reg.Get("compact_session_state")
		got, err := tool.Execute(ctx, json.RawMessage(`{"query":"western","limit":4}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if service.compactQuery != "western" || service.compactLimit != 4 {
			t.Fatalf("compact call = %q/%d", service.compactQuery, service.compactLimit)
		}
		if !strings.Contains(got, "compact summary") {
			t.Fatalf("yaml output missing compact summary: %s", got)
		}
	})
}
