package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/memory"
)

type MemoryToolService interface {
	GetMemoryFact(context.Context, uuid.UUID, uuid.UUID) (memory.Fact, error)
	GetMemoryContext(context.Context, uuid.UUID, string, int) (memory.RetrievalResult, error)
	SearchMemory(context.Context, uuid.UUID, string, int) (memory.RetrievalResult, error)
	ListMemorySummaries(context.Context, uuid.UUID) ([]memory.Summary, error)
	RecordExplicitMemory(context.Context, uuid.UUID, memory.FactInput) (memory.Fact, error)
	ProposeInferredMemory(context.Context, uuid.UUID, memory.FactInput) (memory.Proposal, error)
	UpdateMemoryFact(context.Context, uuid.UUID, uuid.UUID, memory.FactUpdate) (memory.Fact, error)
	DeleteMemoryFact(context.Context, uuid.UUID, uuid.UUID, bool) error
	RefreshMemorySummaries(context.Context, uuid.UUID, ...memory.SummaryType) error
	ReindexUser(context.Context, uuid.UUID, memory.EmbeddingConfig) ([]memory.MemoryEmbeddingRecord, error)
	CompactSessionState(context.Context, uuid.UUID, string, int) (memory.SessionCompactionResult, error)
}

type memoryContextInput struct {
	Query string `json:"query"`
	Limit *int   `json:"limit,omitempty"`
}

type memoryFactIDInput struct {
	FactID string `json:"fact_id"`
}

type memoryListSummariesInput struct {
	Limit *int `json:"limit,omitempty"`
}

type memoryDeleteFactInput struct {
	FactID    string `json:"fact_id"`
	Confirmed bool   `json:"confirmed"`
}

type memoryRefreshSummariesInput struct {
	SummaryTypes []memory.SummaryType `json:"summary_types,omitempty"`
}

type memoryCompactSessionInput struct {
	Query string `json:"query,omitempty"`
	Limit *int   `json:"limit,omitempty"`
}

type memoryReindexOutput struct {
	Records   []memory.MemoryEmbeddingRecord `yaml:"records"`
	Truncated bool                           `yaml:"truncated"`
}

type memoryListSummariesOutput struct {
	Items []memory.Summary `yaml:"items"`
}

type memoryDeleteFactOutput struct {
	FactID    string `yaml:"fact_id"`
	Confirmed bool   `yaml:"confirmed"`
	Deleted   bool   `yaml:"deleted"`
}

