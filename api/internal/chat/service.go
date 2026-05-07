package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/agent"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/memory"
)

type FeedProvider interface {
	GetFeed(ctx context.Context) (*discover.FeedResponse, error)
}

type discoverActionRecorder interface {
	RecordAction(ctx context.Context, userID uuid.UUID, req discover.ActionRequest) (*discover.ActionResponse, error)
}

type SessionMemory interface {
	GetSessionState(ctx context.Context, userID, conversationID uuid.UUID) (memory.SessionState, error)
	UpsertSessionState(ctx context.Context, userID, conversationID uuid.UUID, input memory.SessionStateInput) (memory.SessionState, error)
	CompactSessionStateForConversation(ctx context.Context, userID, conversationID uuid.UUID, query string, limit int) (memory.SessionCompactionResult, error)
	GetMemoryContext(ctx context.Context, userID uuid.UUID, query string, limit int) (memory.RetrievalResult, error)
}

type Store interface {
	GetPrimaryConversationByUser(ctx context.Context, userID pgtype.UUID) (postgres.Conversation, error)
	CreateConversation(ctx context.Context, arg postgres.CreateConversationParams) (postgres.Conversation, error)
	CreateMessage(ctx context.Context, arg postgres.CreateMessageParams) (postgres.CreateMessageRow, error)
	ListMessages(ctx context.Context, arg postgres.ListMessagesParams) ([]postgres.Message, error)
	CreateChatPendingAction(ctx context.Context, arg postgres.CreateChatPendingActionParams) (postgres.ChatPendingAction, error)
	GetChatPendingActionByIDAndUser(ctx context.Context, arg postgres.GetChatPendingActionByIDAndUserParams) (postgres.ChatPendingAction, error)
	UpdateChatPendingActionStatus(ctx context.Context, arg postgres.UpdateChatPendingActionStatusParams) (postgres.ChatPendingAction, error)
	GetUnifiedTitleByID(ctx context.Context, id pgtype.UUID) (postgres.UnifiedTitle, error)
	GetTitleProviderIDs(ctx context.Context, unifiedTitleID pgtype.UUID) ([]postgres.TitleProviderID, error)
}

type Service struct {
	store                  Store
	sessionMemory          SessionMemory
	runner                 agent.Runner
	discoverActionRecorder discoverActionRecorder
	logger                 *logging.Logger

	registryMu sync.Mutex
	registry   *runRegistry
}

func NewService(model, apiKey string, feedProvider ...FeedProvider) *Service {
	return &Service{registry: newRunRegistry()}
}

func NewServiceWithRegistry(model, apiKey string, registry any, feedProvider ...FeedProvider) *Service {
	svc := NewService(model, apiKey, feedProvider...)
	if runRegistry, ok := registry.(*runRegistry); ok && runRegistry != nil {
		svc.registry = runRegistry
	}
	return svc
}

func (s *Service) SetStore(store Store) {
	s.store = store
}

func (s *Service) SetSessionMemory(sessionMemory SessionMemory) {
	s.sessionMemory = sessionMemory
}

func (s *Service) SetAgentRunner(runner agent.Runner) {
	s.runner = runner
}

func (s *Service) SetLogger(logger *logging.Logger) {
	s.logger = logger
}

func (s *Service) SetDiscoverActionRecorder(recorder discoverActionRecorder) {
	s.discoverActionRecorder = recorder
}

func (s *Service) ensureRegistry() *runRegistry {
	s.registryMu.Lock()
	defer s.registryMu.Unlock()
	if s.registry == nil {
		s.registry = newRunRegistry()
	}
	return s.registry
}

func (s *Service) SendMessage(ctx context.Context, req SendMessageRequest) (SendMessageResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return SendMessageResponse{}, err
	}
	if s.store == nil {
		return SendMessageResponse{}, fmt.Errorf("chat store is not configured")
	}

	message := strings.TrimSpace(req.Message)
	if message == "" {
		return SendMessageResponse{}, fmt.Errorf("message is required")
	}

	handoff, err := normalizeSendMessageHandoff(req.Handoff)
	if err != nil {
		return SendMessageResponse{}, err
	}

	conversation, err := s.ensurePrimaryConversation(ctx, userID)
	if err != nil {
		return SendMessageResponse{}, err
	}

	if _, err := s.store.CreateMessage(ctx, postgres.CreateMessageParams{
		ConversationID: conversation.ID,
		Role:           "user",
		Content:        message,
	}); err != nil {
		return SendMessageResponse{}, err
	}

	runID := uuid.NewString()
	conversationID := pgUUIDString(conversation.ID)
	registry := s.ensureRegistry()
	registry.QueueRun(userID, conversationID, runID, message, handoff)

	if s.logger != nil {
		s.logger.Info("chat message accepted", "run_id", runID, "conversation_id", conversationID, "message_length", len(message))
	}
	return SendMessageResponse{RunID: runID, ConversationID: conversationID, Status: RunQueuedStatus}, nil
}

