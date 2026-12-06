package env

import "testing"

func TestGetBoolMalformedValueUsesDefault(t *testing.T) {
	t.Setenv("TONIGHT_AI_ENABLED", "sometimes")
	if got := GetBool("TONIGHT_AI_ENABLED", false); got {
		t.Fatal("GetBool() = true for malformed value with false default")
	}
	if got := GetBool("TONIGHT_AI_ENABLED", true); !got {
		t.Fatal("GetBool() = false for malformed value with true default")
	}
}
