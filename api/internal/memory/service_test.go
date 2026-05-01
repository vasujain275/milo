package memory

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

type fakeStore struct {
	facts         map[uuid.UUID]postgres.MemoryFact
	proposals     map[uuid.UUID]postgres.MemoryProposal
	summaries     map[SummaryType]postgres.MemorySummary
	sessionStates map[uuid.UUID]postgres.ChatSessionState
	events        []postgres.MemoryEvent

	conversationEnsures []postgres.EnsureConversationParams
	callOrder           []string
	deletedEmbeddings   []uuid.UUID
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		facts:         map[uuid.UUID]postgres.MemoryFact{},
		proposals:     map[uuid.UUID]postgres.MemoryProposal{},
		summaries:     map[SummaryType]postgres.MemorySummary{},
		sessionStates: map[uuid.UUID]postgres.ChatSessionState{},
	}
}

func (f *fakeStore) CreateMemoryEvent(_ context.Context, arg postgres.CreateMemoryEventParams) (postgres.MemoryEvent, error) {
	event := postgres.MemoryEvent{UserID: arg.UserID, MemoryFactID: arg.MemoryFactID, MemorySummaryID: arg.MemorySummaryID, SessionStateID: arg.SessionStateID, EventType: arg.EventType, SourceType: arg.SourceType, SourceIds: append([]byte(nil), arg.SourceIds...), Actor: arg.Actor, Confidence: arg.Confidence, PayloadJson: append([]byte(nil), arg.PayloadJson...)}
	if !event.ID.Valid {
		event.ID = pgUUID(uuid.New())
	}
	if !event.CreatedAt.Valid {
		event.CreatedAt = pgNow(time.Now().UTC())
	}
	f.events = append(f.events, event)
	return event, nil
}

func (f *fakeStore) CreateMemoryProposal(_ context.Context, arg postgres.CreateMemoryProposalParams) (postgres.MemoryProposal, error) {
	proposal := postgres.MemoryProposal{UserID: arg.UserID, ProposedFactJson: append([]byte(nil), arg.ProposedFactJson...), ReasoningJson: append([]byte(nil), arg.ReasoningJson...), EvidenceMessageIds: append([]byte(nil), arg.EvidenceMessageIds...), Status: arg.Status}
	proposal.ID = pgUUID(uuid.New())
	proposal.CreatedAt = pgNow(time.Now().UTC())
	if arg.ExpiresAt.Valid {
		proposal.ExpiresAt = arg.ExpiresAt
	}
	if arg.ResolvedAt.Valid {
		proposal.ResolvedAt = arg.ResolvedAt
	}
	f.proposals[uuidFromPg(proposal.ID)] = proposal
	return proposal, nil
}

func (f *fakeStore) EnsureConversation(_ context.Context, arg postgres.EnsureConversationParams) error {
	f.conversationEnsures = append(f.conversationEnsures, arg)
	f.callOrder = append(f.callOrder, "ensure_conversation")
	return nil
}

func (f *fakeStore) DeleteMemoryEmbeddingsForFact(_ context.Context, arg postgres.DeleteMemoryEmbeddingsForFactParams) error {
	f.deletedEmbeddings = append(f.deletedEmbeddings, uuidFromPg(arg.MemoryFactID))
	return nil
}

func (f *fakeStore) DeleteMemoryEmbeddingsForSummary(_ context.Context, arg postgres.DeleteMemoryEmbeddingsForSummaryParams) error {
	f.deletedEmbeddings = append(f.deletedEmbeddings, uuidFromPg(arg.MemorySummaryID))
	return nil
}

func (f *fakeStore) DeleteChatSessionState(_ context.Context, arg postgres.DeleteChatSessionStateParams) (postgres.ChatSessionState, error) {
	id := uuidFromPg(arg.ConversationID)
	state, ok := f.sessionStates[id]
	if !ok {
		return postgres.ChatSessionState{}, pgx.ErrNoRows
	}
	delete(f.sessionStates, id)
	return state, nil
}

