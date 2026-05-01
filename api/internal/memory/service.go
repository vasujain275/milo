package memory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

var (
	errInvalidSourceType      = errors.New("invalid memory source type")
	errInvalidSensitivity     = errors.New("invalid memory sensitivity")
	errInvalidFactShape       = errors.New("invalid memory fact shape")
	errInvalidConfidence      = errors.New("invalid confidence value")
	errInvalidImportance      = errors.New("invalid importance value")
	errInvalidProposalStatus  = errors.New("invalid proposal status")
	errInvalidSummaryType     = errors.New("invalid summary type")
	errDeleteNotConfirmed     = errors.New("memory fact delete requires confirmed=true")
	errInvalidSummaryCitation = errors.New("generated summary cites unknown fact id")
)

type Store interface {
	CreateMemoryEvent(ctx context.Context, arg postgres.CreateMemoryEventParams) (postgres.MemoryEvent, error)
	CreateMemoryProposal(ctx context.Context, arg postgres.CreateMemoryProposalParams) (postgres.MemoryProposal, error)
	EnsureConversation(ctx context.Context, arg postgres.EnsureConversationParams) error
	DeleteMemoryEmbeddingsForFact(ctx context.Context, arg postgres.DeleteMemoryEmbeddingsForFactParams) error
	DeleteMemoryEmbeddingsForSummary(ctx context.Context, arg postgres.DeleteMemoryEmbeddingsForSummaryParams) error
	DeleteMemoryFact(ctx context.Context, arg postgres.DeleteMemoryFactParams) (postgres.MemoryFact, error)
	GetMemoryFact(ctx context.Context, arg postgres.GetMemoryFactParams) (postgres.MemoryFact, error)
	GetMemoryProposal(ctx context.Context, arg postgres.GetMemoryProposalParams) (postgres.MemoryProposal, error)
	GetMemorySummary(ctx context.Context, arg postgres.GetMemorySummaryParams) (postgres.MemorySummary, error)
	GetChatSessionState(ctx context.Context, arg postgres.GetChatSessionStateParams) (postgres.ChatSessionState, error)
	ListMemoryFactsForUser(ctx context.Context, userID pgtype.UUID) ([]postgres.MemoryFact, error)
	ListMemorySummaries(ctx context.Context, userID pgtype.UUID) ([]postgres.MemorySummary, error)
	SearchMemoryFactsByCategory(ctx context.Context, arg postgres.SearchMemoryFactsByCategoryParams) ([]postgres.MemoryFact, error)
	UpdateMemoryFact(ctx context.Context, arg postgres.UpdateMemoryFactParams) (postgres.MemoryFact, error)
	UpdateMemoryProposalStatus(ctx context.Context, arg postgres.UpdateMemoryProposalStatusParams) (postgres.MemoryProposal, error)
	UpsertChatSessionState(ctx context.Context, arg postgres.UpsertChatSessionStateParams) (postgres.ChatSessionState, error)
	DeleteChatSessionState(ctx context.Context, arg postgres.DeleteChatSessionStateParams) (postgres.ChatSessionState, error)
	UpsertMemoryFact(ctx context.Context, arg postgres.UpsertMemoryFactParams) (postgres.MemoryFact, error)
	UpsertMemorySummary(ctx context.Context, arg postgres.UpsertMemorySummaryParams) (postgres.MemorySummary, error)
}

type TxRunner interface {
	WithinTx(ctx context.Context, fn func(store Store) error) error
}

type SummaryGenerator interface {
	Generate(ctx context.Context, request SummaryGenerateRequest) (GeneratedSummary, error)
}

type Service struct {
	store           Store
	index           MemoryIndex
	tx              TxRunner
	generator       SummaryGenerator
	embedder        Embedder
	ranker          MemoryRanker
	embeddingConfig EmbeddingConfig
	now             func() time.Time
}

type pgxTxRunner struct {
	db      *pgxpool.Pool
	queries *postgres.Queries
}