func (s *Service) ListMessages(ctx context.Context, req ListMessagesRequest) (ListMessagesResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return ListMessagesResponse{}, err
	}
	if s.store == nil {
		return ListMessagesResponse{}, fmt.Errorf("chat store is not configured")
	}

	conversationID := strings.TrimSpace(req.ConversationID)
	if conversationID == "" {
		conversation, err := s.ensurePrimaryConversation(ctx, userID)
		if err != nil {
			return ListMessagesResponse{}, err
		}
		conversationID = pgUUIDString(conversation.ID)
	}

	parsedConversationID, err := uuid.Parse(conversationID)
	if err != nil {
		return ListMessagesResponse{}, fmt.Errorf("conversation id is invalid")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if req.Offset < 0 {
		req.Offset = 0
	}

	rows, err := s.store.ListMessages(ctx, postgres.ListMessagesParams{
		UserID:         uuidToPgtype(userID),
		ConversationID: uuidToPgtype(parsedConversationID),
		Limit:          limit,
		Offset:         req.Offset,
	})
	if err != nil {
		return ListMessagesResponse{}, err
	}

	messages := make([]ThreadMessage, 0, len(rows))
	for _, row := range rows {
		message := ThreadMessage{
			ID:             pgUUIDString(row.ID),
			ConversationID: pgUUIDString(row.ConversationID),
			Role:           row.Role,
			Content:        row.Content,
			CreatedAt:      row.CreatedAt.Time,
		}
		if row.Role == "assistant" {
			if parts := messagePartsFromStoredContent(row.Content); len(parts) > 0 {
				message.Parts = parts
				message.Content = textFromMessageParts(parts)
			}
		}
		messages = append(messages, message)
	}

	return ListMessagesResponse{ConversationID: conversationID, Messages: messages}, nil
}

func (s *Service) StreamRunEvents(ctx context.Context, runID string, emit func(string, any) error) error {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return fmt.Errorf("run id is required")
	}

	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return err
	}

	registry := s.ensureRegistry()
	run, ok := registry.GetRun(runID)
	if !ok {
		return fmt.Errorf("run not found")
	}
	if run.userID != userID {
		return fmt.Errorf("forbidden")
	}

	if run.status == RunStoppedStatus {
		return emit(RunStatusEventName, NewRunStatusEvent(runID, RunStoppedStatus))
	}
	if run.status == RunCompletedStatus {
		return emit(RunStatusEventName, NewRunStatusEvent(runID, RunCompletedStatus))
	}

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	registry.AttachCancel(runID, cancel)

	placeholderChunks := []string{"Placeholder ", "response ", "from the chat skeleton."}
	placeholderText := strings.Join(placeholderChunks, "")

	isStopped := func() bool {
		return streamCtx.Err() != nil || registry.IsStopped(runID)
	}
	stopRun := func() error {
		registry.MarkStopped(runID)
		return emit(RunStatusEventName, NewRunStatusEvent(runID, RunStoppedStatus))
	}
	emitStatus := func(status string) error {
		if !registry.AdvanceStatus(runID, status) {
			return stopRun()
		}
		if err := emit(RunStatusEventName, NewRunStatusEvent(runID, status)); err != nil {
			return err
		}
		if isStopped() {
			return stopRun()
		}
		return nil
	}
	collectTitleCards := func(refs []agent.TitleReference) []TitleCardItem {
		return s.collectTitleCards(ctx, refs)
	}
	buildCompletedEvent := func(text string, refs []agent.TitleReference) MessageCompletedEvent {
		parts := []MessagePart{TextPart(text)}
		if items := collectTitleCards(refs); len(items) > 0 {
			parts = append(parts, TitleCardsPart(items...))
		}
		return NewMessageCompletedEvent(runID, parts...)
	}

	if s.runner == nil {
		steps := []struct {
			event string
			data  any
		}{
			{RunStatusEventName, NewRunStatusEvent(runID, RunRunningStatus)},
			{RunStatusEventName, NewRunStatusEvent(runID, RunStreamingStatus)},
		}

		for _, step := range steps {
			if isStopped() {
				return stopRun()
			}
			if !registry.AdvanceStatus(runID, step.data.(RunStatusEvent).Status) {
				return stopRun()
			}
			if err := emit(step.event, step.data); err != nil {
				return err
			}
			if isStopped() {
				return stopRun()
			}
		}

		for _, chunk := range placeholderChunks {
			if isStopped() {
				return stopRun()
			}
			if err := emit(MessageDeltaEventName, NewMessageDeltaEvent(runID, chunk)); err != nil {
				return err
			}
			if isStopped() {
				return stopRun()
			}
		}

		if isStopped() {
			return stopRun()
		}
		if !registry.AdvanceStatus(runID, RunCompletedStatus) {
			return stopRun()
		}
		completedEvent := buildCompletedEvent(placeholderText, nil)
		if err := s.persistCompletedAssistantMessage(ctx, run.conversationID, completedEvent); err != nil {
			return err
		}
		if err := emit(MessageCompletedName, completedEvent); err != nil {
			return err
		}
		if isStopped() {
			return stopRun()
		}
		s.recordCompletedSessionState(ctx, run, placeholderText, completedEvent)

		return emit(RunStatusEventName, NewRunStatusEvent(runID, RunCompletedStatus))
	}

	if err := emitStatus(RunRunningStatus); err != nil {
		return err
	}
	if err := emitStatus(RunStreamingStatus); err != nil {
		return err
	}

	prompt := strings.TrimSpace(run.message)
	if prompt == "" {
		return fmt.Errorf("run message is required")
	}

	agentContext := ""
	if s.sessionMemory != nil {
		if contextResult, err := s.sessionMemory.GetMemoryContext(streamCtx, userID, prompt, 10); err == nil {
			if raw, err := json.Marshal(contextResult); err == nil && string(raw) != "{}" {
				agentContext = string(raw)
			}
		}
	}
	if handoffContext := serializedHandoffContext(run.handoff); handoffContext != "" {
		if agentContext != "" {
			agentContext += "\n"
		}
		agentContext += handoffContext
	}

	var responseText strings.Builder
	var collectedTitleRefs []agent.TitleReference
	emitAgentEvent := func(event agent.Event) error {
		if isStopped() {
			return context.Canceled
		}
		switch event.Type {
		case "delta":
			if event.Text == "" {
				return nil
			}
			responseText.WriteString(event.Text)
			return emit(MessageDeltaEventName, NewMessageDeltaEvent(runID, event.Text))
		case "tool_result":
			if event.ToolResult != nil && len(event.ToolResult.TitleRefs) > 0 {
				collectedTitleRefs = append(collectedTitleRefs, event.ToolResult.TitleRefs...)
			}
			return nil
		default:
			return nil
		}
	}

	err = s.runner.Stream(streamCtx, agent.Request{Message: prompt, Context: agentContext}, emitAgentEvent)
	if err != nil {
		if isStopped() || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return stopRun()
		}
		return err
	}
	if isStopped() {
		return stopRun()
	}
	if !registry.AdvanceStatus(runID, RunCompletedStatus) {
		return stopRun()
	}
	completedEvent := buildCompletedEvent(responseText.String(), collectedTitleRefs)
	if err := s.persistCompletedAssistantMessage(ctx, run.conversationID, completedEvent); err != nil {
		return err
	}
	if err := emit(MessageCompletedName, completedEvent); err != nil {
		return err
	}
	if isStopped() {
		return stopRun()
	}
	s.recordCompletedSessionState(ctx, run, responseText.String(), completedEvent)

	return emit(RunStatusEventName, NewRunStatusEvent(runID, RunCompletedStatus))
}

func (s *Service) persistCompletedAssistantMessage(ctx context.Context, conversationID string, completedEvent MessageCompletedEvent) error {
	if s.store == nil {
		return fmt.Errorf("chat store is not configured")
	}
	parsedConversationID, err := uuid.Parse(strings.TrimSpace(conversationID))
	if err != nil {
		return fmt.Errorf("conversation id is invalid")
	}
	payload, err := json.Marshal(completedEvent.Data)
	if err != nil {
		return fmt.Errorf("marshal assistant message parts: %w", err)
	}
	_, err = s.store.CreateMessage(ctx, postgres.CreateMessageParams{
		ConversationID: uuidToPgtype(parsedConversationID),
		Role:           "assistant",
		Content:        string(payload),
	})
	if err != nil {
		return fmt.Errorf("persist assistant message: %w", err)
	}
	return nil
}

func messagePartsFromStoredContent(content string) []MessagePart {
	content = strings.TrimSpace(content)
	if content == "" || !strings.HasPrefix(content, "{") {
		return nil
	}
	var data MessageCompletedData
	if err := json.Unmarshal([]byte(content), &data); err != nil || len(data.Parts) == 0 {
		return nil
	}
	return data.Parts
}

func textFromMessageParts(parts []MessagePart) string {
	var text strings.Builder
	for _, part := range parts {
		if part.Type == MessagePartTextType {
			text.WriteString(part.Text)
		}
	}
	return text.String()
}

