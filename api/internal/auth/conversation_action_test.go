package auth

import "testing"

func TestParseConversationEpisodeActionIntent(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		season    int
		episode   int
		mediaType string
	}{
		{name: "compact", text: "Mark Breaking Bad S1E3 watched", season: 1, episode: 3},
		{name: "spelled out", text: "Mark Breaking Bad season 1 episode 3 watched.", season: 1, episode: 3},
		{name: "spelled out with type and question mark", text: "Mark the show Breaking Bad season 1 episode 3 watched?", season: 1, episode: 3, mediaType: "show"},
		{name: "compact with exclamation mark", text: "Mark Breaking Bad S1E3 watched!", season: 1, episode: 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := parseConversationActionIntent(test.text)
			if got.action != "episode_watched" || got.title != "Breaking Bad" || got.mediaType != test.mediaType || got.season == nil || *got.season != test.season || got.number != test.episode {
				t.Fatalf("parseConversationActionIntent(%q) = %#v", test.text, got)
			}
		})
	}

	for _, text := range []string{
		"Mark Breaking Bad season 1 watched",
		"Breaking Bad season 1 episode 3 watched",
		"Mark Breaking Bad season 1 episode 3",
	} {
		if got := parseConversationActionIntent(text); got.action != "" {
			t.Errorf("parseConversationActionIntent(%q) = %#v, want no action", text, got)
		}
	}

	for _, text := range []string{"Mark this episode watched.", "Mark the next episode watched?"} {
		if got := parseConversationActionIntent(text); got.action != "episode_watched" || got.title != "" || got.season != nil || got.number != 0 {
			t.Errorf("parseConversationActionIntent(%q) = %#v, want context episode intent", text, got)
		}
	}
}
