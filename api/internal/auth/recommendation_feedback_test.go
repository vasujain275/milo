package auth

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeRecommendationFeedback(t *testing.T) {
	base := `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","candidate_impression_id":"30c6b09c-8c8e-49aa-9fd9-af2458b749cf","media_type":"movie","simkl_item_id":"42","action":"not_for_me"}`
	for _, test := range []struct {
		name string
		body string
		ok   bool
	}{
		{name: "valid without reason", body: base, ok: true},
		{name: "valid reason", body: strings.TrimSuffix(base, "}") + `,"reason":"too_dark"}`, ok: true},
		{name: "unknown field", body: strings.TrimSuffix(base, "}") + `,"extra":true}`},
		{name: "explicit null", body: strings.TrimSuffix(base, "}") + `,"reason":null}`},
		{name: "reason on other action", body: strings.TrimSuffix(strings.Replace(base, `"not_for_me"`, `"loved"`, 1), "}") + `,"reason":"too_dark"}`},
		{name: "leading zero ID", body: strings.Replace(base, `"42"`, `"042"`, 1)},
		{name: "noncanonical item ID", body: strings.Replace(base, `"42"`, `"+42"`, 1)},
		{name: "invalid reason", body: strings.TrimSuffix(base, "}") + `,"reason":"because"}`},
		{name: "trailing JSON", body: base + `{}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, _, _, _, err := decodeRecommendationFeedback(httptest.NewRecorder(), httptest.NewRequest("POST", "/", strings.NewReader(test.body)))
			if (err == nil) != test.ok {
				t.Fatalf("decodeRecommendationFeedback() err=%v, want success=%v", err, test.ok)
			}
		})
	}
}
