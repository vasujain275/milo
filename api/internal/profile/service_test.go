package profile

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/memory"
	"github.com/vasujain275/milo/internal/utils"
)

type fakeMemoryService struct {
	facts        []memory.Fact
	summaries    []memory.Summary
	updated      memory.FactUpdate
	updatedID    uuid.UUID
	updatedUID   uuid.UUID
	deletedID    uuid.UUID
	deletedUID   uuid.UUID
	deletedOK    bool
	confirmedID  uuid.UUID
	confirmedUID uuid.UUID
	dismissedID  uuid.UUID
	dismissedUID uuid.UUID
}

func (f *fakeMemoryService) ListMemoryFacts(_ context.Context, _ uuid.UUID, _ memory.FactListFilter) ([]memory.Fact, error) {
	return append([]memory.Fact(nil), f.facts...), nil
}

func (f *fakeMemoryService) ListMemorySummaries(_ context.Context, _ uuid.UUID) ([]memory.Summary, error) {
	return append([]memory.Summary(nil), f.summaries...), nil
}

func (f *fakeMemoryService) UpdateMemoryFact(_ context.Context, userID uuid.UUID, factID uuid.UUID, input memory.FactUpdate) (memory.Fact, error) {
	f.updatedUID = userID
	f.updatedID = factID
	f.updated = input
	return memory.Fact{ID: factID, UserID: userID, Category: memory.CategoryAnimeTaste, Sensitivity: memory.SensitivityPrivate, SourceType: memory.SourceTypeExplicit, Confidence: 0.8, Importance: 0.6, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), FirstObservedAt: time.Now().UTC(), LastReinforcedAt: time.Now().UTC()}, nil
}

func (f *fakeMemoryService) DeleteMemoryFact(_ context.Context, userID uuid.UUID, factID uuid.UUID, confirmed bool) error {
	f.deletedUID = userID
	f.deletedID = factID
	f.deletedOK = confirmed
	return nil
}

func (f *fakeMemoryService) ConfirmProposal(_ context.Context, userID uuid.UUID, proposalID uuid.UUID) (memory.Fact, error) {
	f.confirmedUID = userID
	f.confirmedID = proposalID
	return memory.Fact{ID: proposalID, UserID: userID, Category: memory.CategoryAnimeTaste, Sensitivity: memory.SensitivityNormal, SourceType: memory.SourceTypeInferred, Confidence: 0.7, Importance: 0.5, FirstObservedAt: time.Now().UTC(), LastReinforcedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}, nil
}

func (f *fakeMemoryService) DismissProposal(_ context.Context, userID uuid.UUID, proposalID uuid.UUID) error {
	f.dismissedUID = userID
	f.dismissedID = proposalID
	return nil
}

func TestBuildProfileMemoryGroupsFactsAndSummaries(t *testing.T) {
	now := time.Now().UTC()
	factA := memory.Fact{ID: uuid.New(), Category: memory.CategoryAnimeTaste, Sensitivity: memory.SensitivityNormal, SourceType: memory.SourceTypeExplicit, Confidence: 1, Importance: 1, FirstObservedAt: now, LastReinforcedAt: now, CreatedAt: now, UpdatedAt: now}
	factB := memory.Fact{ID: uuid.New(), Category: memory.CategoryWesternTaste, Sensitivity: memory.SensitivityPrivate, SourceType: memory.SourceTypeCorrection, Confidence: 0.7, Importance: 0.4, FirstObservedAt: now, LastReinforcedAt: now, CreatedAt: now, UpdatedAt: now}
	summaryA := memory.Summary{ID: uuid.New(), SummaryType: memory.SummaryTypeGlobalTaste, SummaryText: "global", CreatedAt: now, UpdatedAt: now, GeneratedAt: now}
	summaryB := memory.Summary{ID: uuid.New(), SummaryType: memory.SummaryTypeAnimeTaste, SummaryText: "anime", CreatedAt: now, UpdatedAt: now, GeneratedAt: now}

	resp := buildProfileMemory([]memory.Fact{factA, factB}, []memory.Summary{summaryA, summaryB})
	if resp == nil {
		t.Fatal("expected profile memory")
	}
	if got := len(resp.FactGroups); got != 2 {
		t.Fatalf("expected 2 fact groups, got %d", got)
	}
	if resp.FactGroups[0].Sensitivity != string(memory.SensitivityNormal) || len(resp.FactGroups[0].Facts) != 1 {
		t.Fatalf("unexpected first fact group: %+v", resp.FactGroups[0])
	}
	if resp.FactGroups[1].Sensitivity != string(memory.SensitivityPrivate) || len(resp.FactGroups[1].Facts) != 1 {
		t.Fatalf("unexpected second fact group: %+v", resp.FactGroups[1])
	}
	if got := len(resp.SummaryGroups); got != 2 {
		t.Fatalf("expected 2 summary groups, got %d", got)
	}
	if resp.SummaryGroups[0].SummaryType != string(memory.SummaryTypeGlobalTaste) || len(resp.SummaryGroups[0].Summaries) != 1 {
		t.Fatalf("unexpected first summary group: %+v", resp.SummaryGroups[0])
	}
}

