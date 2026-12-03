package auth

import (
	"encoding/json"
	"testing"
)

func TestDecodeLibraryItemNormalizesOnlySIMKLPosterKeys(t *testing.T) {
	for _, test := range []struct {
		name   string
		poster string
		want   string
	}{
		{name: "valid key", poster: `"01/Abc123"`, want: "https://simkl.in/posters/01/Abc123_m.jpg"},
		{name: "untrusted host", poster: `"https://evil.example/poster.jpg"`},
		{name: "invalid key", poster: `"../private"`},
		{name: "missing", poster: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			entity := `{"title":"Fixture","ids":{"simkl":7}`
			if test.poster != "" {
				entity += `,"poster":` + test.poster
			}
			entity += `}`
			row := json.RawMessage(`{"show":` + entity + `,"status":"watching"}`)
			item, err := decodeLibraryItem(row, "shows")
			if err != nil {
				t.Fatal(err)
			}
			if test.want == "" {
				if item.Poster != nil {
					t.Fatalf("poster = %q, want nil", *item.Poster)
				}
			} else if item.Poster == nil || *item.Poster != test.want {
				t.Fatalf("poster = %v, want %q", item.Poster, test.want)
			}
		})
	}
}
