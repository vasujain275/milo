package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/agent"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/memory"
	"gopkg.in/yaml.v3"
)

type FeedProvider interface {
	GetFeed(ctx context.Context) (*discover.FeedResponse, error)
}

type runtimeStreamer interface {
	Stream(ctx context.Context, req agent.Request, emit func(agent.Event) error) error
}

type SessionMemory interface {
	GetSessionState(ctx context.Context, userID, conversationID uuid.UUID) (memory.SessionState, error)
	UpsertSessionState(ctx context.Context, userID, conversationID uuid.UUID, input memory.SessionStateInput) (memory.SessionState, error)
	CompactSessionStateForConversation(ctx context.Context, userID, conversationID uuid.UUID, query string, limit int) (memory.SessionCompactionResult, error)
	GetMemoryContext(ctx context.Context, userID uuid.UUID, query string, limit int) (memory.RetrievalResult, error)
}

type Service struct {
	feedProvider  FeedProvider
	runtime       runtimeStreamer
	sessionMemory SessionMemory
	logger        *logging.Logger
}

var runtimeFactory = func(model, apiKey string) runtimeStreamer {
	return agent.NewRuntime(model, apiKey)
}

func NewService(model, apiKey string, feedProvider ...FeedProvider) *Service {
	return newService(model, apiKey, nil, feedProvider...)
}

func NewServiceWithRegistry(model, apiKey string, registry *agent.Registry, feedProvider ...FeedProvider) *Service {
	return newService(model, apiKey, registry, feedProvider...)
}

func (s *Service) SetSessionMemory(sessionMemory SessionMemory) {
	s.sessionMemory = sessionMemory
}

func (s *Service) SetLogger(logger *logging.Logger) {
	s.logger = logger
	if setter, ok := s.runtime.(interface{ SetLogger(*logging.Logger) }); ok {
		setter.SetLogger(logger)
	}
}

func newService(model, apiKey string, registry *agent.Registry, feedProvider ...FeedProvider) *Service {
	if model == "" {
		model = "gemini-2.5-flash"
	}
	var provider FeedProvider
	if len(feedProvider) > 0 {
		provider = feedProvider[0]
	}

	svc := &Service{feedProvider: provider}
	if strings.TrimSpace(apiKey) != "" {
		svc.runtime = runtimeFactory(model, apiKey)
		if registry != nil {
			if setter, ok := svc.runtime.(interface{ SetRegistry(*agent.Registry) }); ok {
				setter.SetRegistry(registry)
			}
		}
	}
	return svc
}

