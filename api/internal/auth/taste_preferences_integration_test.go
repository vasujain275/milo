//go:build integration

package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestTastePreferencesAreValidatedAndAccountScopedPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 901, 902)
	for _, userID := range []int64{901, 902} {
		response := sendTastePreferenceRequest(t, h, http.MethodGet, "/api/v1/taste-memory", tokens[userID], nil)
		if response.Code != http.StatusOK || response.Body.String() != "{\"enabled\":false}\n" {
			t.Fatalf("default taste memory for %d = %d %s", userID, response.Code, response.Body.String())
		}
	}
	disabled := sendTastePreferenceRequest(t, h, http.MethodPost, "/api/v1/taste-preferences", tokens[901], tastePreferenceRequest{Scope: "all", Key: "genre", Value: "drama", Polarity: "like", Source: "user_explicit"})
	if disabled.Code != http.StatusForbidden || !strings.Contains(disabled.Body.String(), "taste_memory_disabled") {
		t.Fatalf("disabled create = %d %s", disabled.Code, disabled.Body.String())
	}
	for _, invalid := range []string{`{}`, `{"enabled":null}`, `{"enabled":true,"extra":false}`, `{"enabled":true} {}`} {
		response := sendTastePreferenceRawRequest(h, http.MethodPut, "/api/v1/taste-memory", tokens[901], invalid)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid consent payload %s = %d %s", invalid, response.Code, response.Body.String())
		}
	}
	enabled := true
	if response := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-memory", tokens[901], map[string]bool{"enabled": enabled}); response.Code != http.StatusOK {
		t.Fatalf("enable taste memory = %d %s", response.Code, response.Body.String())
	}
	response := sendTastePreferenceRequest(t, h, http.MethodGet, "/api/v1/taste-memory", tokens[901], nil)
	if response.Code != http.StatusOK || response.Body.String() != "{\"enabled\":true}\n" {
		t.Fatalf("persisted taste memory = %d %s", response.Code, response.Body.String())
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-memory", tokens[902], map[string]bool{"enabled": true}); response.Code != http.StatusOK {
		t.Fatalf("enable other account memory = %d %s", response.Code, response.Body.String())
	}

	create := tastePreferenceRequest{Scope: " All ", Key: "Genre", Value: "  Sci-Fi ", Polarity: "like", Source: "user_explicit"}
	created := sendTastePreferenceRequest(t, h, http.MethodPost, "/api/v1/taste-preferences", tokens[901], create)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}
	var saved tastePreference
	if err := json.Unmarshal(created.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || saved.Scope != "all" || saved.Key != "genre" || saved.Value != "sci-fi" || saved.Polarity != "like" {
		t.Fatalf("normalized create response = %#v", saved)
	}
	if saved.Hard {
		t.Fatalf("omitted hard input defaulted to hard: %#v", saved)
	}
	hardPref := tastePreferenceRequest{Scope: "movie", Key: "genre", Value: "horror", Polarity: "avoid", Source: "user_explicit", Hard: boolPointer(true)}
	hardCreated := sendTastePreferenceRequest(t, h, http.MethodPost, "/api/v1/taste-preferences", tokens[901], hardPref)
	var hardSaved tastePreference
	if hardCreated.Code != http.StatusCreated || json.Unmarshal(hardCreated.Body.Bytes(), &hardSaved) != nil || !hardSaved.Hard {
		t.Fatalf("hard avoid create = %d %#v %s", hardCreated.Code, hardSaved, hardCreated.Body.String())
	}
	// Older clients omit hard; an unchanged explicit target keeps its marker.
	hardPref.Hard = nil
	hardUpdated := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-preferences/"+hardSaved.ID, tokens[901], hardPref)
	if hardUpdated.Code != http.StatusOK || json.Unmarshal(hardUpdated.Body.Bytes(), &hardSaved) != nil || !hardSaved.Hard {
		t.Fatalf("omitted hard update of same target = %d %#v %s", hardUpdated.Code, hardSaved, hardUpdated.Body.String())
	}
	// Moving the target cannot silently carry a hard exclusion from older clients.
	hardPref.Scope = "show"
	hardUpdated = sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-preferences/"+hardSaved.ID, tokens[901], hardPref)
	if hardUpdated.Code != http.StatusOK || json.Unmarshal(hardUpdated.Body.Bytes(), &hardSaved) != nil || hardSaved.Hard {
		t.Fatalf("omitted hard update after target change = %d %#v %s", hardUpdated.Code, hardSaved, hardUpdated.Body.String())
	}
	invalidHard := tastePreferenceRequest{Scope: "all", Key: "genre", Value: "horror", Polarity: "like", Source: "user_explicit", Hard: boolPointer(true)}
	if invalid := sendTastePreferenceRequest(t, h, http.MethodPost, "/api/v1/taste-preferences", tokens[901], invalidHard); invalid.Code != http.StatusBadRequest {
		t.Fatalf("hard like preference = %d %s", invalid.Code, invalid.Body.String())
	}

	list := sendTastePreferenceRequest(t, h, http.MethodGet, "/api/v1/taste-preferences", tokens[901], nil)
	var listed []tastePreference
	if list.Code != http.StatusOK || json.Unmarshal(list.Body.Bytes(), &listed) != nil || len(listed) != 2 || listed[0].ID != saved.ID {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}
	otherList := sendTastePreferenceRequest(t, h, http.MethodGet, "/api/v1/taste-preferences", tokens[902], nil)
	if otherList.Code != http.StatusOK || otherList.Body.String() != "[]\n" {
		t.Fatalf("other account list = %d %s", otherList.Code, otherList.Body.String())
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-memory", tokens[901], map[string]bool{"enabled": false}); response.Code != http.StatusOK {
		t.Fatalf("disable with saved preferences = %d %s", response.Code, response.Body.String())
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-memory", tokens[901], map[string]bool{"enabled": true}); response.Code != http.StatusOK {
		t.Fatalf("re-enable saved preferences = %d %s", response.Code, response.Body.String())
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodGet, "/api/v1/taste-preferences", tokens[901], nil); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "sci-fi") {
		t.Fatalf("saved preferences after off/on = %d %s", response.Code, response.Body.String())
	}

	// Duplicate values conflict even when the polarity differs, while an edit
	// can change polarity on the same stable preference ID.
	create.Polarity = "avoid"
	duplicate := sendTastePreferenceRequest(t, h, http.MethodPost, "/api/v1/taste-preferences", tokens[901], create)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("opposite-polarity duplicate = %d %s", duplicate.Code, duplicate.Body.String())
	}
	conflictingCreate := tastePreferenceRequest{Scope: "all", Key: "genre", Value: "mystery", Polarity: "like", Source: "user_explicit"}
	conflictingRow := sendTastePreferenceRequest(t, h, http.MethodPost, "/api/v1/taste-preferences", tokens[901], conflictingCreate)
	if conflictingRow.Code != http.StatusCreated {
		t.Fatalf("create update-conflict target = %d %s", conflictingRow.Code, conflictingRow.Body.String())
	}
	conflictingUpdate := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-preferences/"+saved.ID, tokens[901], conflictingCreate)
	if conflictingUpdate.Code != http.StatusConflict {
		t.Fatalf("update duplicate = %d %s", conflictingUpdate.Code, conflictingUpdate.Body.String())
	}
	var updateConflictRows int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=901 AND (id=$1 AND value='sci-fi' OR id<>( $1::uuid) AND value='mystery')`, saved.ID).Scan(&updateConflictRows); err != nil || updateConflictRows != 2 {
		t.Fatalf("update conflict changed rows: count=%d err=%v", updateConflictRows, err)
	}
	updated := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-preferences/"+saved.ID, tokens[901], create)
	if updated.Code != http.StatusOK {
		t.Fatalf("update polarity = %d %s", updated.Code, updated.Body.String())
	}
	otherUpdate := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-preferences/"+saved.ID, tokens[902], create)
	otherDelete := sendTastePreferenceRequest(t, h, http.MethodDelete, "/api/v1/taste-preferences/"+saved.ID, tokens[902], nil)
	if otherUpdate.Code != http.StatusNotFound || otherDelete.Code != http.StatusNotFound {
		t.Fatalf("cross-account edit/delete = %d/%d", otherUpdate.Code, otherDelete.Code)
	}

	// A future server-side inference writer may create a valid inferred row;
	// user correction can edit it and clears inference confidence.
	inferredID := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source,confidence) VALUES($1,901,901,'all','tone','wistful','like','confirmed_inference',0.8)`, inferredID); err != nil {
		t.Fatal(err)
	}
	correction := tastePreferenceRequest{Scope: "all", Key: "tone", Value: "hopeful", Polarity: "like", Source: "user_correction"}
	corrected := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-preferences/"+inferredID.String(), tokens[901], correction)
	var correctedPreference tastePreference
	if corrected.Code != http.StatusOK || json.Unmarshal(corrected.Body.Bytes(), &correctedPreference) != nil || correctedPreference.Confidence != nil || correctedPreference.Source != "user_correction" {
		t.Fatalf("inference correction = %d %#v %s", corrected.Code, correctedPreference, corrected.Body.String())
	}

	for _, invalid := range []string{
		`{"scope":"all","key":"genre","value":"mystery","polarity":"like","source":"model_inferred"}`,
		`{"scope":"all","key":"genre","value":"mystery","polarity":"like","source":"user_explicit"} {}`,
		`{"scope":"all","key":"genre","value":"mystery","polarity":"like","source":"user_explicit","extra":true}`,
	} {
		response := sendTastePreferenceRawRequest(h, http.MethodPost, "/api/v1/taste-preferences", tokens[901], invalid)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid payload %s = %d %s", invalid, response.Code, response.Body.String())
		}
	}
	tooLarge := `{"scope":"all","key":"genre","value":"` + string(bytes.Repeat([]byte{'x'}, 5000)) + `","polarity":"like","source":"user_explicit"}`
	if response := sendTastePreferenceRawRequest(h, http.MethodPost, "/api/v1/taste-preferences", tokens[901], tooLarge); response.Code != http.StatusBadRequest {
		t.Fatalf("oversized payload = %d", response.Code)
	}

	// CHECK expressions must reject partially-null optional pairs and missing
	// inferred confidence; SQL CHECK's NULL result must not accept these rows.
	for _, statement := range []string{
		`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source) VALUES($1,901,901,'all','genre','Drama','like','user_explicit')`,
		`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source,evidence_type,evidence_id) VALUES($1,901,901,'all','genre','mystery','like','user_explicit','movie',NULL)`,
		`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source,evidence_type,evidence_id) VALUES($1,901,901,'all','genre','mystery','like','user_explicit',NULL,1)`,
		`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source,confidence) VALUES($1,901,901,'all','genre','mystery','like','confirmed_inference',NULL)`,
	} {
		if _, err := db.Exec(statement, uuid.New()); err == nil {
			t.Fatalf("invalid direct SQL insert succeeded: %s", statement)
		}
	}

	if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source) VALUES($1,902,902,'all','genre','drama','avoid','user_explicit')`, uuid.New()); err != nil {
		t.Fatal(err)
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-memory", tokens[901], map[string]bool{"enabled": false}); response.Code != http.StatusOK {
		t.Fatalf("disable taste memory = %d %s", response.Code, response.Body.String())
	}
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
		path, body := "/api/v1/taste-preferences", any(nil)
		if method == http.MethodPost {
			body = create
		} else if method == http.MethodPut {
			path += "/" + saved.ID
			body = create
		}
		response := sendTastePreferenceRequest(t, h, method, path, tokens[901], body)
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "taste_memory_disabled") {
			t.Fatalf("disabled %s = %d %s", method, response.Code, response.Body.String())
		}
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodDelete, "/api/v1/taste-preferences/"+saved.ID, tokens[901], nil); response.Code != http.StatusNoContent {
		t.Fatalf("delete item while disabled = %d %s", response.Code, response.Body.String())
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodDelete, "/api/v1/taste-preferences", tokens[901], nil); response.Code != http.StatusNoContent {
		t.Fatalf("delete all while disabled = %d %s", response.Code, response.Body.String())
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodGet, "/api/v1/taste-preferences", tokens[902], nil); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "drama") {
		t.Fatalf("other account preferences after delete all = %d %s", response.Code, response.Body.String())
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodDelete, "/api/v1/taste-preferences", tokens[901], nil); response.Code != http.StatusNoContent {
		t.Fatalf("repeat delete all = %d %s", response.Code, response.Body.String())
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodPut, "/api/v1/taste-memory", tokens[901], map[string]bool{"enabled": true}); response.Code != http.StatusOK {
		t.Fatalf("re-enable taste memory = %d %s", response.Code, response.Body.String())
	}
	if response := sendTastePreferenceRequest(t, h, http.MethodGet, "/api/v1/taste-preferences", tokens[901], nil); response.Code != http.StatusOK || response.Body.String() != "[]\n" {
		t.Fatalf("cleared preferences = %d %s", response.Code, response.Body.String())
	}
	// Physical account deletion cascades even when bypassing app-level revoke.
	if _, err := db.Exec(`DELETE FROM public.simkl_members WHERE simkl_user_id=902`); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=902`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("member account deletion left %d preferences, err=%v", remaining, err)
	}
}

func sendTastePreferenceRequest(t *testing.T, h *Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	return sendTastePreferenceRawRequest(h, method, path, token, string(payload))
}

func sendTastePreferenceRawRequest(h *Handler, method, path, token, payload string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, bytes.NewBufferString(payload))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router := chi.NewRouter()
	router.Get("/api/v1/taste-preferences", h.TastePreferences)
	router.Get("/api/v1/taste-memory", h.TasteMemory)
	router.Put("/api/v1/taste-memory", h.TasteMemory)
	router.Post("/api/v1/taste-preferences", h.CreateTastePreference)
	router.Put("/api/v1/taste-preferences/{id}", h.UpdateTastePreference)
	router.Delete("/api/v1/taste-preferences", h.DeleteTastePreferences)
	router.Delete("/api/v1/taste-preferences/{id}", h.DeleteTastePreference)
	router.ServeHTTP(w, r)
	return w
}