func memoryTools(deps ReadOnlyToolDeps) []Tool {
	tools := []Tool{
		{
			Name:        "get_memory_context",
			Description: "Get bounded memory context for the authenticated user.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["query"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req memoryContextInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				result, err := deps.MemoryService.GetMemoryContext(ctx, userID, strings.TrimSpace(req.Query), clampMemoryLimit(req.Limit))
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(struct {
					Query string                 `yaml:"query"`
					Limit int                    `yaml:"limit"`
					Data  memory.RetrievalResult `yaml:"data"`
				}{Query: strings.TrimSpace(req.Query), Limit: clampMemoryLimit(req.Limit), Data: result})
			},
		},
		{
			Name:        "search_memory",
			Description: "Search the authenticated user's memory facts and summaries by semantic/query relevance.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["query"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req memoryContextInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				limit := clampMemoryLimit(req.Limit)
				query := strings.TrimSpace(req.Query)
				result, err := deps.MemoryService.SearchMemory(ctx, userID, query, limit)
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(struct {
					Query string                 `yaml:"query"`
					Limit int                    `yaml:"limit"`
					Data  memory.RetrievalResult `yaml:"data"`
				}{Query: query, Limit: limit, Data: result})
			},
		},
		{
			Name:        "get_memory_fact",
			Description: "Get a single memory fact by ID.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"fact_id":{"type":"string"}},"required":["fact_id"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req memoryFactIDInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				factID, err := uuid.Parse(strings.TrimSpace(req.FactID))
				if err != nil {
					return "", fmt.Errorf("invalid fact_id: %w", err)
				}
				fact, err := deps.MemoryService.GetMemoryFact(ctx, userID, factID)
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(fact)
			},
		},
		{
			Name:        "list_memory_summaries",
			Description: "List the authenticated user's memory summaries.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"limit":{"type":"integer","minimum":1,"maximum":10}},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req memoryListSummariesInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				summaries, err := deps.MemoryService.ListMemorySummaries(ctx, userID)
				if err != nil {
					return "", err
				}
				limit := clampSummaryLimit(req.Limit)
				if len(summaries) > limit {
					summaries = summaries[:limit]
				}
				return marshalToolResultYAML(memoryListSummariesOutput{Items: summaries})
			},
		},
		{
			Name:        "record_explicit_memory",
			Description: "Record an explicit memory fact for the authenticated user.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"category":{"type":"string"},"typed_key":{"type":"string"},"normalized_value":{"type":"string"},"subject":{"type":"string"},"predicate":{"type":"string"},"object":{"type":"string"},"details":{"type":"object"},"sensitivity":{"type":"string","enum":["normal","private","sensitive"]},"source_type":{"type":"string","enum":["explicit","correction","inferred","import","system"]},"source_ids":{"type":"array","items":{"type":"string"}},"confidence":{"type":"number","minimum":0,"maximum":1},"importance":{"type":"number","minimum":0,"maximum":1},"evidence_quote":{"type":"string"}},"required":["category","sensitivity","source_type","confidence","importance"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req memory.FactInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				fact, err := deps.MemoryService.RecordExplicitMemory(ctx, userID, req)
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(fact)
			},
		},
		{
			Name:        "propose_inferred_memory",
			Description: "Propose an inferred memory fact for the authenticated user.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"category":{"type":"string"},"typed_key":{"type":"string"},"normalized_value":{"type":"string"},"subject":{"type":"string"},"predicate":{"type":"string"},"object":{"type":"string"},"details":{"type":"object"},"sensitivity":{"type":"string","enum":["normal","private","sensitive"]},"source_type":{"type":"string","enum":["inferred"]},"source_ids":{"type":"array","items":{"type":"string"}},"confidence":{"type":"number","minimum":0,"maximum":1},"importance":{"type":"number","minimum":0,"maximum":1},"evidence_quote":{"type":"string"}},"required":["category","sensitivity","source_type","confidence","importance"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req memory.FactInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				proposal, err := deps.MemoryService.ProposeInferredMemory(ctx, userID, req)
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(proposal)
			},
		},
		{
			Name:        "update_memory_fact",
			Description: "Update an existing memory fact for the authenticated user.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"fact_id":{"type":"string"},"category":{"type":"string"},"typed_key":{"type":"string"},"normalized_value":{"type":"string"},"subject":{"type":"string"},"predicate":{"type":"string"},"object":{"type":"string"},"details":{"type":"object"},"sensitivity":{"type":"string","enum":["normal","private","sensitive"]},"source_type":{"type":"string","enum":["explicit","correction","inferred","import","system"]},"source_ids":{"type":"array","items":{"type":"string"}},"confidence":{"type":"number","minimum":0,"maximum":1},"importance":{"type":"number","minimum":0,"maximum":1},"evidence_quote":{"type":"string"}},"required":["fact_id"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req updateMemoryFactInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				factID, err := uuid.Parse(strings.TrimSpace(req.FactID))
				if err != nil {
					return "", fmt.Errorf("invalid fact_id: %w", err)
				}
				updated, err := deps.MemoryService.UpdateMemoryFact(ctx, userID, factID, req.Update())
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(updated)
			},
		},
		{
			Name:        "delete_memory_fact",
			Description: "Delete a memory fact for the authenticated user.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"fact_id":{"type":"string"},"confirmed":{"type":"boolean"}},"required":["fact_id","confirmed"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req memoryDeleteFactInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				if !req.Confirmed {
					return "", fmt.Errorf("confirmed=true is required")
				}
				factID, err := uuid.Parse(strings.TrimSpace(req.FactID))
				if err != nil {
					return "", fmt.Errorf("invalid fact_id: %w", err)
				}
				if err := deps.MemoryService.DeleteMemoryFact(ctx, userID, factID, true); err != nil {
					return "", err
				}
				return marshalToolResultYAML(memoryDeleteFactOutput{FactID: factID.String(), Confirmed: true, Deleted: true})
			},
		},
		{
			Name:        "refresh_memory_summaries",
			Description: "Refresh the authenticated user's memory summaries.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"summary_types":{"type":"array","items":{"type":"string","enum":["global_taste","anime_taste","western_taste","avoidances","current_context"]}}},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req memoryRefreshSummariesInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				if err := deps.MemoryService.RefreshMemorySummaries(ctx, userID, req.SummaryTypes...); err != nil {
					return "", err
				}
				return marshalToolResultYAML(struct {
					Refreshed []memory.SummaryType `yaml:"refreshed"`
				}{Refreshed: append([]memory.SummaryType(nil), req.SummaryTypes...)})
			},
		},
		{
			Name:        "reindex_memory",
			Description: "Rebuild the authenticated user's memory embeddings.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req struct{}
				if len(input) > 0 {
					if err := json.Unmarshal(input, &req); err != nil {
						return "", fmt.Errorf("invalid input: %w", err)
					}
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				records, err := deps.MemoryService.ReindexUser(ctx, userID, memory.EmbeddingConfig{})
				if err != nil {
					return "", err
				}
				limit := 20
				truncated := len(records) > limit
				if truncated {
					records = records[:limit]
				}
				return marshalToolResultYAML(memoryReindexOutput{Records: records, Truncated: truncated})
			},
		},
		{
			Name:        "compact_session_state",
			Description: "Compact the authenticated user's session memory state.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":20}},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req memoryCompactSessionInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.MemoryService == nil {
					return "", fmt.Errorf("memory service is not configured")
				}
				result, err := deps.MemoryService.CompactSessionState(ctx, userID, strings.TrimSpace(req.Query), clampMemoryLimit(req.Limit))
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(result)
			},
		},
	}
	return tools
}