func (s *Service) Stream(ctx context.Context, req StreamRequest, emit func(StreamEvent) error) error {
	message := strings.TrimSpace(req.Message)
	if message == "" {
		return fmt.Errorf("message is required")
	}

	conversationID, _ := parseConversationID(req.ConversationID)
	userID, hasUserID := auth.GetUserID(ctx)
	messageLength := len(message)
	streamFields := []any{"message_length", messageLength}
	if hasUserID {
		streamFields = append(streamFields, "user_id", userID.String())
	}
	if conversationID != uuid.Nil {
		streamFields = append(streamFields, "conversation_id", conversationID.String())
	}
	if s.logger != nil {
		s.logger.Info("chat stream started", streamFields...)
	}

	if conversationID != uuid.Nil {
		if err := s.recordSessionUserTurn(ctx, conversationID, message); err != nil && s.logger != nil {
			s.logger.Warn("failed to record chat user turn", append(streamFields, "error", err)...)
		}
	}

	recommendationUsed := false
	if isRecommendationRequest(message) && s.feedProvider != nil {
		if ok, err := s.streamRecommendationFeed(ctx, userID, conversationID, messageLength, emit); err != nil {
			if s.logger != nil {
				s.logger.Warn("chat recommendation short-circuit unavailable", append(streamFields, "error", err)...)
			}
		} else if ok {
			recommendationUsed = true
			if conversationID != uuid.Nil {
				if err := s.compactSessionIfNeeded(ctx, conversationID, message, true); err != nil && s.logger != nil {
					s.logger.Warn("failed to compact chat session after recommendation short-circuit", append(streamFields, "error", err)...)
				}
			}
			return nil
		}
	}

	if s.logger != nil {
		s.logger.Info("chat runtime path selected", append(streamFields, "runtime_path", "agent_runtime", "recommendation_short_circuit_used", recommendationUsed)...)
	}

	if s.runtime == nil {
		if s.logger != nil {
			s.logger.Warn("chat provider not configured", streamFields...)
		}
		return fmt.Errorf("chat provider not configured: GOOGLE_GENERATIVE_AI_API_KEY or GEMINI_API_KEY is missing")
	}

	promptContext := s.buildPromptContext(ctx, conversationID, message)
	var assistantText strings.Builder
	err := s.runtime.Stream(ctx, agent.Request{Message: message, Context: promptContext}, func(event agent.Event) error {
		if event.Type == "delta" && event.Text != "" {
			assistantText.WriteString(event.Text)
		}
		if event.Type == "tool_result" && event.ToolResult != nil {
			if event.ToolResult.Error != "" && s.logger != nil {
				s.logger.Warn("chat tool error", append(streamFields, "tool_name", event.ToolResult.Name, "tool_id", event.ToolResult.ID, "tool_step", event.ToolResult.Step, "error", event.ToolResult.Error)...)
			}
			if conversationID != uuid.Nil {
				if err := s.recordSessionToolRef(ctx, conversationID, event.ToolResult.ID, event.ToolResult.Name); err != nil && s.logger != nil {
					s.logger.Warn("failed to record chat tool reference", append(streamFields, "tool_name", event.ToolResult.Name, "tool_id", event.ToolResult.ID, "error", err)...)
				}
			}
		}
		if err := emit(StreamEvent{
			Type:       event.Type,
			Text:       event.Text,
			Message:    event.Message,
			ToolCall:   event.ToolCall,
			ToolResult: event.ToolResult,
		}); err != nil {
			return err
		}
		if event.Type == "tool_result" && event.ToolResult != nil {
			if proposalCard := memoryProposalCardFromToolResult(event.ToolResult); proposalCard != nil {
				if err := emit(StreamEvent{Type: "memory_proposal_card", MemoryProposalCard: proposalCard}); err != nil {
					return err
				}
			}
		}
		if event.Type == "done" && conversationID != uuid.Nil {
			if err := s.recordSessionAssistantTurn(ctx, conversationID, assistantText.String(), message); err != nil && s.logger != nil {
				s.logger.Warn("failed to record chat assistant turn", append(streamFields, "error", err)...)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if conversationID != uuid.Nil {
		if err := s.compactSessionIfNeeded(ctx, conversationID, message, false); err != nil && s.logger != nil {
			s.logger.Warn("failed to compact chat session after runtime stream", append(streamFields, "error", err)...)
		}
	}
	return nil
}

func (s *Service) streamRecommendationFeed(ctx context.Context, userID, conversationID uuid.UUID, messageLength int, emit func(StreamEvent) error) (bool, error) {
	feed, err := s.feedProvider.GetFeed(ctx)
	if err != nil || feed == nil {
		return false, err
	}

	section, cards := firstRecommendationCards(feed)
	if section == nil || len(cards) == 0 {
		return false, nil
	}

	if s.logger != nil {
		fields := []any{"message_length", messageLength, "runtime_path", "recommendation_short_circuit", "recommendation_short_circuit_used", true, "feed_id", feed.FeedID, "section_id", section.SectionID, "cards_emitted", len(cards)}
		if userID != uuid.Nil {
			fields = append(fields, "user_id", userID.String())
		}
		if conversationID != uuid.Nil {
			fields = append(fields, "conversation_id", conversationID.String())
		}
		s.logger.Info("chat recommendation short-circuit used", fields...)
	}

	intro := recommendationIntro(section)
	if intro != "" {
		if err := emit(StreamEvent{Type: "delta", Text: intro}); err != nil {
			return false, err
		}
	}

	for _, card := range cards {
		if err := emit(StreamEvent{
			Type: "recommendation_card",
			Card: &RecommendationCard{
				UnifiedTitleID:   card.UnifiedTitleID,
				TitleType:        card.TitleType,
				CanonicalName:    card.CanonicalName,
				PosterURL:        card.PosterURL,
				Year:             card.Year,
				ShortRationale:   recommendationCardRationale(card),
				MatchedSignals:   card.MatchedSignals,
				AvailableActions: card.AvailableActions,
			},
			FeedID:           feed.FeedID,
			SectionID:        section.SectionID,
			SectionNarration: section.Narration,
		}); err != nil {
			return false, err
		}
	}

	if err := emit(StreamEvent{Type: "done"}); err != nil {
		return false, err
	}
	return true, nil
}

func isRecommendationRequest(message string) bool {
	lower := strings.ToLower(message)
	phrases := []string{
		"recommend",
		"suggestion",
		"suggest",
		"what should i watch",
		"watch next",
		"pick for me",
	}
	for _, phrase := range phrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

func firstRecommendationCards(feed *discover.FeedResponse) (*discover.Section, []discover.Card) {
	for i := range feed.Sections {
		section := &feed.Sections[i]
		cards := make([]discover.Card, 0, minInt(3, len(section.Cards)))
		for _, card := range section.Cards {
			if strings.TrimSpace(card.CanonicalName) == "" {
				continue
			}
			cards = append(cards, card)
			if len(cards) == 3 {
				break
			}
		}
		if len(cards) > 0 {
			return section, cards
		}
	}
	return nil, nil
}

func recommendationIntro(section *discover.Section) string {
	parts := make([]string, 0, 2)
	if title := strings.TrimSpace(section.Title); title != "" {
		parts = append(parts, title)
	}
	if narration := strings.TrimSpace(section.Narration); narration != "" {
		parts = append(parts, narration)
	}
	if len(parts) == 0 {
		return "Here are a few picks from your feed."
	}
	return strings.Join(parts, "\n\n")
}

func recommendationCardRationale(card discover.Card) string {
	if rationale := strings.TrimSpace(card.ShortRationale); rationale != "" {
		return rationale
	}
	return "Pulled from your shared discover feed."
}

func memoryProposalCardFromToolResult(result *agent.ToolResult) *MemoryProposalCard {
	if result == nil || strings.TrimSpace(result.Name) != "propose_inferred_memory" || result.Error != "" {
		return nil
	}
	type proposalFactYAML struct {
		Category        memory.Category    `yaml:"category"`
		TypedKey        *string            `yaml:"typed_key"`
		NormalizedValue *string            `yaml:"normalized_value"`
		Subject         *string            `yaml:"subject"`
		Predicate       *string            `yaml:"predicate"`
		Object          *string            `yaml:"object"`
		Sensitivity     memory.Sensitivity `yaml:"sensitivity"`
		SourceType      memory.SourceType  `yaml:"source_type"`
		SourceIDs       []string           `yaml:"source_ids"`
		Confidence      float32            `yaml:"confidence"`
		Importance      float32            `yaml:"importance"`
		EvidenceQuote   *string            `yaml:"evidence_quote"`
	}
	type proposalYAML struct {
		ID                 uuid.UUID             `yaml:"id"`
		Fact               proposalFactYAML      `yaml:"fact"`
		Reasoning          any                   `yaml:"reasoning"`
		EvidenceMessageIDs []string              `yaml:"evidence_message_ids"`
		Status             memory.ProposalStatus `yaml:"status"`
	}
	var proposal proposalYAML
	if err := yaml.Unmarshal([]byte(result.Output), &proposal); err != nil || proposal.ID == uuid.Nil {
		return nil
	}
	fact := memory.FactInput{
		Category:        proposal.Fact.Category,
		TypedKey:        proposal.Fact.TypedKey,
		NormalizedValue: proposal.Fact.NormalizedValue,
		Subject:         proposal.Fact.Subject,
		Predicate:       proposal.Fact.Predicate,
		Object:          proposal.Fact.Object,
		Sensitivity:     proposal.Fact.Sensitivity,
		SourceType:      proposal.Fact.SourceType,
		SourceIDs:       proposal.Fact.SourceIDs,
		Confidence:      proposal.Fact.Confidence,
		Importance:      proposal.Fact.Importance,
		EvidenceQuote:   proposal.Fact.EvidenceQuote,
	}
	sourceIDs := append([]string(nil), fact.SourceIDs...)
	if len(sourceIDs) == 0 {
		sourceIDs = append(sourceIDs, proposal.EvidenceMessageIDs...)
	}
	return &MemoryProposalCard{
		ProposalID:    proposal.ID.String(),
		Status:        string(proposal.Status),
		DisplayText:   memoryProposalDisplayText(fact),
		Category:      string(fact.Category),
		Sensitivity:   string(fact.Sensitivity),
		EvidenceQuote: strings.TrimSpace(valueOrEmpty(fact.EvidenceQuote)),
		Reasoning:     strings.TrimSpace(fmt.Sprint(proposal.Reasoning)),
		SourceIDs:     sourceIDs,
	}
}

func memoryProposalDisplayText(input memory.FactInput) string {
	if value := strings.TrimSpace(valueOrEmpty(input.NormalizedValue)); value != "" {
		return value
	}
	parts := make([]string, 0, 3)
	if value := strings.TrimSpace(valueOrEmpty(input.Subject)); value != "" {
		parts = append(parts, value)
	}
	if value := strings.TrimSpace(valueOrEmpty(input.Predicate)); value != "" {
		parts = append(parts, value)
	}
	if value := strings.TrimSpace(valueOrEmpty(input.Object)); value != "" {
		parts = append(parts, value)
	}
	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	if value := strings.TrimSpace(string(input.Category)); value != "" {
		return value
	}
	return "Memory proposal"
}

func valueOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func parseConversationID(raw string) (uuid.UUID, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(trimmed)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func (s *Service) recordSessionUserTurn(ctx context.Context, conversationID uuid.UUID, message string) error {
	return s.updateSession(ctx, conversationID, func(state memory.SessionState) memory.SessionStateInput {
		turns := append([]memory.SessionTurn(nil), state.RawTurnWindow...)
		turns = append(turns, memory.SessionTurn{Role: "user", Content: message, CreatedAt: time.Now().UTC()})
		intent := strings.TrimSpace(message)
		if len(intent) > 120 {
			intent = intent[:120]
		}
		return memory.SessionStateInput{
			CurrentIntent:           stringPtr(intent),
			ActiveConstraints:       state.ActiveConstraints,
			SourceHandoff:           state.SourceHandoff,
			RecentTitleDecisionIDs:  state.RecentTitleDecisionIDs,
			PendingConfirmActions:   state.PendingConfirmActions,
			UnresolvedUserQuestions: state.UnresolvedUserQuestions,
			CurrentMoodContext:      state.CurrentMoodContext,
			ToolResultRefs:          state.ToolResultRefs,
			CandidatePoolRefs:       state.CandidatePoolRefs,
			LastResponseSummary:     state.LastResponseSummary,
			RawTurnWindow:           turns,
			CompactionMetadata:      state.CompactionMetadata,
			PromptBudgetPct:         estimatePromptBudget(turns),
			LastCompactedAt:         state.LastCompactedAt,
		}
	})
}

func (s *Service) recordSessionAssistantTurn(ctx context.Context, conversationID uuid.UUID, assistantText string, query string) error {
	return s.updateSession(ctx, conversationID, func(state memory.SessionState) memory.SessionStateInput {
		turns := append([]memory.SessionTurn(nil), state.RawTurnWindow...)
		if strings.TrimSpace(assistantText) != "" {
			turns = append(turns, memory.SessionTurn{Role: "assistant", Content: assistantText, CreatedAt: time.Now().UTC()})
		}
		summary := summarizeTurn(query, assistantText)
		return memory.SessionStateInput{
			CurrentIntent:           state.CurrentIntent,
			ActiveConstraints:       state.ActiveConstraints,
			SourceHandoff:           state.SourceHandoff,
			RecentTitleDecisionIDs:  state.RecentTitleDecisionIDs,
			PendingConfirmActions:   state.PendingConfirmActions,
			UnresolvedUserQuestions: state.UnresolvedUserQuestions,
			CurrentMoodContext:      state.CurrentMoodContext,
			ToolResultRefs:          state.ToolResultRefs,
			CandidatePoolRefs:       state.CandidatePoolRefs,
			LastResponseSummary:     &summary,
			RawTurnWindow:           turns,
			CompactionMetadata:      state.CompactionMetadata,
			PromptBudgetPct:         estimatePromptBudget(turns),
			LastCompactedAt:         state.LastCompactedAt,
		}
	})
}

func (s *Service) recordSessionToolRef(ctx context.Context, conversationID uuid.UUID, toolResultID, toolName string) error {
	return s.updateSession(ctx, conversationID, func(state memory.SessionState) memory.SessionStateInput {
		refID := strings.TrimSpace(toolResultID)
		if refID == "" {
			refID = strings.TrimSpace(toolName)
		}
		if refID == "" {
			refID = "tool_result"
		}
		label := strings.TrimSpace(toolName)
		if label == "" {
			label = refID
		}
		refs := append([]memory.SessionRef(nil), state.ToolResultRefs...)
		refs = append(refs, memory.SessionRef{ID: refID, Type: "tool_result", Label: label})
		return memory.SessionStateInput{
			CurrentIntent:           state.CurrentIntent,
			ActiveConstraints:       state.ActiveConstraints,
			SourceHandoff:           state.SourceHandoff,
			RecentTitleDecisionIDs:  state.RecentTitleDecisionIDs,
			PendingConfirmActions:   state.PendingConfirmActions,
			UnresolvedUserQuestions: state.UnresolvedUserQuestions,
			CurrentMoodContext:      state.CurrentMoodContext,
			ToolResultRefs:          refs,
			CandidatePoolRefs:       state.CandidatePoolRefs,
			LastResponseSummary:     state.LastResponseSummary,
			RawTurnWindow:           state.RawTurnWindow,
			CompactionMetadata:      state.CompactionMetadata,
			PromptBudgetPct:         state.PromptBudgetPct,
			LastCompactedAt:         state.LastCompactedAt,
		}
	})
}

func (s *Service) buildPromptContext(ctx context.Context, conversationID uuid.UUID, query string) string {
	if s.sessionMemory == nil || conversationID == uuid.Nil {
		return ""
	}
	userID, ok := auth.GetUserID(ctx)
	if !ok {
		return ""
	}
	state, stateErr := s.sessionMemory.GetSessionState(ctx, userID, conversationID)
	if stateErr != nil && s.logger != nil {
		s.logger.Warn("failed to retrieve chat session context", "user_id", userID.String(), "conversation_id", conversationID.String(), "query_length", len(query), "context_kind", "session_state", "error", stateErr)
	}
	memoryContext, memoryErr := s.sessionMemory.GetMemoryContext(ctx, userID, query, 12)
	if memoryErr != nil && s.logger != nil {
		s.logger.Warn("failed to retrieve chat memory context", "user_id", userID.String(), "conversation_id", conversationID.String(), "query_length", len(query), "context_kind", "memory_context", "memory_limit", 12, "error", memoryErr)
	}
	var b strings.Builder
	b.WriteString("milo_context:\n")
	if state.LastResponseSummary != nil && strings.TrimSpace(*state.LastResponseSummary) != "" {
		b.WriteString("  session_summary: |\n    ")
		b.WriteString(strings.ReplaceAll(strings.TrimSpace(*state.LastResponseSummary), "\n", "\n    "))
		b.WriteString("\n")
	}
	if len(state.RawTurnWindow) > 0 {
		b.WriteString("  recent_turns:\n")
		for _, turn := range state.RawTurnWindow {
			content := strings.TrimSpace(turn.Content)
			if len(content) > 240 {
				content = content[:240]
			}
			b.WriteString("    - role: ")
			b.WriteString(turn.Role)
			b.WriteString("\n      content: |\n        ")
			b.WriteString(strings.ReplaceAll(content, "\n", "\n        "))
			b.WriteString("\n")
		}
	}
	if len(memoryContext.Summaries) > 0 {
		b.WriteString("  memory_summaries:\n")
		for _, summary := range memoryContext.Summaries {
			b.WriteString("    - type: ")
			b.WriteString(string(summary.Summary.SummaryType))
			b.WriteString("\n      text: |\n        ")
			b.WriteString(strings.ReplaceAll(strings.TrimSpace(summary.Summary.SummaryText), "\n", "\n        "))
			b.WriteString("\n")
		}
	}
	if len(memoryContext.Facts) > 0 {
		b.WriteString("  memory_facts:\n")
		for _, fact := range memoryContext.Facts {
			b.WriteString("    - id: ")
			b.WriteString(fact.Fact.ID.String())
			b.WriteString("\n      category: ")
			b.WriteString(string(fact.Fact.Category))
			b.WriteString("\n      sensitivity: ")
			b.WriteString(string(fact.Fact.Sensitivity))
			if fact.Fact.NormalizedValue != nil {
				b.WriteString("\n      value: ")
				b.WriteString(*fact.Fact.NormalizedValue)
			}
			b.WriteString("\n")
		}
	}
	if lookup := earlierChatLookupContext(query, state); lookup != "" {
		b.WriteString(lookup)
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}

func earlierChatLookupContext(query string, state memory.SessionState) string {
	if !isEarlierChatLookupRequest(query) {
		return ""
	}
	turns := state.RawTurnWindow
	if len(turns) == 0 {
		return "earlier_chat_lookup:\n  turns: []"
	}
	if len(turns) > 6 {
		turns = turns[len(turns)-6:]
	}
	var b strings.Builder
	b.WriteString("earlier_chat_lookup:\n")
	b.WriteString("  turns:\n")
	for _, turn := range turns {
		content := strings.TrimSpace(turn.Content)
		if len(content) > 200 {
			content = content[:200]
		}
		b.WriteString("    - role: ")
		b.WriteString(turn.Role)
		b.WriteString("\n      content: |\n        ")
		b.WriteString(strings.ReplaceAll(content, "\n", "\n        "))
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}

func isEarlierChatLookupRequest(query string) bool {
	lower := strings.ToLower(strings.TrimSpace(query))
	phrases := []string{
		"earlier in this chat",
		"earlier in the chat",
		"earlier in chat",
		"what did i say earlier",
		"what did we say earlier",
		"look earlier",
		"look back",
	}
	for _, phrase := range phrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

func (s *Service) compactSessionIfNeeded(ctx context.Context, conversationID uuid.UUID, query string, meaningfulChange bool) error {
	if s.sessionMemory == nil {
		return nil
	}
	userID, ok := auth.GetUserID(ctx)
	if !ok {
		return nil
	}
	state, err := s.sessionMemory.GetSessionState(ctx, userID, conversationID)
	if err != nil {
		return nil
	}
	userTurns := 0
	for _, turn := range state.RawTurnWindow {
		if turn.Role == "user" {
			userTurns++
		}
	}
	if memory.ShouldCompactSession(state, state.PromptBudgetPct, userTurns, meaningfulChange) {
		_, err = s.sessionMemory.CompactSessionStateForConversation(ctx, userID, conversationID, query, 10)
	}
	return err
}

func (s *Service) updateSession(ctx context.Context, conversationID uuid.UUID, build func(memory.SessionState) memory.SessionStateInput) error {
	if s.sessionMemory == nil {
		return nil
	}
	userID, ok := auth.GetUserID(ctx)
	if !ok {
		return nil
	}
	state, _ := s.sessionMemory.GetSessionState(ctx, userID, conversationID)
	_, err := s.sessionMemory.UpsertSessionState(ctx, userID, conversationID, build(state))
	return err
}

func estimatePromptBudget(turns []memory.SessionTurn) float32 {
	chars := 0
	for _, turn := range turns {
		chars += len(turn.Content)
	}
	budget := float32(chars) / 12000
	if budget > 1 {
		return 1
	}
	return budget
}

func summarizeTurn(query string, assistantText string) string {
	text := strings.TrimSpace(query)
	reply := strings.TrimSpace(assistantText)
	if len(reply) > 160 {
		reply = reply[:160]
	}
	if reply != "" {
		text += " -> " + reply
	}
	if len(text) > 240 {
		return text[:240]
	}
	return text
}

func stringPtr(v string) *string { return &v }

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
