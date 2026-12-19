package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	entityv1 "github.com/JiffyCRM/entity/api/entity/v1"
	recordv1 "github.com/JiffyCRM/record/api/record/v1"
	"github.com/JiffyCRM/record/internal/permission"
	"github.com/JiffyCRM/record/internal/store"
)

func (s *RecordService) CreateRecord(ctx context.Context, req *recordv1.CreateRecordRequest) (*recordv1.CreateRecordResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if err := s.authorize(ctx, organizationID, userID, permission.RecordCreate); err != nil {
		return nil, err
	}

	entityDefID, err := s.entityClient.ResolveEntityID(ctx, organizationID, req.GetEntityDefinitionId(), req.GetEntityName())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	fields, err := s.entityClient.ListFields(ctx, organizationID, entityDefID)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to load field definitions")
	}

	validation, err := ValidateCreateData(req, fields)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// Owner is always the authenticated user; ignore client-provided owner_id.
	ownerID := userID

	input := store.CreateRecordInput{
		ID:                 newServiceID(),
		OrganizationID:     organizationID,
		EntityDefinitionID: entityDefID,
		Data:               validation.Data,
		OwnerID:            ownerID,
		CreatorID:          userID,
	}

	record, err := s.store.CreateRecord(ctx, input)
	if err != nil {
		return nil, s.mapStoreError("CreateRecord", err)
	}

	s.publishEvent(ctx, DomainEvent{
		Type:               "record.created",
		RecordID:           record.ID,
		OrganizationID:     record.OrganizationID,
		EntityDefinitionID: record.EntityDefinitionID,
		ActorID:            userID,
		IsAgentic:          req.GetIsAgentic(),
		Timestamp:          time.Now().UnixMilli(),
		Data:               record.Data,
	})

	return &recordv1.CreateRecordResponse{Record: recordToProto(record)}, nil
}