func (f *fakeStore) DeleteMemoryFact(_ context.Context, arg postgres.DeleteMemoryFactParams) (postgres.MemoryFact, error) {
	id := uuidFromPg(arg.ID)
	fact := f.facts[id]
	delete(f.facts, id)
	return fact, nil
}

func (f *fakeStore) GetChatSessionState(_ context.Context, arg postgres.GetChatSessionStateParams) (postgres.ChatSessionState, error) {
	state, ok := f.sessionStates[uuidFromPg(arg.ConversationID)]
	if !ok {
		return postgres.ChatSessionState{}, pgx.ErrNoRows
	}
	return state, nil
}

func (f *fakeStore) GetMemoryFact(_ context.Context, arg postgres.GetMemoryFactParams) (postgres.MemoryFact, error) {
	return f.facts[uuidFromPg(arg.ID)], nil
}

func (f *fakeStore) GetMemoryProposal(_ context.Context, arg postgres.GetMemoryProposalParams) (postgres.MemoryProposal, error) {
	return f.proposals[uuidFromPg(arg.ID)], nil
}

func (f *fakeStore) GetMemorySummary(_ context.Context, arg postgres.GetMemorySummaryParams) (postgres.MemorySummary, error) {
	for _, summary := range f.summaries {
		if uuidFromPg(summary.ID) == uuidFromPg(arg.ID) {
			return summary, nil
		}
	}
	return postgres.MemorySummary{}, nil
}

func (f *fakeStore) ListMemoryFactsForUser(_ context.Context, userID pgtype.UUID) ([]postgres.MemoryFact, error) {
	out := make([]postgres.MemoryFact, 0, len(f.facts))
	for _, fact := range f.facts {
		if fact.UserID == userID {
			out = append(out, fact)
		}
	}
	return out, nil
}

func (f *fakeStore) ListMemorySummaries(_ context.Context, userID pgtype.UUID) ([]postgres.MemorySummary, error) {
	out := make([]postgres.MemorySummary, 0, len(f.summaries))
	for _, summary := range f.summaries {
		if summary.UserID == userID {
			out = append(out, summary)
		}
	}
	return out, nil
}

func (f *fakeStore) SearchMemoryFactsByCategory(_ context.Context, arg postgres.SearchMemoryFactsByCategoryParams) ([]postgres.MemoryFact, error) {
	out := []postgres.MemoryFact{}
	for _, fact := range f.facts {
		if fact.UserID == arg.UserID && fact.Category == arg.Category {
			out = append(out, fact)
		}
	}
	return out, nil
}

func (f *fakeStore) UpsertChatSessionState(_ context.Context, arg postgres.UpsertChatSessionStateParams) (postgres.ChatSessionState, error) {
	f.callOrder = append(f.callOrder, "upsert_chat_session_state")
	state := postgres.ChatSessionState{
		UserID:                      arg.UserID,
		ConversationID:              arg.ConversationID,
		CurrentIntent:               arg.CurrentIntent,
		ActiveConstraintsJson:       append([]byte(nil), arg.ActiveConstraintsJson...),
		SourceHandoffJson:           append([]byte(nil), arg.SourceHandoffJson...),
		RecentTitleDecisionIds:      append([]byte(nil), arg.RecentTitleDecisionIds...),
		PendingConfirmActionsJson:   append([]byte(nil), arg.PendingConfirmActionsJson...),
		UnresolvedUserQuestionsJson: append([]byte(nil), arg.UnresolvedUserQuestionsJson...),
		CurrentMoodContextJson:      append([]byte(nil), arg.CurrentMoodContextJson...),
		ToolResultRefsJson:          append([]byte(nil), arg.ToolResultRefsJson...),
		CandidatePoolRefsJson:       append([]byte(nil), arg.CandidatePoolRefsJson...),
		LastResponseSummary:         arg.LastResponseSummary,
		RawTurnWindowJson:           append([]byte(nil), arg.RawTurnWindowJson...),
		CompactionMetadataJson:      append([]byte(nil), arg.CompactionMetadataJson...),
		PromptBudgetPct:             arg.PromptBudgetPct,
		LastCompactedAt:             arg.LastCompactedAt,
	}
	id := uuidFromPg(arg.ConversationID)
	existing, ok := f.sessionStates[id]
	if ok {
		state.ID = existing.ID
		state.CreatedAt = existing.CreatedAt
	} else {
		state.ID = pgUUID(uuid.New())
		state.CreatedAt = pgNow(time.Now().UTC())
	}
	state.UpdatedAt = pgNow(time.Now().UTC())
	f.sessionStates[id] = state
	return state, nil
}

