package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteCallbackResult(t *testing.T) {
	for _, tc := range []struct {
		name        string
		ok          bool
		want        string
		instruction string
		omit        string
	}{
		{name: "success", ok: true, want: "SIMKL approved access", instruction: "Switch back to Milo", omit: "Sign-in complete"},
		{name: "failure", want: "Sign-in could not be completed", instruction: "Return to Milo", omit: "Sign-in complete</h1>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			(&Handler{}).writeCallbackResult(recorder, tc.ok)
			response := recorder.Result()
			defer response.Body.Close()

			if response.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusOK)
			}
			if got := response.Header.Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Errorf("Content-Type = %q", got)
			}
			if got := response.Header.Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q", got)
			}
			if got := response.Header.Get("Referrer-Policy"); got != "no-referrer" {
				t.Errorf("Referrer-Policy = %q", got)
			}
			body := recorder.Body.String()
			for _, want := range []string{tc.want, "milo<span class=\"dot\">.</span>", "prefers-reduced-motion", "#0e0e0e", tc.instruction} {
				if !strings.Contains(body, want) {
					t.Errorf("body missing %q", want)
				}
			}
			if strings.Contains(body, tc.omit) {
				t.Errorf("body unexpectedly contains %q", tc.omit)
			}
			if strings.Contains(body, "milo://") {
				t.Error("callback page must not advertise an unregistered deep link")
			}
			if strings.Contains(body, "<a ") || strings.Contains(body, "<button") {
				t.Error("return instruction must not look or behave like an interactive control")
			}
			if tc.ok && strings.Contains(body, "account is connected") {
				t.Error("callback must not claim account connection before token exchange completes")
			}
		})
	}
}