func (s *RecordService) GetRecord(ctx context.Context, req *recordv1.GetRecordRequest) (*recordv1.GetRecordResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	recordID, err := parseUUIDField("record_id", req.GetRecordId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if err := s.authorize(ctx, organizationID, userID, permission.RecordRead); err != nil {
		return nil, err
	}

	record, err := s.store.GetRecord(ctx, store.GetRecordInput{
		OrganizationID: organizationID,
		ID:             recordID,
	})
	if err != nil {
		return nil, s.mapStoreError("GetRecord", err)
	}

	if req.GetStripSensitive() {
		record = s.stripSensitive(ctx, organizationID, record.EntityDefinitionID, record)
	}

	return &recordv1.GetRecordResponse{Record: recordToProto(record)}, nil
}

func (s *RecordService) UpdateRecord(ctx context.Context, req *recordv1.UpdateRecordRequest) (*recordv1.UpdateRecordResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	recordID, err := parseUUIDField("record_id", req.GetRecordId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if err := s.authorize(ctx, organizationID, userID, permission.RecordUpdate); err != nil {
		return nil, err
	}

	existing, err := s.store.GetRecord(ctx, store.GetRecordInput{
		OrganizationID: organizationID,
		ID:             recordID,
	})
	if err != nil {
		return nil, s.mapStoreError("UpdateRecord", err)
	}

	fields, err := s.entityClient.ListFields(ctx, organizationID, existing.EntityDefinitionID)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to load field definitions")
	}

	data, ownerID, err := ValidateUpdateData(req, fields)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// Owner is always the authenticated user on create; on update the
	// existing owner is preserved unless the client explicitly sets it back
	// to themselves. Arbitrary owner assignment to another user is rejected.
	if ownerID != nil && *ownerID != userID {
		return nil, status.Error(codes.PermissionDenied, "cannot assign record ownership to another user")
	}

	// Client omitted owner_id: keep the existing owner rather than clearing it.
	if ownerID == nil {
		ownerID = &existing.OwnerID
	}

	input := store.UpdateRecordInput{
		OrganizationID: organizationID,
		ID:             recordID,
		Data:           data,
		OwnerID:        ownerID,
	}

	record, err := s.store.UpdateRecord(ctx, input)
	if err != nil {
		return nil, s.mapStoreError("UpdateRecord", err)
	}

	s.publishEvent(ctx, DomainEvent{
		Type:               "record.updated",
		RecordID:           record.ID,
		OrganizationID:     record.OrganizationID,
		EntityDefinitionID: record.EntityDefinitionID,
		ActorID:            userID,
		IsAgentic:          req.GetIsAgentic(),
		Timestamp:          time.Now().UnixMilli(),
		Data:               record.Data,
	})

	return &recordv1.UpdateRecordResponse{Record: recordToProto(record)}, nil
}

func (s *RecordService) DeleteRecord(ctx context.Context, req *recordv1.DeleteRecordRequest) (*emptypb.Empty, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	recordID, err := parseUUIDField("record_id", req.GetRecordId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if err := s.authorize(ctx, organizationID, userID, permission.RecordDelete); err != nil {
		return nil, err
	}

	existing, err := s.store.GetRecord(ctx, store.GetRecordInput{
		OrganizationID: organizationID,
		ID:             recordID,
	})
	if err != nil {
		return nil, s.mapStoreError("DeleteRecord", err)
	}

	if err := s.store.DeleteRecord(ctx, store.DeleteRecordInput{
		OrganizationID: organizationID,
		ID:             recordID,
	}); err != nil {
		return nil, s.mapStoreError("DeleteRecord", err)
	}

	s.publishEvent(ctx, DomainEvent{
		Type:               "record.deleted",
		RecordID:           recordID,
		OrganizationID:     organizationID,
		EntityDefinitionID: existing.EntityDefinitionID,
		ActorID:            userID,
		IsAgentic:          req.GetIsAgentic(),
		Timestamp:          time.Now().UnixMilli(),
		Data:               existing.Data,
	})

	return &emptypb.Empty{}, nil
}

func (s *RecordService) ListRecords(ctx context.Context, req *recordv1.ListRecordsRequest) (*recordv1.ListRecordsResponse, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	organizationID, err := parseUUIDField("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if err := s.authorize(ctx, organizationID, userID, permission.RecordRead); err != nil {
		return nil, err
	}

	entityDefID, err := s.entityClient.ResolveEntityID(ctx, organizationID, req.GetEntityDefinitionId(), req.GetEntityName())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	fields, err := s.entityClient.ListFields(ctx, organizationID, entityDefID)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to load field definitions")
	}

	fb := NewFilterBuilder(fields)

	whereSQL, whereArgs, err := fb.BuildWhere(req.GetFilters())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	orderBySQL, err := fb.BuildOrderBy(req.GetSort())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	limit := req.GetLimit()
	if limit <= 0 {
		limit = 50
	}
	offset := req.GetOffset()
	if offset < 0 {
		offset = 0
	}

	// Build the complete parameterized queries. Org + entity conditions come first
	// ($1, $2), then dynamic filter args ($3..), then limit/offset.
	baseArgs := []any{organizationID, entityDefID}
	argIdx := 3

	whereFragment := "organization_id = $1 AND entity_definition_id = $2"
	if whereSQL != "" {
		rebasedWhere := rebasePlaceholders(whereSQL, argIdx-1)
		whereFragment = whereFragment + " AND " + rebasedWhere
		argIdx += len(whereArgs)
	}

	orderBy := orderBySQL
	if orderBy == "" {
		orderBy = "created_at DESC, id DESC"
	} else {
		// Append the unique id as a final tiebreaker so offset pagination
		// stays stable when user-specified sort keys tie.
		orderBy += ", id DESC"
	}

	listSQL := fmt.Sprintf(`
		SELECT id, organization_id, entity_definition_id, data, owner_id, creator_id, created_at, updated_at
		FROM records
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d
	`, whereFragment, orderBy, argIdx, argIdx+1)

	listArgs := append(append([]any{}, baseArgs...), whereArgs...)
	listArgs = append(listArgs, limit, offset)

	countSQL := fmt.Sprintf(`
		SELECT COUNT(*) FROM records WHERE %s
	`, whereFragment)
	countArgs := append([]any{}, baseArgs...)
	countArgs = append(countArgs, whereArgs...)

	// List and count run in separate transactions; each sets its own RLS context.
	// A small count drift under concurrent writes is acceptable for v1 offset pagination.
	records, err := s.store.ListRecords(ctx, store.ListRecordsInput{
		Query: listSQL,
		Args:  listArgs,
	})
	if err != nil {
		return nil, s.mapStoreError("ListRecords", err)
	}

	count, err := s.store.CountRecords(ctx, store.CountRecordsInput{
		OrganizationID: organizationID,
		Query:          countSQL,
		Args:           countArgs,
	})
	if err != nil {
		return nil, s.mapStoreError("CountRecords", err)
	}

	// Strip sensitive fields if requested.
	if req.GetStripSensitive() {
		sensitive := sensitiveFieldNames(fields)
		for i := range records {
			stripFields(records[i].Data, sensitive)
		}
	}

	protoRecords := make([]*recordv1.Record, 0, len(records))
	for _, r := range records {
		protoRecords = append(protoRecords, recordToProto(r))
	}

	return &recordv1.ListRecordsResponse{
		Records:    protoRecords,
		TotalCount: int32(count),
	}, nil
}

func (s *RecordService) stripSensitive(ctx context.Context, organizationID uuid.UUID, entityDefID uuid.UUID, record store.Record) store.Record {
	fields, err := s.entityClient.ListFields(ctx, organizationID, entityDefID)
	if err != nil {
		s.logger.Warn("failed to load fields for sensitivity stripping", "entity", entityDefID, "error", err)
		return record
	}
	stripFields(record.Data, sensitiveFieldNames(fields))
	return record
}

func sensitiveFieldNames(fields []*entityv1.FieldDefinition) []string {
	var result []string
	for _, f := range fields {
		if f.GetIsSensitive() {
			result = append(result, f.GetName())
		}
	}
	return result
}

func stripFields(data map[string]any, sensitive []string) {
	if len(data) == 0 || len(sensitive) == 0 {
		return
	}
	for _, name := range sensitive {
		delete(data, name)
	}
}

func (s *RecordService) publishEvent(ctx context.Context, event DomainEvent) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.Publish(ctx, event); err != nil {
		s.logger.Warn("failed to publish audit event", "type", event.Type, "error", err)
	}
}