type updateMemoryFactInput struct {
	FactID          string              `json:"fact_id"`
	Category        *memory.Category    `json:"category,omitempty"`
	TypedKey        *string             `json:"typed_key,omitempty"`
	NormalizedValue *string             `json:"normalized_value,omitempty"`
	Subject         *string             `json:"subject,omitempty"`
	Predicate       *string             `json:"predicate,omitempty"`
	Object          *string             `json:"object,omitempty"`
	Details         *json.RawMessage    `json:"details,omitempty"`
	Sensitivity     *memory.Sensitivity `json:"sensitivity,omitempty"`
	SourceType      *memory.SourceType  `json:"source_type,omitempty"`
	SourceIDs       *[]string           `json:"source_ids,omitempty"`
	Confidence      *float32            `json:"confidence,omitempty"`
	Importance      *float32            `json:"importance,omitempty"`
	EvidenceQuote   *string             `json:"evidence_quote,omitempty"`
}

func (i updateMemoryFactInput) Update() memory.FactUpdate {
	return memory.FactUpdate{
		Category:        i.Category,
		TypedKey:        i.TypedKey,
		NormalizedValue: i.NormalizedValue,
		Subject:         i.Subject,
		Predicate:       i.Predicate,
		Object:          i.Object,
		Details:         i.Details,
		Sensitivity:     i.Sensitivity,
		SourceType:      i.SourceType,
		SourceIDs:       i.SourceIDs,
		Confidence:      i.Confidence,
		Importance:      i.Importance,
		EvidenceQuote:   i.EvidenceQuote,
	}
}

func clampMemoryLimit(limit *int) int {
	const (
		defaultMemoryLimit = 10
		maxMemoryLimit     = 20
	)
	if limit == nil || *limit <= 0 {
		return defaultMemoryLimit
	}
	if *limit > maxMemoryLimit {
		return maxMemoryLimit
	}
	return *limit
}

func clampSummaryLimit(limit *int) int {
	const (
		defaultSummaryLimit = 5
		maxSummaryLimit     = 10
	)
	if limit == nil || *limit <= 0 {
		return defaultSummaryLimit
	}
	if *limit > maxSummaryLimit {
		return maxSummaryLimit
	}
	return *limit
}
