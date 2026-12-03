package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
	ErrInvalidArgument = errors.New("invalid argument")
)

// Record is a generic CRM record stored in the single `records` table.
// Data values follow the field types defined in entity-service.
type Record struct {
	ID                 uuid.UUID
	OrganizationID     uuid.UUID
	EntityDefinitionID uuid.UUID
	Data               map[string]any
	OwnerID            uuid.UUID
	CreatorID          uuid.UUID
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type CreateRecordInput struct {
	ID                 uuid.UUID
	OrganizationID     uuid.UUID
	EntityDefinitionID uuid.UUID
	Data               map[string]any
	OwnerID            uuid.UUID
	CreatorID          uuid.UUID
}

type UpdateRecordInput struct {
	OrganizationID uuid.UUID
	ID             uuid.UUID
	Data           map[string]any
	OwnerID        *uuid.UUID
}

type DeleteRecordInput struct {
	OrganizationID uuid.UUID
	ID             uuid.UUID
}

type GetRecordInput struct {
	OrganizationID uuid.UUID
	ID             uuid.UUID
}

// ListRecordsInput carries a fully-built, parameterized SELECT query.
// OrganizationID sets the RLS context; the SQL is produced by the service-layer
// filter builder (whitelisted and parameterized) — never from raw user input.
type ListRecordsInput struct {
	OrganizationID uuid.UUID
	Query          string
	Args           []any
}

// CountRecordsInput carries a fully-built, parameterized COUNT query.
// OrganizationID is used to set the RLS context for the query.
type CountRecordsInput struct {
	OrganizationID uuid.UUID
	Query          string
	Args           []any
}

type Store interface {
	Ping(ctx context.Context) error

	CreateRecord(ctx context.Context, input CreateRecordInput) (Record, error)
	GetRecord(ctx context.Context, input GetRecordInput) (Record, error)
	UpdateRecord(ctx context.Context, input UpdateRecordInput) (Record, error)
	DeleteRecord(ctx context.Context, input DeleteRecordInput) error
	ListRecords(ctx context.Context, input ListRecordsInput) ([]Record, error)
	CountRecords(ctx context.Context, input CountRecordsInput) (int, error)
}