func (r *pgxTxRunner) WithinTx(ctx context.Context, fn func(store Store) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := fn(&postgresStore{Queries: r.queries.WithTx(tx)}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func NewService(queries *postgres.Queries, db *pgxpool.Pool, generator SummaryGenerator) *Service {
	svc := &Service{generator: generator, now: func() time.Time { return time.Now().UTC() }}
	if queries != nil {
		svc.store = &postgresStore{Queries: queries}
		svc.index = &postgresMemoryIndex{Queries: queries}
	}
	if svc.generator == nil {
		svc.generator = TemplateSummaryGenerator{}
	}
	if svc.ranker == nil {
		svc.ranker = DefaultMemoryRanker{Now: func() time.Time { return svc.now() }}
	}
	if queries != nil && db != nil {
		svc.tx = &pgxTxRunner{db: db, queries: queries}
	}
	return svc
}

func (s *Service) RecordExplicitMemory(ctx context.Context, userID uuid.UUID, input FactInput) (Fact, error) {
	if err := validateFactInput(input, false); err != nil {
		return Fact{}, err
	}
	if !allowedExplicitSourceType(input.SourceType) {
		return Fact{}, errInvalidSourceType
	}
	if input.SourceType == SourceTypeInferred {
		return Fact{}, errInvalidSourceType
	}

	var out Fact
	err := s.withTx(ctx, func(store Store) error {
		facts, err := store.ListMemoryFactsForUser(ctx, uuidToPgtype(userID))
		if err != nil {
			return err
		}
		if existing := matchFact(facts, input); existing != nil {
			updated, err := store.UpdateMemoryFact(ctx, postgres.UpdateMemoryFactParams{
				ID:               existing.ID,
				UserID:           uuidToPgtype(userID),
				Category:         string(input.Category),
				TypedKey:         textPg(input.TypedKey),
				NormalizedValue:  textPg(input.NormalizedValue),
				Subject:          textPg(input.Subject),
				Predicate:        textPg(input.Predicate),
				Object:           textPg(input.Object),
				DetailsJson:      cloneRaw(input.Details),
				Sensitivity:      postgres.MemorySensitivity(input.Sensitivity),
				SourceType:       postgres.MemorySourceType(input.SourceType),
				SourceIds:        jsonBytes(input.SourceIDs),
				Confidence:       input.Confidence,
				Importance:       input.Importance,
				FirstObservedAt:  existing.FirstObservedAt,
				LastReinforcedAt: s.nowPg(),
				EvidenceQuote:    textPg(input.EvidenceQuote),
			})
			if err != nil {
				return err
			}
			out = toFact(updated)
			return s.emitFactEvent(ctx, store, out, EventTypeReinforce, input.SourceType, fromJSONStrings(existing.SourceIds), "user", eventPayload{
				Fact:      &out,
				Reason:    "explicit reinforcement",
				Operation: string(EventTypeReinforce),
			})
		}

		created, err := store.UpsertMemoryFact(ctx, postgres.UpsertMemoryFactParams{
			UserID:           uuidToPgtype(userID),
			Category:         string(input.Category),
			TypedKey:         textPg(input.TypedKey),
			NormalizedValue:  textPg(input.NormalizedValue),
			Subject:          textPg(input.Subject),
			Predicate:        textPg(input.Predicate),
			Object:           textPg(input.Object),
			DetailsJson:      normalizedDetailsJSON(input.Details),
			Sensitivity:      postgres.MemorySensitivity(input.Sensitivity),
			SourceType:       postgres.MemorySourceType(input.SourceType),
			SourceIds:        jsonBytes(input.SourceIDs),
			Confidence:       input.Confidence,
			Importance:       input.Importance,
			FirstObservedAt:  s.nowPg(),
			LastReinforcedAt: s.nowPg(),
			EvidenceQuote:    textPg(input.EvidenceQuote),
		})
		if err != nil {
			return err
		}
		out = toFact(created)
		return s.emitFactEvent(ctx, store, out, EventTypeCreate, input.SourceType, input.SourceIDs, "user", eventPayload{Fact: &out, Operation: string(EventTypeCreate)})
	})
	return out, err
}

func (s *Service) ProposeInferredMemory(ctx context.Context, userID uuid.UUID, input FactInput) (Proposal, error) {
	if err := validateFactInput(input, true); err != nil {
		return Proposal{}, err
	}
	if input.SourceType != SourceTypeInferred {
		return Proposal{}, errInvalidSourceType
	}
	if input.Sensitivity == SensitivitySensitive {
		return Proposal{}, fmt.Errorf("sensitive memory cannot be proposed as inferred")
	}

	var out Proposal
	err := s.withTx(ctx, func(store Store) error {
		proposal, err := store.CreateMemoryProposal(ctx, postgres.CreateMemoryProposalParams{
			UserID:             uuidToPgtype(userID),
			ProposedFactJson:   mustJSON(input),
			ReasoningJson:      nil,
			EvidenceMessageIds: jsonBytes(input.SourceIDs),
			Status:             postgres.MemoryProposalStatusPending,
			ExpiresAt:          pgtype.Timestamptz{},
			ResolvedAt:         pgtype.Timestamptz{},
		})
		if err != nil {
			return err
		}
		out = toProposal(proposal)
		out.Fact = input
		return s.emitProposalEvent(ctx, store, userID, out, EventTypePropose, "assistant", eventPayload{Proposal: &out, Operation: string(EventTypePropose)})
	})
	return out, err
}

func (s *Service) ConfirmProposal(ctx context.Context, userID uuid.UUID, proposalID uuid.UUID) (Fact, error) {
	var out Fact
	err := s.withTx(ctx, func(store Store) error {
		proposal, err := store.GetMemoryProposal(ctx, postgres.GetMemoryProposalParams{ID: uuidToPgtype(proposalID), UserID: uuidToPgtype(userID)})
		if err != nil {
			return err
		}
		if proposal.Status != postgres.MemoryProposalStatusPending {
			return fmt.Errorf("proposal is not pending: %s", proposal.Status)
		}
		factInput, err := proposalFactInput(proposal)
		if err != nil {
			return err
		}
		if err := validateFactInput(factInput, true); err != nil {
			return err
		}
		if factInput.SourceType != SourceTypeInferred {
			return errInvalidSourceType
		}
		if factInput.Sensitivity == SensitivitySensitive {
			return fmt.Errorf("sensitive memory cannot be confirmed from an inferred proposal")
		}
		created, err := store.UpsertMemoryFact(ctx, postgres.UpsertMemoryFactParams{
			UserID:           uuidToPgtype(userID),
			Category:         string(factInput.Category),
			TypedKey:         textPg(factInput.TypedKey),
			NormalizedValue:  textPg(factInput.NormalizedValue),
			Subject:          textPg(factInput.Subject),
			Predicate:        textPg(factInput.Predicate),
			Object:           textPg(factInput.Object),
			DetailsJson:      normalizedDetailsJSON(factInput.Details),
			Sensitivity:      postgres.MemorySensitivity(factInput.Sensitivity),
			SourceType:       postgres.MemorySourceType(factInput.SourceType),
			SourceIds:        jsonBytes(factInput.SourceIDs),
			Confidence:       factInput.Confidence,
			Importance:       factInput.Importance,
			FirstObservedAt:  s.nowPg(),
			LastReinforcedAt: s.nowPg(),
			EvidenceQuote:    textPg(factInput.EvidenceQuote),
		})
		if err != nil {
			return err
		}
		out = toFact(created)
		if _, err := store.UpdateMemoryProposalStatus(ctx, postgres.UpdateMemoryProposalStatusParams{
			ID:         uuidToPgtype(proposalID),
			UserID:     uuidToPgtype(userID),
			Status:     postgres.MemoryProposalStatusConfirmed,
			ResolvedAt: s.nowPg(),
		}); err != nil {
			return err
		}
		if err := s.emitProposalEvent(ctx, store, userID, toProposal(proposal), EventTypeConfirm, "user", eventPayload{ProposalID: proposalID, Fact: &out, Operation: string(EventTypeConfirm)}); err != nil {
			return err
		}
		return s.emitFactEvent(ctx, store, out, EventTypeCreate, SourceTypeInferred, factInput.SourceIDs, "user", eventPayload{Fact: &out, ProposalID: proposalID, Operation: string(EventTypeCreate)})
	})
	return out, err
}

func (s *Service) DismissProposal(ctx context.Context, userID uuid.UUID, proposalID uuid.UUID) error {
	return s.withTx(ctx, func(store Store) error {
		proposal, err := store.GetMemoryProposal(ctx, postgres.GetMemoryProposalParams{ID: uuidToPgtype(proposalID), UserID: uuidToPgtype(userID)})
		if err != nil {
			return err
		}
		if proposal.Status != postgres.MemoryProposalStatusPending {
			return fmt.Errorf("proposal is not pending: %s", proposal.Status)
		}
		if _, err := store.UpdateMemoryProposalStatus(ctx, postgres.UpdateMemoryProposalStatusParams{
			ID:         uuidToPgtype(proposalID),
			UserID:     uuidToPgtype(userID),
			Status:     postgres.MemoryProposalStatusDismissed,
			ResolvedAt: s.nowPg(),
		}); err != nil {
			return err
		}
		return s.emitProposalEvent(ctx, store, userID, toProposal(proposal), EventTypeUpdate, "user", eventPayload{ProposalID: proposalID, Operation: "dismiss_proposal"})
	})
}

func (s *Service) UpdateMemoryFact(ctx context.Context, userID uuid.UUID, factID uuid.UUID, input FactUpdate) (Fact, error) {
	var out Fact
	err := s.withTx(ctx, func(store Store) error {
		existing, err := store.GetMemoryFact(ctx, postgres.GetMemoryFactParams{ID: uuidToPgtype(factID), UserID: uuidToPgtype(userID)})
		if err != nil {
			return err
		}
		merged, err := mergeFact(existing, input)
		if err != nil {
			return err
		}
		if err := validateFactInput(merged, false); err != nil {
			return err
		}
		updated, err := store.UpdateMemoryFact(ctx, postgres.UpdateMemoryFactParams{
			ID:               uuidToPgtype(factID),
			UserID:           uuidToPgtype(userID),
			Category:         string(merged.Category),
			TypedKey:         textPg(merged.TypedKey),
			NormalizedValue:  textPg(merged.NormalizedValue),
			Subject:          textPg(merged.Subject),
			Predicate:        textPg(merged.Predicate),
			Object:           textPg(merged.Object),
			DetailsJson:      cloneRaw(merged.Details),
			Sensitivity:      postgres.MemorySensitivity(merged.Sensitivity),
			SourceType:       postgres.MemorySourceType(merged.SourceType),
			SourceIds:        jsonBytes(merged.SourceIDs),
			Confidence:       merged.Confidence,
			Importance:       merged.Importance,
			FirstObservedAt:  existing.FirstObservedAt,
			LastReinforcedAt: s.nowPg(),
			EvidenceQuote:    textPg(merged.EvidenceQuote),
		})
		if err != nil {
			return err
		}
		out = toFact(updated)
		return s.emitFactEvent(ctx, store, out, EventTypeUpdate, merged.SourceType, merged.SourceIDs, "user", eventPayload{Fact: &out, Operation: string(EventTypeUpdate)})
	})
	return out, err
}

func (s *Service) DeleteMemoryFact(ctx context.Context, userID uuid.UUID, factID uuid.UUID, confirmed bool) error {
	if !confirmed {
		return errDeleteNotConfirmed
	}
	return s.withTx(ctx, func(store Store) error {
		fact, err := store.GetMemoryFact(ctx, postgres.GetMemoryFactParams{ID: uuidToPgtype(factID), UserID: uuidToPgtype(userID)})
		if err != nil {
			return err
		}
		if err := store.DeleteMemoryEmbeddingsForFact(ctx, postgres.DeleteMemoryEmbeddingsForFactParams{UserID: uuidToPgtype(userID), MemoryFactID: uuidToPgtype(factID)}); err != nil {
			return err
		}
		if _, err := store.DeleteMemoryFact(ctx, postgres.DeleteMemoryFactParams{ID: uuidToPgtype(factID), UserID: uuidToPgtype(userID)}); err != nil {
			return err
		}
		payload := eventPayload{FactID: factID, Operation: string(EventTypeDelete)}
		return s.emitFactEvent(ctx, store, toFact(fact), EventTypeDelete, fact.SourceType, nil, "user", payload)
	})
}

func (s *Service) GetMemoryFact(ctx context.Context, userID uuid.UUID, factID uuid.UUID) (Fact, error) {
	fact, err := s.store.GetMemoryFact(ctx, postgres.GetMemoryFactParams{ID: uuidToPgtype(factID), UserID: uuidToPgtype(userID)})
	if err != nil {
		return Fact{}, err
	}
	return toFact(fact), nil
}

func (s *Service) ListMemoryFacts(ctx context.Context, userID uuid.UUID, filter FactListFilter) ([]Fact, error) {
	facts, err := s.store.ListMemoryFactsForUser(ctx, uuidToPgtype(userID))
	if err != nil {
		return nil, err
	}
	resp := make([]Fact, 0, len(facts))
	for _, fact := range facts {
		f := toFact(fact)
		if !matchesFactFilter(f, filter) {
			continue
		}
		resp = append(resp, f)
	}
	sortFacts(resp)
	return sliceWindow(resp, filter.Offset, filter.Limit), nil
}

func (s *Service) SearchMemoryFactsByCategory(ctx context.Context, userID uuid.UUID, category Category) ([]Fact, error) {
	facts, err := s.store.SearchMemoryFactsByCategory(ctx, postgres.SearchMemoryFactsByCategoryParams{UserID: uuidToPgtype(userID), Category: string(category)})
	if err != nil {
		return nil, err
	}
	resp := make([]Fact, 0, len(facts))
	for _, fact := range facts {
		resp = append(resp, toFact(fact))
	}
	sortFacts(resp)
	return resp, nil
}

func (s *Service) RefreshMemorySummaries(ctx context.Context, userID uuid.UUID, types ...SummaryType) error {
	requested := types
	if len(requested) == 0 {
		requested = []SummaryType{SummaryTypeGlobalTaste, SummaryTypeAnimeTaste, SummaryTypeWesternTaste, SummaryTypeAvoidances, SummaryTypeCurrentContext}
	}
	facts, err := s.store.ListMemoryFactsForUser(ctx, uuidToPgtype(userID))
	if err != nil {
		return err
	}
	existingSummaries, err := s.store.ListMemorySummaries(ctx, uuidToPgtype(userID))
	if err != nil {
		return err
	}
	existingByType := map[SummaryType]postgres.MemorySummary{}
	for _, summary := range existingSummaries {
		existingByType[SummaryType(summary.SummaryType)] = summary
	}
	for _, summaryType := range requested {
		if !supportedSummaryType(summaryType) {
			return errInvalidSummaryType
		}
		selected := selectFactsForSummaryType(facts, summaryType)
		factsForGen := make([]Fact, 0, len(selected))
		selectedSet := map[uuid.UUID]struct{}{}
		for _, fact := range selected {
			converted := toFact(fact)
			factsForGen = append(factsForGen, converted)
			selectedSet[converted.ID] = struct{}{}
		}
		generated, err := s.generator.Generate(ctx, SummaryGenerateRequest{UserID: userID, SummaryType: summaryType, Facts: factsForGen})
		if err != nil {
			return err
		}
		if err := validateSummaryOutput(selectedSet, generated); err != nil {
			return err
		}
		version := int32(1)
		if existing, ok := existingByType[summaryType]; ok {
			version = existing.Version + 1
		}
		now := s.nowPg()
		upserted, err := s.store.UpsertMemorySummary(ctx, postgres.UpsertMemorySummaryParams{
			UserID:             uuidToPgtype(userID),
			SummaryType:        postgres.MemorySummaryType(summaryType),
			SummaryText:        generated.SummaryText,
			FactIds:            jsonBytesUUID(generated.CitedFactIDs),
			Version:            version,
			QualityScore:       generated.QualityScore,
			GeneratedAt:        now,
			RefreshScheduledAt: nullTime(nil),
			RefreshedAt:        now,
		})
		if err != nil {
			return err
		}
		if err := s.emitSummaryEvent(ctx, s.store, userID, toSummary(upserted), selected, EventTypeSummarize, "system", eventPayload{Summary: ptrSummary(toSummary(upserted)), Operation: string(EventTypeSummarize)}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) withTx(ctx context.Context, fn func(store Store) error) error {
	if s.tx != nil {
		return s.tx.WithinTx(ctx, fn)
	}
	if s.store == nil {
		return fmt.Errorf("memory store is not configured")
	}
	return fn(s.store)
}

type eventPayload struct {
	Fact       *Fact     `json:"fact,omitempty"`
	Summary    *Summary  `json:"summary,omitempty"`
	Proposal   *Proposal `json:"proposal,omitempty"`
	FactID     uuid.UUID `json:"fact_id,omitempty"`
	ProposalID uuid.UUID `json:"proposal_id,omitempty"`
	Operation  string    `json:"operation,omitempty"`
	Reason     string    `json:"reason,omitempty"`
}

func ptrSummary(summary Summary) *Summary { return &summary }

func (s *Service) emitFactEvent(ctx context.Context, store Store, fact Fact, eventType EventType, sourceType SourceType, sourceIDs []string, actor string, payload eventPayload) error {
	_, err := store.CreateMemoryEvent(ctx, postgres.CreateMemoryEventParams{
		UserID:          uuidToPgtype(fact.UserID),
		MemoryFactID:    uuidToPgtype(fact.ID),
		MemorySummaryID: nullUUID(),
		SessionStateID:  nullUUID(),
		EventType:       postgres.MemoryEventType(eventType),
		SourceType:      postgres.MemorySourceType(sourceType),
		SourceIds:       jsonBytes(sourceIDs),
		Actor:           actor,
		Confidence:      floatPg(fact.Confidence),
		PayloadJson:     mustJSON(payload),
	})
	return err
}

func (s *Service) emitProposalEvent(ctx context.Context, store Store, userID uuid.UUID, proposal Proposal, eventType EventType, actor string, payload eventPayload) error {
	_, err := store.CreateMemoryEvent(ctx, postgres.CreateMemoryEventParams{
		UserID:          uuidToPgtype(userID),
		MemoryFactID:    nullUUID(),
		MemorySummaryID: nullUUID(),
		SessionStateID:  nullUUID(),
		EventType:       postgres.MemoryEventType(eventType),
		SourceType:      postgres.MemorySourceType(proposal.Fact.SourceType),
		SourceIds:       jsonBytes(proposal.Fact.SourceIDs),
		Actor:           actor,
		Confidence:      floatPg(proposal.Fact.Confidence),
		PayloadJson:     mustJSON(payload),
	})
	return err
}

func (s *Service) emitSummaryEvent(ctx context.Context, store Store, userID uuid.UUID, summary Summary, facts []postgres.MemoryFact, eventType EventType, actor string, payload eventPayload) error {
	factIDs := make([]string, 0, len(facts))
	for _, fact := range facts {
		factIDs = append(factIDs, uuid.UUID(fact.ID.Bytes).String())
	}
	_, err := store.CreateMemoryEvent(ctx, postgres.CreateMemoryEventParams{
		UserID:          uuidToPgtype(userID),
		MemoryFactID:    nullUUID(),
		MemorySummaryID: uuidToPgtype(summary.ID),
		SessionStateID:  nullUUID(),
		EventType:       postgres.MemoryEventType(eventType),
		SourceType:      SourceTypeSystem,
		SourceIds:       jsonBytes(factIDs),
		Actor:           actor,
		Confidence:      floatPg(summary.QualityScore),
		PayloadJson:     mustJSON(payload),
	})
	return err
}

func validateFactInput(input FactInput, inferred bool) error {
	if input.Sensitivity != SensitivityNormal && input.Sensitivity != SensitivityPrivate && input.Sensitivity != SensitivitySensitive {
		return errInvalidSensitivity
	}
	if input.SourceType != SourceTypeExplicit && input.SourceType != SourceTypeCorrection && input.SourceType != SourceTypeInferred && input.SourceType != SourceTypeImport && input.SourceType != SourceTypeSystem {
		return errInvalidSourceType
	}
	if inferred && input.SourceType != SourceTypeInferred {
		return errInvalidSourceType
	}
	if !inferred && input.SourceType == SourceTypeInferred {
		return errInvalidSourceType
	}
	if err := validateUnitInterval(input.Confidence, errInvalidConfidence); err != nil {
		return err
	}
	if err := validateUnitInterval(input.Importance, errInvalidImportance); err != nil {
		return err
	}
	if err := validateTypedOrBroad(input); err != nil {
		return err
	}
	if input.Category == CategoryBroadPersonalContext && len(input.SourceIDs) == 0 && (input.EvidenceQuote == nil || strings.TrimSpace(*input.EvidenceQuote) == "") {
		return fmt.Errorf("broad personal context requires evidence_quote or source_ids")
	}
	if inferred && input.Sensitivity == SensitivitySensitive {
		return fmt.Errorf("sensitive memory cannot be inferred")
	}
	return nil
}

func validateTypedOrBroad(input FactInput) error {
	hasTypedKey := input.TypedKey != nil && strings.TrimSpace(*input.TypedKey) != ""
	hasNormalizedValue := input.NormalizedValue != nil && strings.TrimSpace(*input.NormalizedValue) != ""
	if hasTypedKey != hasNormalizedValue {
		return errInvalidFactShape
	}
	if hasTypedKey && strings.TrimSpace(*input.TypedKey) == "" {
		return errInvalidFactShape
	}
	if hasNormalizedValue && strings.TrimSpace(*input.NormalizedValue) == "" {
		return errInvalidFactShape
	}
	return nil
}

func validateUnitInterval(value float32, base error) error {
	if value < 0 || value > 1 {
		return fmt.Errorf("%w: %.4f", base, value)
	}
	return nil
}

func allowedExplicitSourceType(sourceType SourceType) bool {
	switch sourceType {
	case SourceTypeExplicit, SourceTypeCorrection, SourceTypeImport, SourceTypeSystem:
		return true
	default:
		return false
	}
}

func matchFact(facts []postgres.MemoryFact, input FactInput) *postgres.MemoryFact {
	for i := range facts {
		if factsMatch(facts[i], input) {
			return &facts[i]
		}
	}
	return nil
}

func factsMatch(fact postgres.MemoryFact, input FactInput) bool {
	if Category(fact.Category) != input.Category {
		return false
	}
	if textValue(fact.TypedKey) != textValueFromPtr(input.TypedKey) || textValue(fact.NormalizedValue) != textValueFromPtr(input.NormalizedValue) {
		return false
	}
	if textValue(fact.TypedKey) != "" || textValue(fact.NormalizedValue) != "" {
		return true
	}
	return textValue(fact.Subject) == textValueFromPtr(input.Subject) && textValue(fact.Predicate) == textValueFromPtr(input.Predicate) && textValue(fact.Object) == textValueFromPtr(input.Object) && string(normalizedDetailsJSON(fact.DetailsJson)) == string(normalizedDetailsJSON(input.Details))
}

func mergeFact(existing postgres.MemoryFact, input FactUpdate) (FactInput, error) {
	merged := FactInput{
		Category:        Category(existing.Category),
		TypedKey:        fromPgText(existing.TypedKey),
		NormalizedValue: fromPgText(existing.NormalizedValue),
		Subject:         fromPgText(existing.Subject),
		Predicate:       fromPgText(existing.Predicate),
		Object:          fromPgText(existing.Object),
		Details:         cloneRaw(existing.DetailsJson),
		Sensitivity:     Sensitivity(existing.Sensitivity),
		SourceType:      SourceType(existing.SourceType),
		SourceIDs:       fromJSONStrings(existing.SourceIds),
		Confidence:      existing.Confidence,
		Importance:      existing.Importance,
		EvidenceQuote:   fromPgText(existing.EvidenceQuote),
	}
	if input.Category != nil {
		merged.Category = *input.Category
	}
	if input.TypedKey != nil {
		merged.TypedKey = input.TypedKey
	}
	if input.NormalizedValue != nil {
		merged.NormalizedValue = input.NormalizedValue
	}
	if input.Subject != nil {
		merged.Subject = input.Subject
	}
	if input.Predicate != nil {
		merged.Predicate = input.Predicate
	}
	if input.Object != nil {
		merged.Object = input.Object
	}
	if input.Details != nil {
		merged.Details = cloneRaw(*input.Details)
	}
	if input.Sensitivity != nil {
		merged.Sensitivity = *input.Sensitivity
	}
	if input.SourceType != nil {
		merged.SourceType = *input.SourceType
	}
	if input.SourceIDs != nil {
		merged.SourceIDs = append([]string(nil), (*input.SourceIDs)...)
	}
	if input.Confidence != nil {
		merged.Confidence = *input.Confidence
	}
	if input.Importance != nil {
		merged.Importance = *input.Importance
	}
	if input.EvidenceQuote != nil {
		merged.EvidenceQuote = input.EvidenceQuote
	}
	return merged, nil
}

func proposalFactInput(proposal postgres.MemoryProposal) (FactInput, error) {
	var input FactInput
	if err := json.Unmarshal(proposal.ProposedFactJson, &input); err != nil {
		return FactInput{}, err
	}
	return input, nil
}

func toFact(row postgres.MemoryFact) Fact {
	return Fact{
		ID:               uuid.UUID(row.ID.Bytes),
		UserID:           uuid.UUID(row.UserID.Bytes),
		Category:         Category(row.Category),
		TypedKey:         fromPgText(row.TypedKey),
		NormalizedValue:  fromPgText(row.NormalizedValue),
		Subject:          fromPgText(row.Subject),
		Predicate:        fromPgText(row.Predicate),
		Object:           fromPgText(row.Object),
		Details:          cloneRaw(row.DetailsJson),
		Sensitivity:      Sensitivity(row.Sensitivity),
		SourceType:       SourceType(row.SourceType),
		SourceIDs:        fromJSONStrings(row.SourceIds),
		Confidence:       row.Confidence,
		Importance:       row.Importance,
		EvidenceQuote:    fromPgText(row.EvidenceQuote),
		FirstObservedAt:  pgTime(row.FirstObservedAt),
		LastReinforcedAt: pgTime(row.LastReinforcedAt),
		CreatedAt:        pgTime(row.CreatedAt),
		UpdatedAt:        pgTime(row.UpdatedAt),
	}
}

func toProposal(row postgres.MemoryProposal) Proposal {
	input := FactInput{}
	_ = json.Unmarshal(row.ProposedFactJson, &input)
	return Proposal{
		ID:                 uuid.UUID(row.ID.Bytes),
		UserID:             uuid.UUID(row.UserID.Bytes),
		Fact:               input,
		Reasoning:          cloneRaw(row.ReasoningJson),
		EvidenceMessageIDs: fromJSONStrings(row.EvidenceMessageIds),
		Status:             ProposalStatus(row.Status),
		CreatedAt:          pgTime(row.CreatedAt),
		ExpiresAt:          pgTimePtr(row.ExpiresAt),
		ResolvedAt:         pgTimePtr(row.ResolvedAt),
	}
}

func toSummary(row postgres.MemorySummary) Summary {
	return Summary{
		ID:                 uuid.UUID(row.ID.Bytes),
		UserID:             uuid.UUID(row.UserID.Bytes),
		SummaryType:        SummaryType(row.SummaryType),
		SummaryText:        row.SummaryText,
		FactIDs:            fromJSONUUIDs(row.FactIds),
		Version:            row.Version,
		QualityScore:       row.QualityScore,
		GeneratedAt:        pgTime(row.GeneratedAt),
		RefreshScheduledAt: pgTimePtr(row.RefreshScheduledAt),
		RefreshedAt:        pgTimePtr(row.RefreshedAt),
		CreatedAt:          pgTime(row.CreatedAt),
		UpdatedAt:          pgTime(row.UpdatedAt),
	}
}

func validateSummaryOutput(allowed map[uuid.UUID]struct{}, generated GeneratedSummary) error {
	if strings.TrimSpace(generated.SummaryText) == "" {
		return fmt.Errorf("generated summary text is empty")
	}
	for _, cited := range generated.CitedFactIDs {
		if _, ok := allowed[cited]; !ok {
			return errInvalidSummaryCitation
		}
	}
	return nil
}

func selectFactsForSummaryType(facts []postgres.MemoryFact, summaryType SummaryType) []postgres.MemoryFact {
	wanted := summaryCategories(summaryType)
	if len(wanted) == 0 {
		return nil
	}
	allowed := map[string]struct{}{}
	for _, cat := range wanted {
		allowed[string(cat)] = struct{}{}
	}
	selected := make([]postgres.MemoryFact, 0, len(facts))
	for _, fact := range facts {
		if _, ok := allowed[fact.Category]; ok {
			selected = append(selected, fact)
		}
	}
	return selected
}

func summaryCategories(summaryType SummaryType) []Category {
	switch summaryType {
	case SummaryTypeGlobalTaste:
		return []Category{CategoryAnimeTaste, CategoryWesternTaste, CategoryAvoidances, CategoryRecommendationBehavior, CategoryEntertainmentTaste}
	case SummaryTypeAnimeTaste:
		return []Category{CategoryAnimeTaste}
	case SummaryTypeWesternTaste:
		return []Category{CategoryWesternTaste}
	case SummaryTypeAvoidances:
		return []Category{CategoryAvoidances}
	case SummaryTypeCurrentContext:
		return []Category{CategoryCurrentContext, CategoryBroadPersonalContext}
	default:
		return nil
	}
}

func supportedSummaryType(summaryType SummaryType) bool {
	return summaryType == SummaryTypeGlobalTaste || summaryType == SummaryTypeAnimeTaste || summaryType == SummaryTypeWesternTaste || summaryType == SummaryTypeAvoidances || summaryType == SummaryTypeCurrentContext
}

func sortFacts(facts []Fact) {
	sort.SliceStable(facts, func(i, j int) bool {
		if !facts[i].LastReinforcedAt.Equal(facts[j].LastReinforcedAt) {
			return facts[i].LastReinforcedAt.After(facts[j].LastReinforcedAt)
		}
		if !facts[i].CreatedAt.Equal(facts[j].CreatedAt) {
			return facts[i].CreatedAt.After(facts[j].CreatedAt)
		}
		return facts[i].ID.String() < facts[j].ID.String()
	})
}

func matchesFactFilter(fact Fact, filter FactListFilter) bool {
	if len(filter.Categories) > 0 {
		match := false
		for _, category := range filter.Categories {
			if fact.Category == category {
				match = true
				break
			}
		}
		if !match {
			return false
		}
	}
	if filter.Sensitivity != nil && fact.Sensitivity != *filter.Sensitivity {
		return false
	}
	if filter.SourceType != nil && fact.SourceType != *filter.SourceType {
		return false
	}
	return true
}

func sliceWindow[T any](items []T, offset, limit int) []T {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(items) {
		return nil
	}
	items = items[offset:]
	if limit > 0 && limit < len(items) {
		items = items[:limit]
	}
	return append([]T(nil), items...)
}

func jsonBytes(v any) []byte {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return b
}

func jsonBytesUUID(ids []uuid.UUID) []byte {
	if len(ids) == 0 {
		return nil
	}
	asStrings := make([]string, 0, len(ids))
	for _, id := range ids {
		asStrings = append(asStrings, id.String())
	}
	return jsonBytes(asStrings)
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

func fromJSONStrings(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func fromJSONUUIDs(raw []byte) []uuid.UUID {
	if len(raw) == 0 {
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	res := make([]uuid.UUID, 0, len(out))
	for _, s := range out {
		if id, err := uuid.Parse(s); err == nil {
			res = append(res, id)
		}
	}
	return res
}

func cloneRaw(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	return append(json.RawMessage(nil), raw...)
}

func normalizedDetailsJSON(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}
	return cloneRaw(raw)
}

func fromPgText(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	value := v.String
	return &value
}

func textPg(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

func textValue(v pgtype.Text) string {
	if !v.Valid {
		return ""
	}
	return v.String
}

func textValueFromPtr(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

func pgTime(v pgtype.Timestamptz) time.Time {
	if !v.Valid {
		return time.Time{}
	}
	return v.Time.UTC()
}

func pgTimePtr(v pgtype.Timestamptz) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time.UTC()
	return &t
}

func nullTime(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func nullUUID() pgtype.UUID { return pgtype.UUID{} }

func floatPg(v float32) pgtype.Float4 { return pgtype.Float4{Float32: v, Valid: true} }

func (s *Service) nowPg() pgtype.Timestamptz { return nullTime(ptrTime(s.now())) }

func ptrTime(t time.Time) *time.Time { return &t }

func inputProposalExpiry(t *time.Time) *time.Time { return t }

func matchOrNil(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

func proposalFromInput(input FactInput, reason json.RawMessage, evidence []string, status ProposalStatus, createdAt time.Time) Proposal {
	return Proposal{Fact: input, Reasoning: reason, EvidenceMessageIDs: append([]string(nil), evidence...), Status: status, CreatedAt: createdAt}
}

func init() {
	_ = validateFactInput
}

func (s *Service) emitFactEventWithPayload(ctx context.Context, store Store, fact Fact, eventType EventType, sourceType SourceType, sourceIDs []string, actor string, payload eventPayload) error {
	return s.emitFactEvent(ctx, store, fact, eventType, sourceType, sourceIDs, actor, payload)
}

func (s *Service) emitProposalEventWithPayload(ctx context.Context, store Store, userID uuid.UUID, proposal Proposal, eventType EventType, actor string, payload eventPayload) error {
	return s.emitProposalEvent(ctx, store, userID, proposal, eventType, actor, payload)
}

func (s *Service) emitSummaryEventWithPayload(ctx context.Context, store Store, userID uuid.UUID, summary Summary, facts []postgres.MemoryFact, eventType EventType, actor string, payload eventPayload) error {
	return s.emitSummaryEvent(ctx, store, userID, summary, facts, eventType, actor, payload)
}

func (s *Service) dummy() {}

func uuidToPgtype(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }
