package recommendation

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

type StateLoader interface {
	LoadRecommendationInput(ctx context.Context, userID uuid.UUID) (Input, error)
}

type Facade struct {
	Loader StateLoader
}

func NewFacade(loader StateLoader) *Facade {
	return &Facade{Loader: loader}
}

func (f *Facade) BuildFeed(ctx context.Context, userID uuid.UUID) ([]Section, error) {
	if f == nil || f.Loader == nil {
		return nil, fmt.Errorf("recommendation loader is not configured")
	}

	input, err := f.Loader.LoadRecommendationInput(ctx, userID)
	if err != nil {
		return nil, err
	}

	return BuildFeed(input), nil
}