func (s *Service) collectTitleCards(ctx context.Context, refs []agent.TitleReference) []TitleCardItem {
	if len(refs) == 0 {
		return nil
	}
	items := make([]TitleCardItem, 0, len(refs))
	seen := make(map[string]struct{}, len(refs))
	for _, ref := range refs {
		item := s.titleCardItemFromReference(ctx, ref)
		if item.TitleID == "" {
			continue
		}
		if _, ok := seen[item.TitleID]; ok {
			continue
		}
		seen[item.TitleID] = struct{}{}
		items = append(items, item)
	}
	return items
}

func (s *Service) titleCardItemFromReference(ctx context.Context, ref agent.TitleReference) TitleCardItem {
	item := titleCardItemFromAgentReference(ref)
	if s.store == nil {
		return item
	}

	catalogID, ok := canonicalTitleIDFromAgentReference(ref)
	if !ok {
		return item
	}

	title, err := s.store.GetUnifiedTitleByID(ctx, catalogID)
	if err != nil {
		return item
	}

	item = TitleCardItem{
		TitleID:     pgUUIDString(title.ID),
		MediaType:   strings.TrimSpace(title.TitleType),
		Title:       strings.TrimSpace(title.CanonicalName),
		QuickReason: strings.TrimSpace(ref.QuickReason),
	}
	if title.Year.Valid {
		item.Year = int(title.Year.Int32)
	}
	if title.PosterUrl.Valid {
		item.PosterURL = strings.TrimSpace(title.PosterUrl.String)
	}

	providerIDs := titleProviderIDsFromCatalog(ctx, s.store, title.ID)
	item.ProviderIDs = mergeMissingStringMaps(providerIDs, ref.ProviderIDs)
	return item
}

func canonicalTitleIDFromAgentReference(ref agent.TitleReference) (pgtype.UUID, bool) {
	if id, err := uuid.Parse(strings.TrimSpace(ref.UnifiedTitleID)); err == nil {
		return uuidToPgtype(id), true
	}
	if id, err := uuid.Parse(strings.TrimSpace(ref.TitleID)); err == nil {
		return uuidToPgtype(id), true
	}
	return pgtype.UUID{}, false
}

func titleCardItemFromAgentReference(ref agent.TitleReference) TitleCardItem {
	titleID := strings.TrimSpace(ref.UnifiedTitleID)
	if titleID == "" {
		titleID = strings.TrimSpace(ref.TitleID)
	}
	item := TitleCardItem{
		TitleID:     titleID,
		MediaType:   strings.TrimSpace(ref.MediaType),
		Title:       strings.TrimSpace(ref.Title),
		Year:        ref.Year,
		PosterURL:   strings.TrimSpace(ref.PosterURL),
		QuickReason: strings.TrimSpace(ref.QuickReason),
	}
	if len(ref.ProviderIDs) > 0 {
		item.ProviderIDs = cloneStringMap(ref.ProviderIDs)
	}
	return item
}

func titleProviderIDsFromCatalog(ctx context.Context, store Store, titleID pgtype.UUID) map[string]string {
	providerRows, err := store.GetTitleProviderIDs(ctx, titleID)
	if err != nil {
		return nil
	}
	providerIDs := make(map[string]string, len(providerRows))
	for _, providerRow := range providerRows {
		provider := strings.TrimSpace(providerRow.Provider)
		providerID := strings.TrimSpace(providerRow.ProviderID)
		if provider == "" || providerID == "" {
			continue
		}
		providerIDs[provider] = providerID
	}
	return providerIDs
}

func mergeMissingStringMaps(primary, secondary map[string]string) map[string]string {
	if len(primary) == 0 && len(secondary) == 0 {
		return nil
	}
	out := cloneStringMap(primary)
	if out == nil {
		out = make(map[string]string, len(secondary))
	}
	for key, value := range secondary {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		if _, ok := out[key]; !ok {
			out[key] = value
		}
	}
	return out
}