func (f *fakeStore) UpdateMemoryFact(_ context.Context, arg postgres.UpdateMemoryFactParams) (postgres.MemoryFact, error) {
	id := uuidFromPg(arg.ID)
	fact := f.facts[id]
	fact.Category = arg.Category
	fact.TypedKey = arg.TypedKey
	fact.NormalizedValue = arg.NormalizedValue
	fact.Subject = arg.Subject
	fact.Predicate = arg.Predicate
	fact.Object = arg.Object
	fact.DetailsJson = append([]byte(nil), arg.DetailsJson...)
	fact.Sensitivity = arg.Sensitivity
	fact.SourceType = arg.SourceType
	fact.SourceIds = append([]byte(nil), arg.SourceIds...)
	fact.Confidence = arg.Confidence
	fact.Importance = arg.Importance
	fact.FirstObservedAt = arg.FirstObservedAt
	fact.LastReinforcedAt = arg.LastReinforcedAt
	fact.EvidenceQuote = arg.EvidenceQuote
	fact.UpdatedAt = pgNow(time.Now().UTC())
	f.facts[id] = fact
	return fact, nil
}

func (f *fakeStore) UpdateMemoryProposalStatus(_ context.Context, arg postgres.UpdateMemoryProposalStatusParams) (postgres.MemoryProposal, error) {
	proposal := f.proposals[uuidFromPg(arg.ID)]
	proposal.Status = arg.Status
	proposal.ResolvedAt = arg.ResolvedAt
	f.proposals[uuidFromPg(arg.ID)] = proposal
	return proposal, nil
}

