package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	entityv1 "github.com/JiffyCRM/entity/api/entity/v1"
	recordv1 "github.com/JiffyCRM/record/api/record/v1"
	"github.com/JiffyCRM/record/internal/permission"
)

// System column metadata for the frontend metadata RPCs.
var systemFieldMeta = []struct {
	name        string
	displayName string
	fieldType   string
	operators   []string
}{
	{"id", "ID", "uuid", []string{"eq", "neq", "in", "is_null", "is_not_null"}},
	{"created_at", "Created At", "datetime", []string{"eq", "neq", "gt", "gte", "lt", "lte", "in", "is_null", "is_not_null"}},
	{"updated_at", "Updated At", "datetime", []string{"eq", "neq", "gt", "gte", "lt", "lte", "in", "is_null", "is_not_null"}},
	{"owner_id", "Owner", "uuid", []string{"eq", "neq", "in", "is_null", "is_not_null"}},
	{"creator_id", "Creator", "uuid", []string{"eq", "neq", "in", "is_null", "is_not_null"}},
	{"entity_definition_id", "Entity Definition", "uuid", []string{"eq", "neq", "in", "is_null", "is_not_null"}},
}

func fieldTypeFromEntityProto(ft entityv1.FieldType) string {
	switch ft {
	case entityv1.FieldType_FIELD_TYPE_TEXT:
		return "text"
	case entityv1.FieldType_FIELD_TYPE_NUMBER:
		return "number"
	case entityv1.FieldType_FIELD_TYPE_ENUM:
		return "enum"
	case entityv1.FieldType_FIELD_TYPE_BOOLEAN:
		return "boolean"
	case entityv1.FieldType_FIELD_TYPE_DATE:
		return "date"
	case entityv1.FieldType_FIELD_TYPE_DATETIME:
		return "datetime"
	case entityv1.FieldType_FIELD_TYPE_REFERENCE:
		return "reference"
	case entityv1.FieldType_FIELD_TYPE_EMAIL:
		return "email"
	case entityv1.FieldType_FIELD_TYPE_PHONE:
		return "phone"
	case entityv1.FieldType_FIELD_TYPE_URL:
		return "url"
	default:
		return "text"
	}
}

func (s *RecordService) ListFilterableFields(ctx context.Context, req *recordv1.ListFilterableFieldsRequest) (*recordv1.ListFilterableFieldsResponse, error) {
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

	resp := &recordv1.ListFilterableFieldsResponse{
		Fields: make([]*recordv1.FilterableField, 0, len(fb.FilterableFields())),
	}

	for _, info := range fb.FilterableFields() {
		// System columns are appended below from systemFieldMeta with
		// UI-facing types, names, and operators. The builder includes them
		// only so filter evaluation can resolve them; listing them here as
		// well would duplicate every system column in the response.
		if info.IsSystem {
			continue
		}
		ff := &recordv1.FilterableField{
			Name:        info.Name,
			DisplayName: displayNameFor(info.Name, fields),
			FieldType:   info.FieldType,
			Operators:   info.AllowedOps,
			IsSensitive: info.IsSensitive,
		}
		if info.FieldType == "enum" {
			if f := fieldByName(fields, info.Name); f != nil {
				ff.EnumOptions = f.GetEnumOptions()
			}
		}
		resp.Fields = append(resp.Fields, ff)
	}

	// Append system columns (not from entity field defs).
	for _, sm := range systemFieldMeta {
		resp.Fields = append(resp.Fields, &recordv1.FilterableField{
			Name:        sm.name,
			DisplayName: sm.displayName,
			FieldType:   sm.fieldType,
			Operators:   sm.operators,
		})
	}

	return resp, nil
}

func (s *RecordService) ListSortableFields(ctx context.Context, req *recordv1.ListSortableFieldsRequest) (*recordv1.ListSortableFieldsResponse, error) {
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

	resp := &recordv1.ListSortableFieldsResponse{
		Fields: make([]*recordv1.SortableField, 0, len(fb.SortableFields())),
	}

	for _, info := range fb.SortableFields() {
		resp.Fields = append(resp.Fields, &recordv1.SortableField{
			Name:        info.Name,
			DisplayName: displayNameFor(info.Name, fields),
			FieldType:   info.FieldType,
		})
	}

	return resp, nil
}

func displayNameFor(fieldName string, fields []*entityv1.FieldDefinition) string {
	if f := fieldByName(fields, fieldName); f != nil {
		return f.GetDisplayName()
	}
	// System columns - humanize the name.
	switch fieldName {
	case "id":
		return "ID"
	case "created_at":
		return "Created At"
	case "updated_at":
		return "Updated At"
	case "owner_id":
		return "Owner"
	case "creator_id":
		return "Creator"
	case "entity_definition_id":
		return "Entity Definition"
	default:
		return fieldName
	}
}

func fieldByName(fields []*entityv1.FieldDefinition, name string) *entityv1.FieldDefinition {
	for _, f := range fields {
		if f.GetName() == name {
			return f
		}
	}
	return nil
}

func parseUUIDField(field, raw string) (uuid.UUID, error) {
	if raw == "" {
		return uuid.Nil, fmt.Errorf("%s is required", field)
	}
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid %s", field)
	}
	return parsed, nil
}