func cloneStringMap(input map[string]string) map[string]string {
	if len(input) == 0 {
		return nil
	}
	out := make(map[string]string, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func (s *Service) recordCompletedSessionState(ctx context.Context, run runRecord, assistantResponse string, completedEvent MessageCompletedEvent) {
	if s.sessionMemory == nil {
		return
	}

	conversationID, err := uuid.Parse(strings.TrimSpace(run.conversationID))
	if err != nil {
		return
	}

	state, err := s.sessionMemory.GetSessionState(ctx, run.userID, conversationID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		if s.logger != nil {
			s.logger.Warn("chat session state read failed after completion", "run_id", run.runID, "conversation_id", run.conversationID, "error", err)
		}
		return
	}

	titleDecisionIDs, confirmActions := completedSessionRefs(completedEvent)
	now := time.Now().UTC()
	rawTurns := append([]memory.SessionTurn(nil), state.RawTurnWindow...)
	rawTurns = append(rawTurns,
		memory.SessionTurn{Role: "user", Content: strings.TrimSpace(run.message), CreatedAt: now},
		memory.SessionTurn{Role: "assistant", Content: strings.TrimSpace(assistantResponse), CreatedAt: now},
	)
	summary := compactAssistantResponseSummary(assistantResponse)
	input := memory.SessionStateInput{
		CurrentIntent:           state.CurrentIntent,
		ActiveConstraints:       append([]string(nil), state.ActiveConstraints...),
		SourceHandoff:           state.SourceHandoff,
		RecentTitleDecisionIDs:  append([]uuid.UUID(nil), state.RecentTitleDecisionIDs...),
		PendingConfirmActions:   append([]memory.SessionActionRef(nil), state.PendingConfirmActions...),
		UnresolvedUserQuestions: append([]string(nil), state.UnresolvedUserQuestions...),
		CurrentMoodContext:      state.CurrentMoodContext,
		ToolResultRefs:          append([]memory.SessionRef(nil), state.ToolResultRefs...),
		CandidatePoolRefs:       append([]memory.SessionRef(nil), state.CandidatePoolRefs...),
		LastResponseSummary:     &summary,
		RawTurnWindow:           capSessionTurns(rawTurns, 12),
		CompactionMetadata:      cloneAnyMap(state.CompactionMetadata),
		PromptBudgetPct:         estimateSessionPromptBudgetPct(rawTurns, assistantResponse),
		LastCompactedAt:         state.LastCompactedAt,
	}
	if run.handoff != nil {
		input.SourceHandoff = sessionHandoffFromSendMessageHandoff(run.handoff)
	}
	if len(titleDecisionIDs) > 0 {
		input.RecentTitleDecisionIDs = append(input.RecentTitleDecisionIDs, titleDecisionIDs...)
	}
	if len(confirmActions) > 0 {
		input.PendingConfirmActions = append(input.PendingConfirmActions, confirmActions...)
	}

	updatedState, err := s.sessionMemory.UpsertSessionState(ctx, run.userID, conversationID, input)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("chat session state upsert failed after completion", "run_id", run.runID, "conversation_id", run.conversationID, "error", err)
		}
		return
	}

	if !memory.ShouldCompactSession(updatedState, updatedState.PromptBudgetPct, countSessionTurns(updatedState.RawTurnWindow, "user"), run.handoff != nil || len(titleDecisionIDs) > 0 || len(confirmActions) > 0) {
		return
	}

	if _, err := s.sessionMemory.CompactSessionStateForConversation(ctx, run.userID, conversationID, strings.TrimSpace(run.message), 10); err != nil {
		if s.logger != nil {
			s.logger.Warn("chat session compaction failed after completion", "run_id", run.runID, "conversation_id", run.conversationID, "error", err)
		}
	}
}

func completedSessionRefs(event MessageCompletedEvent) ([]uuid.UUID, []memory.SessionActionRef) {
	titleDecisionIDs := make([]uuid.UUID, 0)
	confirmActions := make([]memory.SessionActionRef, 0)
	for _, part := range event.Data.Parts {
		switch part.Type {
		case MessagePartTitleCardsType:
			for _, item := range part.Items {
				if id, err := uuid.Parse(strings.TrimSpace(item.TitleID)); err == nil {
					titleDecisionIDs = append(titleDecisionIDs, id)
				}
			}
		case MessagePartConfirmActionType:
			if actionID := strings.TrimSpace(part.ActionID); actionID != "" {
				confirmActions = append(confirmActions, memory.SessionActionRef{ID: actionID, Kind: strings.TrimSpace(part.Kind), Label: strings.TrimSpace(part.Label)})
			}
		}
	}
	return titleDecisionIDs, confirmActions
}

func sessionHandoffFromSendMessageHandoff(handoff *SendMessageHandoff) *memory.SessionHandoff {
	if handoff == nil {
		return nil
	}
	return &memory.SessionHandoff{
		Source: strings.TrimSpace(handoff.SourceSurface),
		Target: firstNonEmpty(strings.TrimSpace(handoff.TitleID), strings.TrimSpace(handoff.SectionID), strings.TrimSpace(handoff.FeedID)),
		Notes:  firstNonEmpty(strings.TrimSpace(handoff.Prompt), strings.TrimSpace(handoff.Rationale), strings.TrimSpace(handoff.Context)),
	}
}

func compactAssistantResponseSummary(text string) string {
	normalized := strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
	if normalized == "" {
		return "assistant response"
	}
	if len(normalized) <= 160 {
		return normalized
	}
	return strings.TrimSpace(normalized[:160])
}