func TestHandlerMemoryEndpoints(t *testing.T) {
	userID := uuid.New()
	factID := uuid.New()
	service := &fakeMemoryService{
		facts:     []memory.Fact{{ID: factID, UserID: userID, Category: memory.CategoryAnimeTaste, Sensitivity: memory.SensitivityNormal, SourceType: memory.SourceTypeExplicit, Confidence: 1, Importance: 1, FirstObservedAt: time.Now().UTC(), LastReinforcedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}},
		summaries: []memory.Summary{{ID: uuid.New(), UserID: userID, SummaryType: memory.SummaryTypeGlobalTaste, SummaryText: "global", GeneratedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}},
	}
	handler := NewHandler(&Service{memory: service})

	getReq := httptest.NewRequest(http.MethodGet, "/profile/memory", nil)
	getReq = getReq.WithContext(auth.WithUserID(getReq.Context(), userID))
	getRec := httptest.NewRecorder()
	handler.GetMemory(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetMemory status = %d", getRec.Code)
	}
	var getResp utils.Response
	if err := json.NewDecoder(bytes.NewReader(getRec.Body.Bytes())).Decode(&getResp); err != nil {
		t.Fatalf("decode GetMemory response: %v", err)
	}
	if !getResp.Success {
		t.Fatal("expected success response")
	}

	patchBody := bytes.NewBufferString(`{"sensitivity":"private"}`)
	patchReq := httptest.NewRequest(http.MethodPatch, "/profile/memory/facts/"+factID.String(), patchBody)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", factID.String())
	patchReq = patchReq.WithContext(context.WithValue(auth.WithUserID(patchReq.Context(), userID), chi.RouteCtxKey, rctx))
	patchRec := httptest.NewRecorder()
	handler.UpdateMemoryFact(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("UpdateMemoryFact status = %d", patchRec.Code)
	}
	if service.updatedUID != userID || service.updatedID != factID {
		t.Fatalf("unexpected update identifiers: %+v", service)
	}
	if service.updated.Sensitivity == nil || *service.updated.Sensitivity != memory.SensitivityPrivate {
		t.Fatalf("unexpected update payload: %+v", service.updated)
	}

	deleteBody := bytes.NewBufferString(`{"confirmed":true}`)
	deleteReq := httptest.NewRequest(http.MethodDelete, "/profile/memory/facts/"+factID.String(), deleteBody)
	rctx = chi.NewRouteContext()
	rctx.URLParams.Add("id", factID.String())
	deleteReq = deleteReq.WithContext(context.WithValue(auth.WithUserID(deleteReq.Context(), userID), chi.RouteCtxKey, rctx))
	deleteRec := httptest.NewRecorder()
	handler.DeleteMemoryFact(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("DeleteMemoryFact status = %d", deleteRec.Code)
	}
	if service.deletedUID != userID || service.deletedID != factID || !service.deletedOK {
		t.Fatalf("unexpected delete state: %+v", service)
	}

	proposalID := uuid.New()
	confirmReq := httptest.NewRequest(http.MethodPost, "/profile/memory/proposals/"+proposalID.String()+"/confirm", nil)
	rctx = chi.NewRouteContext()
	rctx.URLParams.Add("id", proposalID.String())
	confirmReq = confirmReq.WithContext(context.WithValue(auth.WithUserID(confirmReq.Context(), userID), chi.RouteCtxKey, rctx))
	confirmRec := httptest.NewRecorder()
	handler.ConfirmMemoryProposal(confirmRec, confirmReq)
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("ConfirmMemoryProposal status = %d", confirmRec.Code)
	}
	if service.confirmedUID != userID || service.confirmedID != proposalID {
		t.Fatalf("unexpected confirm state: %+v", service)
	}

	dismissReq := httptest.NewRequest(http.MethodPost, "/profile/memory/proposals/"+proposalID.String()+"/dismiss", nil)
	rctx = chi.NewRouteContext()
	rctx.URLParams.Add("id", proposalID.String())
	dismissReq = dismissReq.WithContext(context.WithValue(auth.WithUserID(dismissReq.Context(), userID), chi.RouteCtxKey, rctx))
	dismissRec := httptest.NewRecorder()
	handler.DismissMemoryProposal(dismissRec, dismissReq)
	if dismissRec.Code != http.StatusOK {
		t.Fatalf("DismissMemoryProposal status = %d", dismissRec.Code)
	}
	if service.dismissedUID != userID || service.dismissedID != proposalID {
		t.Fatalf("unexpected dismiss state: %+v", service)
	}
}
