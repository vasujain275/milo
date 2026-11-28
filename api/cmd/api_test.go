package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type readyDB struct{ err error }

func (d readyDB) PingContext(context.Context) error { return d.err }

func TestHealthAndReadiness(t *testing.T) {
	api := NewAPI(readyDB{}, nil, true)
	for _, path := range []string{"/health", "/ready"} {
		r := httptest.NewRecorder()
		api.Router().ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		if r.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want %d", path, r.Code, http.StatusOK)
		}
	}
}

func TestReadinessFailsWhenDatabasePingFails(t *testing.T) {
	api := NewAPI(readyDB{err: errors.New("offline")}, nil, true)
	r := httptest.NewRecorder()
	api.Router().ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if r.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /ready status = %d, want %d", r.Code, http.StatusServiceUnavailable)
	}
}

func TestLegacyAPIRoutesAreRetired(t *testing.T) {
	api := NewAPI(readyDB{}, nil, true)
	r := httptest.NewRecorder()
	api.Router().ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/v1/watchlist", nil))
	if r.Code != http.StatusNotFound {
		t.Fatalf("GET /api/v1/watchlist status = %d, want %d", r.Code, http.StatusNotFound)
	}
}

func TestSchemaFailureReasonDoesNotExposeDriverDetails(t *testing.T) {
	const credential = "db-password-sentinel"
	reason := schemaFailureReason(errors.New("dial failed: password=" + credential))
	if strings.Contains(reason, credential) {
		t.Fatalf("schema failure reason leaked a credential: %q", reason)
	}
	if reason == "" {
		t.Fatal("schema failure reason is empty")
	}
}