func estimateSessionPromptBudgetPct(rawTurns []memory.SessionTurn, summary string) float32 {
	turnFactor := float32(len(rawTurns)) / 12
	if turnFactor > 1 {
		turnFactor = 1
	}
	summaryFactor := float32(len(summary)) / 160
	if summaryFactor > 1 {
		summaryFactor = 1
	}
	budget := (turnFactor * 0.7) + (summaryFactor * 0.3)
	if budget < 0 {
		return 0
	}
	if budget > 1 {
		return 1
	}
	return budget
}

func countSessionTurns(turns []memory.SessionTurn, role string) int {
	count := 0
	for _, turn := range turns {
		if strings.EqualFold(strings.TrimSpace(turn.Role), role) {
			count++
		}
	}
	return count
}

func capSessionTurns(turns []memory.SessionTurn, limit int) []memory.SessionTurn {
	if limit <= 0 {
		return nil
	}
	if len(turns) <= limit {
		return append([]memory.SessionTurn(nil), turns...)
	}
	return append([]memory.SessionTurn(nil), turns[len(turns)-limit:]...)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func cloneAnyMap(input map[string]any) map[string]any {
	if len(input) == 0 {
		return nil
	}
	out := make(map[string]any, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func (s *Service) StopRun(ctx context.Context, runID string) (RunControlResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return RunControlResponse{}, err
	}

	runID = strings.TrimSpace(runID)
	if runID == "" {
		return RunControlResponse{}, fmt.Errorf("run id is required")
	}

	registry := s.ensureRegistry()
	run, ok := registry.GetRun(runID)
	if !ok {
		return RunControlResponse{}, fmt.Errorf("run not found")
	}
	if run.userID != userID {
		return RunControlResponse{}, fmt.Errorf("forbidden")
	}

	registry.MarkStopped(runID)
	return RunControlResponse{RunID: runID, Status: RunStoppedStatus}, nil
}

func (s *Service) CreatePendingAction(ctx context.Context, req CreatePendingActionRequest) (ActionControlResponse, error) {
	action, err := s.createPendingAction(ctx, req)
	if err != nil {
		return ActionControlResponse{}, err
	}

	return ActionControlResponse{ActionID: pgUUIDString(action.ID), Status: action.Status}, nil
}

func (s *Service) CreatePendingActionPart(ctx context.Context, req CreatePendingActionRequest, label, confirmText, cancelText string) (MessagePart, error) {
	action, err := s.createPendingAction(ctx, req)
	if err != nil {
		return MessagePart{}, err
	}

	part := ConfirmActionPart(pgUUIDString(action.ID), action.Kind, pgUUIDString(action.TitleID), label, confirmText, cancelText)
	part.Status = action.Status
	return part, nil
}

func (s *Service) createPendingAction(ctx context.Context, req CreatePendingActionRequest) (postgres.ChatPendingAction, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return postgres.ChatPendingAction{}, err
	}
	if s.store == nil {
		return postgres.ChatPendingAction{}, fmt.Errorf("chat store is not configured")
	}

	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		return postgres.ChatPendingAction{}, fmt.Errorf("kind is required")
	}

	var conversationID pgtype.UUID
	if strings.TrimSpace(req.ConversationID) != "" {
		parsedConversationID, err := uuid.Parse(strings.TrimSpace(req.ConversationID))
		if err != nil {
			return postgres.ChatPendingAction{}, fmt.Errorf("conversation id is invalid")
		}
		conversationID = uuidToPgtype(parsedConversationID)
	}

	var titleID pgtype.UUID
	if strings.TrimSpace(req.TitleID) != "" {
		parsedTitleID, err := uuid.Parse(strings.TrimSpace(req.TitleID))
		if err != nil {
			return postgres.ChatPendingAction{}, fmt.Errorf("title id is invalid")
		}
		titleID = uuidToPgtype(parsedTitleID)
	}

	payload := req.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}

	return s.store.CreateChatPendingAction(ctx, postgres.CreateChatPendingActionParams{
		UserID:         uuidToPgtype(userID),
		ConversationID: conversationID,
		Kind:           kind,
		TitleID:        titleID,
		Payload:        []byte(payload),
		Status:         ActionPendingStatus,
	})
}

func (s *Service) ConfirmAction(ctx context.Context, actionID string) (ActionControlResponse, error) {
	return s.resolvePendingAction(ctx, actionID, ActionConfirmedStatus)
}

func (s *Service) CancelAction(ctx context.Context, actionID string) (ActionControlResponse, error) {
	return s.resolvePendingAction(ctx, actionID, ActionCanceledStatus)
}