func (f *fakeStore) UpsertMemoryFact(_ context.Context, arg postgres.UpsertMemoryFactParams) (postgres.MemoryFact, error) {
	for id, fact := range f.facts {
		if fact.UserID == arg.UserID && fact.Category == arg.Category && sameText(fact.TypedKey, arg.TypedKey) && sameText(fact.NormalizedValue, arg.NormalizedValue) {
			fact.Subject = arg.Subject
			fact.Predicate = arg.Predicate
			fact.Object = arg.Object
			fact.DetailsJson = append([]byte(nil), arg.DetailsJson...)
			fact.Sensitivity = arg.Sensitivity
			fact.SourceType = arg.SourceType
			fact.SourceIds = append([]byte(nil), arg.SourceIds...)
			fact.Confidence = arg.Confidence
			fact.Importance = arg.Importance
			fact.LastReinforcedAt = arg.LastReinforcedAt
			fact.EvidenceQuote = arg.EvidenceQuote
			f.facts[id] = fact
			return fact, nil
		}
	}
	fact := postgres.MemoryFact{ID: pgUUID(uuid.New()), UserID: arg.UserID, Category: arg.Category, TypedKey: arg.TypedKey, NormalizedValue: arg.NormalizedValue, Subject: arg.Subject, Predicate: arg.Predicate, Object: arg.Object, DetailsJson: append([]byte(nil), arg.DetailsJson...), Sensitivity: arg.Sensitivity, SourceType: arg.SourceType, SourceIds: append([]byte(nil), arg.SourceIds...), Confidence: arg.Confidence, Importance: arg.Importance, FirstObservedAt: arg.FirstObservedAt, LastReinforcedAt: arg.LastReinforcedAt, EvidenceQuote: arg.EvidenceQuote, CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	f.facts[uuidFromPg(fact.ID)] = fact
	return fact, nil
}

func (f *fakeStore) UpsertMemorySummary(_ context.Context, arg postgres.UpsertMemorySummaryParams) (postgres.MemorySummary, error) {
	var existing postgres.MemorySummary
	for _, summary := range f.summaries {
		if summary.UserID == arg.UserID && summary.SummaryType == arg.SummaryType {
			existing = summary
			break
		}
	}
	if !existing.ID.Valid {
		existing.ID = pgUUID(uuid.New())
		existing.UserID = arg.UserID
		existing.SummaryType = arg.SummaryType
		existing.CreatedAt = pgNow(time.Now().UTC())
	}
	existing.SummaryText = arg.SummaryText
	existing.FactIds = append([]byte(nil), arg.FactIds...)
	existing.Version = arg.Version
	existing.QualityScore = arg.QualityScore
	existing.GeneratedAt = arg.GeneratedAt
	existing.RefreshScheduledAt = arg.RefreshScheduledAt
	existing.RefreshedAt = arg.RefreshedAt
	existing.UpdatedAt = pgNow(time.Now().UTC())
	f.summaries[SummaryType(existing.SummaryType)] = existing
	return existing, nil
}

func (f *fakeStore) summariesByID(id uuid.UUID) postgres.MemorySummary {
	for _, summary := range f.summaries {
		if uuidFromPg(summary.ID) == id {
			return summary
		}
	}
	return postgres.MemorySummary{}
}

func sameText(a, b pgtype.Text) bool {
	if !a.Valid && !b.Valid {
		return true
	}
	if a.Valid != b.Valid {
		return false
	}
	return a.String == b.String
}

func uuidFromPg(v pgtype.UUID) uuid.UUID { return uuid.UUID(v.Bytes) }

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

func pgNow(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func TestRecordExplicitMemoryCreatesFactAndEvent(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, generator: TemplateSummaryGenerator{}, now: func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }}

	userID := uuid.New()
	input := FactInput{
		Category:    CategoryBroadPersonalContext,
		Sensitivity: SensitivityPrivate,
		SourceType:  SourceTypeExplicit,
		SourceIDs:   []string{"msg-1"},
		Confidence:  0.9,
		Importance:  0.8,
	}
	fact, err := svc.RecordExplicitMemory(context.Background(), userID, input)
	if err != nil {
		t.Fatalf("RecordExplicitMemory error: %v", err)
	}
	if fact.ID == uuid.Nil {
		t.Fatalf("expected fact id")
	}
	if got := string(store.facts[fact.ID].DetailsJson); got != "{}" {
		t.Fatalf("details_json = %q, want {}", got)
	}

	fact2, err := svc.RecordExplicitMemory(context.Background(), userID, input)
	if err != nil {
		t.Fatalf("RecordExplicitMemory repeat error: %v", err)
	}
	if fact2.ID == uuid.Nil || fact2.ID != fact.ID {
		t.Fatalf("repeat fact id = %s, want %s", fact2.ID, fact.ID)
	}
	if len(store.facts) != 1 {
		t.Fatalf("facts = %d, want 1", len(store.facts))
	}
	if len(store.events) != 2 {
		t.Fatalf("events = %d, want 2", len(store.events))
	}
	if store.events[0].EventType != EventTypeCreate || store.events[1].EventType != EventTypeReinforce {
		t.Fatalf("event types = %s, %s; want create, reinforce", store.events[0].EventType, store.events[1].EventType)
	}
}

func TestProposeInferredMemoryDoesNotCreateFact(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, generator: TemplateSummaryGenerator{}, now: time.Now}
	typedKey := "anime.genre"
	normalizedValue := "romance"
	proposal, err := svc.ProposeInferredMemory(context.Background(), uuid.New(), FactInput{
		Category:        CategoryAnimeTaste,
		TypedKey:        &typedKey,
		NormalizedValue: &normalizedValue,
		Sensitivity:     SensitivityNormal,
		SourceType:      SourceTypeInferred,
		SourceIDs:       []string{"message-1"},
		Confidence:      0.6,
		Importance:      0.5,
	})
	if err != nil {
		t.Fatalf("ProposeInferredMemory error: %v", err)
	}
	if proposal.ID == uuid.Nil {
		t.Fatalf("expected proposal id")
	}
	if len(store.facts) != 0 {
		t.Fatalf("facts = %d, want 0", len(store.facts))
	}
	if len(store.proposals) != 1 {
		t.Fatalf("proposals = %d, want 1", len(store.proposals))
	}
	if len(store.events) != 1 || store.events[0].EventType != EventTypePropose {
		t.Fatalf("proposal event not recorded")
	}
}

