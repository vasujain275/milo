package auth

import "testing"

func TestParseCommand(t *testing.T) {
	tests := []struct {
		text      string
		intent    commandIntent
		title     string
		numbering string
		season    int
		number    int
	}{
		{text: "What’s next?", intent: commandNextUp},
		{text: "Mark this episode watched", intent: commandContextualMark},
		{text: "Mark Arcane watched", intent: commandMark, title: "arcane"},
		{text: "Mark Arcane S02E07 watched", intent: commandMark, title: "arcane", numbering: "season", season: 2, number: 7},
		{text: "Mark Anime E403 watched", intent: commandMark, title: "anime", numbering: "absolute", number: 403},
		{text: "Mark Anime E402 watched", intent: commandMark, title: "anime", numbering: "absolute", number: 402},
		{text: "don't mark Arcane watched", intent: commandUnsupported},
		{text: "yes", intent: commandUnsupported},
		{text: "cancel that", intent: commandCancel},
	}
	for _, test := range tests {
		t.Run(test.text, func(t *testing.T) {
			intent, title, coordinate := parseCommand(test.text)
			if intent != test.intent || title != test.title {
				t.Fatalf("parseCommand() = (%v, %q), want (%v, %q)", intent, title, test.intent, test.title)
			}
			if test.numbering == "" {
				if coordinate != nil {
					t.Fatalf("unexpected coordinate: %#v", coordinate)
				}
				return
			}
			if coordinate == nil || coordinate.numbering != test.numbering || coordinate.number != test.number {
				t.Fatalf("coordinate = %#v, want numbering=%q number=%d", coordinate, test.numbering, test.number)
			}
			if test.season == 0 {
				if coordinate.season != nil {
					t.Fatalf("absolute coordinate has season %d", *coordinate.season)
				}
			} else if coordinate.season == nil || *coordinate.season != test.season {
				t.Fatalf("coordinate season = %v, want %d", coordinate.season, test.season)
			}
		})
	}
}

func TestFindCommandTargetSelectionDoesNotRequireTitle(t *testing.T) {
	items := []commandTarget{{Type: "show", ID: "123", Numbering: "season", Season: intPtr(2), Number: 7, Title: "Arcane"}}
	if _, ok := findCommandTarget(items, commandTarget{Type: "show", ID: "123", Numbering: "season", Season: intPtr(2), Number: 7}); !ok {
		t.Fatal("coordinate-only selection did not match current eligible target")
	}
}

func intPtr(value int) *int { return &value }