func (s *Service) resolvePendingAction(ctx context.Context, actionID, nextStatus string) (ActionControlResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return ActionControlResponse{}, err
	}
	actionID = strings.TrimSpace(actionID)
	if actionID == "" {
		return ActionControlResponse{}, fmt.Errorf("action id is required")
	}
	if s.store == nil {
		return ActionControlResponse{}, fmt.Errorf("chat store is not configured")
	}
	parsedActionID, err := uuid.Parse(actionID)
	if err != nil {
		return ActionControlResponse{}, fmt.Errorf("action id is invalid")
	}

	action, err := s.store.GetChatPendingActionByIDAndUser(ctx, postgres.GetChatPendingActionByIDAndUserParams{
		ID:     uuidToPgtype(parsedActionID),
		UserID: uuidToPgtype(userID),
	})
	if err != nil {
		return ActionControlResponse{}, err
	}

	if action.Status == nextStatus {
		return ActionControlResponse{ActionID: actionID, Status: action.Status}, nil
	}
	if action.Status != ActionPendingStatus {
		return ActionControlResponse{ActionID: actionID, Status: action.Status}, nil
	}

	updated, err := s.store.UpdateChatPendingActionStatus(ctx, postgres.UpdateChatPendingActionStatusParams{
		ID:     uuidToPgtype(parsedActionID),
		UserID: uuidToPgtype(userID),
		Status: nextStatus,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			current, getErr := s.store.GetChatPendingActionByIDAndUser(ctx, postgres.GetChatPendingActionByIDAndUserParams{
				ID:     uuidToPgtype(parsedActionID),
				UserID: uuidToPgtype(userID),
			})
			if getErr != nil {
				return ActionControlResponse{}, getErr
			}
			return ActionControlResponse{ActionID: actionID, Status: current.Status}, nil
		}
		return ActionControlResponse{}, err
	}

	if nextStatus == ActionConfirmedStatus {
		if recordErr := s.recordConfirmedAction(ctx, userID, updated); recordErr != nil {
			return ActionControlResponse{ActionID: actionID, Status: updated.Status}, fmt.Errorf("confirm action durable write failed after confirmation: %w", recordErr)
		}
	}

	return ActionControlResponse{ActionID: actionID, Status: updated.Status}, nil
}

func (s *Service) recordConfirmedAction(ctx context.Context, userID uuid.UUID, action postgres.ChatPendingAction) error {
	recorder := s.discoverActionRecorder
	if recorder == nil {
		return nil
	}

	req, ok := chatActionToDiscoverRequest(action)
	if !ok {
		return nil
	}
	_, err := recorder.RecordAction(ctx, userID, req)
	return err
}

func chatActionToDiscoverRequest(action postgres.ChatPendingAction) (discover.ActionRequest, bool) {
	actionType, ok := chatActionKindToDiscoverActionType(action.Kind)
	if !ok {
		return discover.ActionRequest{}, false
	}

	req := discover.ActionRequest{
		ActionType:     actionType,
		UnifiedTitleID: pgUUIDString(action.TitleID),
		FeedID:         "chat",
		SectionID:      actionType,
	}

	if len(action.Payload) == 0 {
		return req, true
	}

	var payload struct {
		FeedID    string `json:"feed_id"`
		SectionID string `json:"section_id"`
	}
	if err := json.Unmarshal(action.Payload, &payload); err != nil {
		return req, true
	}
	if feedID := strings.TrimSpace(payload.FeedID); feedID != "" {
		req.FeedID = feedID
	}
	if sectionID := strings.TrimSpace(payload.SectionID); sectionID != "" {
		req.SectionID = sectionID
	}
	return req, true
}

func chatActionKindToDiscoverActionType(kind string) (string, bool) {
	switch strings.TrimSpace(kind) {
	case ActionWatchlistAddKind, discover.ActionAddToWatchlist:
		return discover.ActionAddToWatchlist, true
	case ActionWatchedMarkKind, discover.ActionMarkWatched:
		return discover.ActionMarkWatched, true
	default:
		return "", false
	}
}

func (s *Service) ensurePrimaryConversation(ctx context.Context, userID uuid.UUID) (postgres.Conversation, error) {
	if s.store == nil {
		return postgres.Conversation{}, fmt.Errorf("chat store is not configured")
	}

	conversation, err := s.store.GetPrimaryConversationByUser(ctx, uuidToPgtype(userID))
	if err == nil {
		return conversation, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return postgres.Conversation{}, err
	}

	return s.store.CreateConversation(ctx, postgres.CreateConversationParams{
		ID:     uuidToPgtype(uuid.New()),
		UserID: uuidToPgtype(userID),
	})
}

func authenticatedUserID(ctx context.Context) (uuid.UUID, error) {
	userID, ok := auth.GetUserID(ctx)
	if !ok {
		return uuid.Nil, fmt.Errorf("unauthorized")
	}
	return userID, nil
}