func TestConfirmProposalCreatesFactAndEvents(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, generator: TemplateSummaryGenerator{}, now: func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }}
	typedKey := "anime.genre"
	normalizedValue := "action"
	input := FactInput{Category: CategoryAnimeTaste, TypedKey: &typedKey, NormalizedValue: &normalizedValue, Sensitivity: SensitivityNormal, SourceType: SourceTypeInferred, SourceIDs: []string{"message-2"}, Confidence: 0.7, Importance: 0.4}
	proposal, err := svc.ProposeInferredMemory(context.Background(), uuid.New(), input)
	if err != nil {
		t.Fatalf("ProposeInferredMemory error: %v", err)
	}
	fact, err := svc.ConfirmProposal(context.Background(), proposal.UserID, proposal.ID)
	if err != nil {
		t.Fatalf("ConfirmProposal error: %v", err)
	}
	if fact.ID == uuid.Nil {
		t.Fatalf("expected fact id")
	}
	if len(store.events) != 3 {
		t.Fatalf("events = %d, want 3", len(store.events))
	}
	if store.events[1].EventType != EventTypeConfirm {
		t.Fatalf("confirm event missing")
	}
	if store.events[2].EventType != EventTypeCreate {
		t.Fatalf("create event missing")
	}
	if got := store.proposals[proposal.ID].Status; got != ProposalStatusConfirmed {
		t.Fatalf("proposal status = %s, want confirmed", got)
	}
}

func TestSensitiveInferredRejected(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, generator: TemplateSummaryGenerator{}, now: time.Now}
	typedKey := "anime.genre"
	normalizedValue := "thriller"
	_, err := svc.ProposeInferredMemory(context.Background(), uuid.New(), FactInput{Category: CategoryAnimeTaste, TypedKey: &typedKey, NormalizedValue: &normalizedValue, Sensitivity: SensitivitySensitive, SourceType: SourceTypeInferred, Confidence: 0.5, Importance: 0.5})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBroadContextRequiresEvidence(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, generator: TemplateSummaryGenerator{}, now: time.Now}
	_, err := svc.RecordExplicitMemory(context.Background(), uuid.New(), FactInput{Category: CategoryBroadPersonalContext, Sensitivity: SensitivityPrivate, SourceType: SourceTypeExplicit, Confidence: 0.4, Importance: 0.2})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDeleteMemoryFactRequiresConfirmationAndStripsPayload(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, generator: TemplateSummaryGenerator{}, now: func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }}
	fact := postgres.MemoryFact{ID: pgUUID(uuid.New()), UserID: pgUUID(uuid.New()), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("slice of life")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, EvidenceQuote: textPg(ptr("private quote")), Confidence: 0.9, Importance: 0.8, FirstObservedAt: pgNow(time.Now().UTC()), LastReinforcedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	store.facts[uuidFromPg(fact.ID)] = fact

	if err := svc.DeleteMemoryFact(context.Background(), uuidFromPg(fact.UserID), uuidFromPg(fact.ID), false); err == nil {
		t.Fatal("expected confirmation error")
	}
	if err := svc.DeleteMemoryFact(context.Background(), uuidFromPg(fact.UserID), uuidFromPg(fact.ID), true); err != nil {
		t.Fatalf("DeleteMemoryFact error: %v", err)
	}
	if len(store.deletedEmbeddings) != 1 {
		t.Fatalf("deleted embeddings = %d, want 1", len(store.deletedEmbeddings))
	}
	if len(store.events) != 1 {
		t.Fatalf("events = %d, want 1", len(store.events))
	}
	payload := string(store.events[0].PayloadJson)
	if strings.Contains(payload, "private quote") || strings.Contains(payload, "anime.genre") || strings.Contains(payload, "slice of life") || strings.Contains(payload, "fact\":") {
		t.Fatalf("delete payload retained deleted content: %s", payload)
	}
	if !strings.Contains(payload, "fact_id") || !strings.Contains(payload, "operation") {
		t.Fatalf("delete payload missing minimal fields: %s", payload)
	}
}

