package recommendation

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/onboarding"
)

type fakeStateLoader struct {
	input Input
	calls int
}

func (f *fakeStateLoader) LoadRecommendationInput(_ context.Context, _ uuid.UUID) (Input, error) {
	f.calls++
	return f.input, nil
}

func TestFacadeBuildFeedDelegatesToDeterministicBrain(t *testing.T) {
	input := Input{
		User: postgres.User{
			ContentIntent: pgtype.Text{String: string(onboarding.ContentIntentMixed), Valid: true},
		},
		LocalTitles: testRecommendationTitles(),
	}
	loader := &fakeStateLoader{input: input}
	facade := NewFacade(loader)

	ctx := context.Background()
	userID := uuid.New()
	got, err := facade.BuildFeed(ctx, userID)
	if err != nil {
		t.Fatalf("BuildFeed returned error: %v", err)
	}
	want := BuildFeed(input)

	if loader.calls != 1 {
		t.Fatalf("loader calls = %d, want 1", loader.calls)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("facade output != direct output\n got: %#v\nwant: %#v", got, want)
	}
}

func testRecommendationTitles() []postgres.UnifiedTitle {
	now := time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC)
	titles := make([]postgres.UnifiedTitle, 0, 18)
	for i := 0; i < 18; i++ {
		titleType := "movie"
		switch i % 3 {
		case 1:
			titleType = "series"
		case 2:
			titleType = "anime"
		}
		titles = append(titles, postgres.UnifiedTitle{
			ID:            pgtype.UUID{Bytes: uuid.New(), Valid: true},
			CanonicalName: "Title " + string(rune('A'+i)),
			TitleType:     titleType,
			Year:          pgtype.Int4{Int32: int32(2000 + i), Valid: true},
			CreatedAt:     pgtype.Timestamptz{Time: now.Add(-time.Duration(i) * time.Hour), Valid: true},
		})
	}
	return titles
}