func normalizeSendMessageHandoff(handoff *SendMessageHandoff) (*SendMessageHandoff, error) {
	if handoff == nil {
		return nil, nil
	}

	normalized := &SendMessageHandoff{
		SourceSurface: strings.TrimSpace(handoff.SourceSurface),
		Prompt:        strings.TrimSpace(handoff.Prompt),
		TitleID:       strings.TrimSpace(handoff.TitleID),
		TitleName:     strings.TrimSpace(handoff.TitleName),
		MediaType:     strings.TrimSpace(handoff.MediaType),
		FeedID:        strings.TrimSpace(handoff.FeedID),
		SectionID:     strings.TrimSpace(handoff.SectionID),
		CardID:        strings.TrimSpace(handoff.CardID),
		Rationale:     strings.TrimSpace(handoff.Rationale),
		Context:       strings.TrimSpace(handoff.Context),
	}

	switch normalized.SourceSurface {
	case "", "discover", "title", "library":
	default:
		return nil, fmt.Errorf("handoff source_surface is invalid")
	}

	if *normalized == (SendMessageHandoff{}) {
		return nil, nil
	}
	return normalized, nil
}

func serializedHandoffContext(handoff *SendMessageHandoff) string {
	if handoff == nil {
		return ""
	}
	raw, err := json.Marshal(handoff)
	if err != nil {
		return ""
	}
	return string(raw)
}

func uuidToPgtype(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func pgUUIDString(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return uuid.UUID(id.Bytes).String()
}

type runRegistry struct {
	mu                   sync.Mutex
	runs                 map[string]*runRecord
	activeByConversation map[string]string
}

type runRecord struct {
	runID          string
	userID         uuid.UUID
	conversationID string
	message        string
	handoff        *SendMessageHandoff
	status         string
	cancel         context.CancelFunc
}

func newRunRegistry() *runRegistry {
	return &runRegistry{
		runs:                 make(map[string]*runRecord),
		activeByConversation: make(map[string]string),
	}
}

func (r *runRegistry) QueueRun(userID uuid.UUID, conversationID, runID, message string, handoff *SendMessageHandoff) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if prevRunID := r.activeByConversation[conversationID]; prevRunID != "" {
		if prev := r.runs[prevRunID]; prev != nil && prev.userID == userID && !prev.isTerminal() {
			prev.status = RunStoppedStatus
			if prev.cancel != nil {
				prev.cancel()
				prev.cancel = nil
			}
		}
	}

	r.runs[runID] = &runRecord{
		runID:          runID,
		userID:         userID,
		conversationID: conversationID,
		message:        message,
		handoff:        cloneSendMessageHandoff(handoff),
		status:         RunQueuedStatus,
	}
	r.activeByConversation[conversationID] = runID
}

func (r *runRegistry) GetRun(runID string) (runRecord, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	run, ok := r.runs[runID]
	if !ok {
		return runRecord{}, false
	}
	return *run, true
}

func (r *runRegistry) AttachCancel(runID string, cancel context.CancelFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if run := r.runs[runID]; run != nil {
		run.cancel = cancel
	}
}

func (r *runRegistry) IsStopped(runID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	run := r.runs[runID]
	return run != nil && run.status == RunStoppedStatus
}

func (r *runRegistry) SetStatus(runID, status string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if run := r.runs[runID]; run != nil {
		run.status = status
		if run.isTerminal() && r.activeByConversation[run.conversationID] == runID {
			delete(r.activeByConversation, run.conversationID)
		}
	}
}

func (r *runRegistry) AdvanceStatus(runID, status string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	run := r.runs[runID]
	if run == nil || run.isTerminal() {
		return false
	}
	run.status = status
	if run.isTerminal() && r.activeByConversation[run.conversationID] == runID {
		delete(r.activeByConversation, run.conversationID)
	}
	return true
}

func (r *runRegistry) MarkCompleted(runID string) {
	r.SetStatus(runID, RunCompletedStatus)
}

func (r *runRegistry) MarkStopped(runID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if run := r.runs[runID]; run != nil {
		run.status = RunStoppedStatus
		if run.cancel != nil {
			run.cancel()
			run.cancel = nil
		}
		if r.activeByConversation[run.conversationID] == runID {
			delete(r.activeByConversation, run.conversationID)
		}
	}
}

func (r *runRegistry) isTerminal(runID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	run := r.runs[runID]
	return run != nil && run.isTerminal()
}

func (r *runRecord) isTerminal() bool {
	return r.status == RunCompletedStatus || r.status == RunStoppedStatus
}

func cloneSendMessageHandoff(handoff *SendMessageHandoff) *SendMessageHandoff {
	if handoff == nil {
		return nil
	}
	clone := *handoff
	return &clone
}