func TestDismissProposalMarksDismissedAndEmitsEvent(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, generator: TemplateSummaryGenerator{}, now: func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }}
	userID := uuid.New()
	typedKey := "anime.genre"
	normalizedValue := "mecha"
	proposal, err := svc.ProposeInferredMemory(context.Background(), userID, FactInput{Category: CategoryAnimeTaste, TypedKey: &typedKey, NormalizedValue: &normalizedValue, Sensitivity: SensitivityNormal, SourceType: SourceTypeInferred, SourceIDs: []string{"msg-9"}, Confidence: 0.6, Importance: 0.4})
	if err != nil {
		t.Fatalf("ProposeInferredMemory error: %v", err)
	}
	if err := svc.DismissProposal(context.Background(), userID, proposal.ID); err != nil {
		t.Fatalf("DismissProposal error: %v", err)
	}
	if got := store.proposals[proposal.ID].Status; got != ProposalStatusDismissed {
		t.Fatalf("proposal status = %s, want dismissed", got)
	}
	if len(store.events) != 2 || store.events[1].EventType != EventTypeUpdate {
		t.Fatalf("dismiss event missing: %#v", store.events)
	}
	if !strings.Contains(string(store.events[1].PayloadJson), "dismiss_proposal") {
		t.Fatalf("dismiss payload missing operation: %s", string(store.events[1].PayloadJson))
	}
}

