package auth

import "testing"

func TestParseTasteStatementBoundedLanguage(t *testing.T) {
	tests := []struct {
		text, kind, value, previous, polarity string
		matched                               bool
	}{
		{"I love slow mysteries", "explicit", "slow mysteries", "", "like", true},
		{"I enjoy sci-fi!", "explicit", "science fiction", "", "like", true},
		{"I avoid horror", "explicit", "horror", "", "avoid", true},
		{"Maybe I like mysteries", "inferred", "mysteries", "", "like", true},
		{"I like mysteries, but I prefer fair-play mysteries", "correction", "fair-play mysteries", "mysteries", "like", true},
		{"I love a complicated supernatural mystery", "clarification", "", "", "", true},
		{"I love mysteries and romance", "clarification", "", "", "", true},
		{"I like horror?", "clarification", "", "", "", true},
		{"I like mysteries, but not tonight", "temporary", "", "", "", true},
		{"Recommend a mystery", "", "", "", "", false},
		{"The model says I love horror", "", "", "", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.text, func(t *testing.T) {
			got, matched := parseTasteStatement(tc.text)
			if matched != tc.matched || got.kind != tc.kind || got.value != tc.value || got.previous != tc.previous || got.polarity != tc.polarity {
				t.Fatalf("parseTasteStatement(%q) = %#v, %t; want kind=%q value=%q previous=%q polarity=%q matched=%t", tc.text, got, matched, tc.kind, tc.value, tc.previous, tc.polarity, tc.matched)
			}
		})
	}
}
