package service

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	recordv1 "github.com/JiffyCRM/record/api/record/v1"
	entityv1 "github.com/JiffyCRM/entity/api/entity/v1"
	"github.com/JiffyCRM/record/internal/store"
)

// PermissionChecker is the membership authorization interface, injected so the
// service layer is testable without a live membership service.
type PermissionChecker interface {
	CheckPermission(ctx context.Context, organizationID, internalID uuid.UUID, code string) (bool, error)
}

// EntityClient is the entity-service client interface, injected for testability.
type EntityClient interface {
	ResolveEntityID(ctx context.Context, organizationID uuid.UUID, entityID, entityName string) (uuid.UUID, error)
	ListFields(ctx context.Context, organizationID, entityID uuid.UUID) ([]*entityv1.FieldDefinition, error)
}

// EventPublisher emits domain events. A no-op/log implementation is used in v1.
type EventPublisher interface {
	Publish(ctx context.Context, event DomainEvent) error
}

// DomainEvent describes a record lifecycle event for a future audit-service.
type DomainEvent struct {
	Type                string    // record.created, record.updated, record.deleted
	RecordID            uuid.UUID
	OrganizationID      uuid.UUID
	EntityDefinitionID  uuid.UUID
	ActorID             uuid.UUID
	Timestamp           int64 // unix milli
	Data                map[string]any
}

type nopPublisher struct{}

func (nopPublisher) Publish(ctx context.Context, event DomainEvent) error { return nil }

type RecordService struct {
	recordv1.UnimplementedRecordServiceServer

	store        store.Store
	entityClient EntityClient
	permClient   PermissionChecker
	publisher    EventPublisher
	logger       *slog.Logger
}

func New(st store.Store, entityClient EntityClient, permClient PermissionChecker, logger *slog.Logger) *RecordService {
	return &RecordService{
		store:       st,
		entityClient: entityClient,
		permClient:  permClient,
		publisher:   nopPublisher{},
		logger:      logger,
	}
}

func currentUserID(ctx context.Context) (uuid.UUID, error) {
	userID, ok := ctx.Value(userIDKey{}).(uuid.UUID)
	if !ok || userID == uuid.Nil {
		return uuid.Nil, status.Error(codes.Unauthenticated, "x-user-id metadata is required")
	}
	return userID, nil
}

func (s *RecordService) authorize(ctx context.Context, organizationID, userID uuid.UUID, code string) error {
	allowed, err := s.permClient.CheckPermission(ctx, organizationID, userID, code)
	if err != nil {
		return status.Error(codes.Internal, "permission check failed")
	}
	if !allowed {
		return status.Errorf(codes.PermissionDenied, "missing permission %q", code)
	}
	return nil
}

func (s *RecordService) mapStoreError(method string, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return status.Error(codes.NotFound, "record not found")
	case errors.Is(err, store.ErrAlreadyExists):
		return status.Error(codes.AlreadyExists, "already exists")
	default:
		s.logger.Error("record store error", "method", method, "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}

type userIDKey struct{}

var _ = errors.Is
