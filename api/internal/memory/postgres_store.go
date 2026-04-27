package memory

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

type postgresStore struct {
	*postgres.Queries
}

type postgresMemoryIndex struct {
	*postgres.Queries
}

func (s *postgresMemoryIndex) UpsertMemoryEmbedding(ctx context.Context, input MemoryEmbeddingUpsertInput) (MemoryEmbeddingRecord, error) {
	row, err := s.Queries.UpsertMemoryEmbedding(ctx, postgres.UpsertMemoryEmbeddingParams{
		UserID:          uuidToPgtype(input.UserID),
		MemoryFactID:    uuidPtrToPgtype(input.MemoryFactID),
		MemorySummaryID: uuidPtrToPgtype(input.MemorySummaryID),
		Provider:        input.Provider,
		Model:           input.Model,
		Dims:            input.Dims,
		Embedding:       pgvector.NewVector([]float32(input.Embedding)),
		ContentHash:     input.ContentHash,
		SourceTextHash:  textPgPtr(input.SourceTextHash),
	})
	if err != nil {
		return MemoryEmbeddingRecord{}, err
	}
	return memoryEmbeddingRecordFromRow(row), nil
}

func (s *postgresMemoryIndex) SearchMemoryEmbeddings(ctx context.Context, input SearchMemoryEmbeddingsInput) ([]MemoryEmbeddingSearchHit, error) {
	rows, err := s.Queries.SearchMemoryEmbeddings(ctx, postgres.SearchMemoryEmbeddingsParams{
		UserID:    uuidToPgtype(input.UserID),
		Provider:  input.Provider,
		Model:     input.Model,
		Dims:      input.Dims,
		Embedding: pgvector.NewVector([]float32(input.Embedding)),
		Limit:     input.Limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]MemoryEmbeddingSearchHit, 0, len(rows))
	for _, row := range rows {
		out = append(out, memoryEmbeddingSearchHitFromRow(row))
	}
	return out, nil
}

func memoryEmbeddingRecordFromRow(row postgres.MemoryEmbedding) MemoryEmbeddingRecord {
	return MemoryEmbeddingRecord{
		ID:              fromPgUUID(row.ID),
		UserID:          fromPgUUID(row.UserID),
		MemoryFactID:    uuidPtrFromPg(row.MemoryFactID),
		MemorySummaryID: uuidPtrFromPg(row.MemorySummaryID),
		Provider:        row.Provider,
		Model:           row.Model,
		Dims:            row.Dims,
		ContentHash:     row.ContentHash,
		SourceTextHash:  textValue(row.SourceTextHash),
		CreatedAt:       pgTime(row.CreatedAt),
		UpdatedAt:       pgTime(row.UpdatedAt),
	}
}

func memoryEmbeddingSearchHitFromRow(row postgres.SearchMemoryEmbeddingsRow) MemoryEmbeddingSearchHit {
	return MemoryEmbeddingSearchHit{
		ID:              fromPgUUID(row.ID),
		UserID:          fromPgUUID(row.UserID),
		MemoryFactID:    uuidPtrFromPg(row.MemoryFactID),
		MemorySummaryID: uuidPtrFromPg(row.MemorySummaryID),
		Provider:        row.Provider,
		Model:           row.Model,
		Dims:            row.Dims,
		ContentHash:     row.ContentHash,
		SourceTextHash:  textValue(row.SourceTextHash),
		Distance:        row.Distance,
	}
}

func uuidPtrToPgtype(v *uuid.UUID) pgtype.UUID {
	if v == nil || *v == uuid.Nil {
		return pgtype.UUID{}
	}
	return uuidToPgtype(*v)
}

func uuidPtrFromPg(v pgtype.UUID) *uuid.UUID {
	if !v.Valid {
		return nil
	}
	id := uuid.UUID(v.Bytes)
	return &id
}

func textPgPtr(v string) pgtype.Text {
	if v == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: v, Valid: true}
}