func TestUpdateMemoryFactUpdatesFieldsAndEmitsEvent(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, generator: TemplateSummaryGenerator{}, now: func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }}
	userID := uuid.New()
	factID := uuid.New()
	oldKey := "anime.genre"
	oldValue := "action"
	store.facts[factID] = postgres.MemoryFact{ID: pgUUID(factID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(&oldKey), NormalizedValue: textPg(&oldValue), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.7, Importance: 0.4, FirstObservedAt: pgNow(time.Now().UTC()), LastReinforcedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	newValue := "thriller"
	confidence := float32(0.95)
	updated, err := svc.UpdateMemoryFact(context.Background(), userID, factID, FactUpdate{NormalizedValue: &newValue, Confidence: &confidence})
	if err != nil {
		t.Fatalf("UpdateMemoryFact error: %v", err)
	}
	if updated.NormalizedValue == nil || *updated.NormalizedValue != newValue {
		t.Fatalf("normalized value = %#v, want %q", updated.NormalizedValue, newValue)
	}
	if updated.Confidence != confidence {
		t.Fatalf("confidence = %v, want %v", updated.Confidence, confidence)
	}
	if len(store.events) != 1 || store.events[0].EventType != EventTypeUpdate {
		t.Fatalf("update event missing")
	}
}

func TestInvalidSourceTypeRules(t *testing.T) {
	store := newFakeStore()
	svc := &Service{store: store, generator: TemplateSummaryGenerator{}, now: time.Now}
	typedKey := "anime.genre"
	normalizedValue := "romance"
	if _, err := svc.RecordExplicitMemory(context.Background(), uuid.New(), FactInput{Category: CategoryAnimeTaste, TypedKey: &typedKey, NormalizedValue: &normalizedValue, Sensitivity: SensitivityNormal, SourceType: SourceTypeInferred, Confidence: 0.5, Importance: 0.5}); err == nil {
		t.Fatal("RecordExplicitMemory accepted inferred source")
	}
	if _, err := svc.ProposeInferredMemory(context.Background(), uuid.New(), FactInput{Category: CategoryAnimeTaste, TypedKey: &typedKey, NormalizedValue: &normalizedValue, Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.5, Importance: 0.5}); err == nil {
		t.Fatal("ProposeInferredMemory accepted non-inferred source")
	}
}

func TestRefreshMemorySummariesRejectsUnknownCitations(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	factID := uuid.New()
	store.facts[factID] = postgres.MemoryFact{ID: pgUUID(factID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("action")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.8, Importance: 0.7, FirstObservedAt: pgNow(time.Now().UTC()), LastReinforcedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	svc := &Service{store: store, generator: SummaryGeneratorFunc(func(_ context.Context, request SummaryGenerateRequest) (GeneratedSummary, error) {
		return GeneratedSummary{SummaryType: request.SummaryType, SummaryText: "bad cite", CitedFactIDs: []uuid.UUID{uuid.New()}, QualityScore: 0.9}, nil
	}), now: time.Now}
	if err := svc.RefreshMemorySummaries(context.Background(), userID, SummaryTypeAnimeTaste); err == nil {
		t.Fatal("expected unknown citation error")
	}
}

func TestRefreshMemorySummariesRejectsBlankText(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	factID := uuid.New()
	store.facts[factID] = postgres.MemoryFact{ID: pgUUID(factID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("action")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.8, Importance: 0.7, FirstObservedAt: pgNow(time.Now().UTC()), LastReinforcedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	svc := &Service{store: store, generator: SummaryGeneratorFunc(func(_ context.Context, request SummaryGenerateRequest) (GeneratedSummary, error) {
		return GeneratedSummary{SummaryType: request.SummaryType, SummaryText: "   ", CitedFactIDs: []uuid.UUID{factID}, QualityScore: 0.9}, nil
	}), now: time.Now}
	if err := svc.RefreshMemorySummaries(context.Background(), userID, SummaryTypeAnimeTaste); err == nil {
		t.Fatal("expected blank summary error")
	}
}

func TestRefreshMemorySummariesValidatesCitationsAndUpsertsSummary(t *testing.T) {
	store := newFakeStore()
	userID := uuid.New()
	factID := uuid.New()
	store.facts[factID] = postgres.MemoryFact{ID: pgUUID(factID), UserID: pgUUID(userID), Category: string(CategoryAnimeTaste), TypedKey: textPg(ptr("anime.genre")), NormalizedValue: textPg(ptr("action")), Sensitivity: SensitivityNormal, SourceType: SourceTypeExplicit, Confidence: 0.8, Importance: 0.7, FirstObservedAt: pgNow(time.Now().UTC()), LastReinforcedAt: pgNow(time.Now().UTC()), CreatedAt: pgNow(time.Now().UTC()), UpdatedAt: pgNow(time.Now().UTC())}
	svc := &Service{store: store, generator: SummaryGeneratorFunc(func(_ context.Context, request SummaryGenerateRequest) (GeneratedSummary, error) {
		return GeneratedSummary{SummaryType: request.SummaryType, SummaryText: "anime taste summary", CitedFactIDs: []uuid.UUID{factID}, QualityScore: 0.9}, nil
	}), now: func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }}

	if err := svc.RefreshMemorySummaries(context.Background(), userID, SummaryTypeAnimeTaste); err != nil {
		t.Fatalf("RefreshMemorySummaries error: %v", err)
	}
	summary, ok := store.summaries[SummaryTypeAnimeTaste]
	if !ok {
		t.Fatal("summary not upserted")
	}
	if summary.SummaryText != "anime taste summary" {
		t.Fatalf("summary text = %q", summary.SummaryText)
	}
	if len(store.events) != 1 || store.events[0].EventType != EventTypeSummarize {
		t.Fatalf("summarize event missing")
	}
}

type SummaryGeneratorFunc func(context.Context, SummaryGenerateRequest) (GeneratedSummary, error)

func (f SummaryGeneratorFunc) Generate(ctx context.Context, request SummaryGenerateRequest) (GeneratedSummary, error) {
	return f(ctx, request)
}

func ptr(v string) *string { return &v }
