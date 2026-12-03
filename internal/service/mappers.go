package service

import (
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	recordv1 "github.com/JiffyCRM/record/api/record/v1"
	"github.com/JiffyCRM/record/internal/store"
)

func newServiceID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

func recordToProto(r store.Record) *recordv1.Record {
	return &recordv1.Record{
		Id:                 r.ID.String(),
		OrganizationId:     r.OrganizationID.String(),
		EntityDefinitionId: r.EntityDefinitionID.String(),
		Data:               toProtoStruct(r.Data),
		OwnerId:            r.OwnerID.String(),
		CreatorId:          r.CreatorID.String(),
		CreatedAt:          timestamppb.New(r.CreatedAt),
		UpdatedAt:          timestamppb.New(r.UpdatedAt),
	}
}

func protoToCreateInput(req *recordv1.CreateRecordRequest, creatorID uuid.UUID, entityDefID uuid.UUID, orgID uuid.UUID) store.CreateRecordInput {
	return store.CreateRecordInput{
		ID:                 newServiceID(),
		OrganizationID:     orgID,
		EntityDefinitionID: entityDefID,
		Data:               structToMap(req.GetData()),
		OwnerID:            creatorID,
		CreatorID:          creatorID,
	}
}

func protoToUpdateInput(req *recordv1.UpdateRecordRequest) store.UpdateRecordInput {
	input := store.UpdateRecordInput{
		Data: structToMap(req.GetData()),
	}
	if req.OwnerId != nil && *req.OwnerId != "" {
		if parsed, err := uuid.Parse(*req.OwnerId); err == nil {
			input.OwnerID = &parsed
		}
	}
	return input
}

func toProtoStruct(data map[string]any) *structpb.Struct {
	fields := make(map[string]*structpb.Value, len(data))
	for k, v := range data {
		fields[k] = toProtoValue(v)
	}
	return &structpb.Struct{Fields: fields}
}

func toProtoValue(v any) *structpb.Value {
	switch val := v.(type) {
	case string:
		return structpb.NewStringValue(val)
	case float64:
		return structpb.NewNumberValue(val)
	case float32:
		return structpb.NewNumberValue(float64(val))
	case int:
		return structpb.NewNumberValue(float64(val))
	case int64:
		return structpb.NewNumberValue(float64(val))
	case bool:
		return structpb.NewBoolValue(val)
	case nil:
		return structpb.NewNullValue()
	default:
		return structpb.NewStringValue(toString(v))
	}
}

func structToMap(s *structpb.Struct) map[string]any {
	if s == nil {
		return map[string]any{}
	}
	m := make(map[string]any, len(s.Fields))
	for k, v := range s.Fields {
		m[k] = valueToAny(v)
	}
	return m
}

func valueToAny(v *structpb.Value) any {
	if v == nil {
		return nil
	}
	switch v.Kind.(type) {
	case *structpb.Value_StringValue:
		return v.GetStringValue()
	case *structpb.Value_NumberValue:
		return v.GetNumberValue()
	case *structpb.Value_BoolValue:
		return v.GetBoolValue()
	case *structpb.Value_NullValue:
		return nil
	case *structpb.Value_StructValue:
		m := make(map[string]any, len(v.GetStructValue().Fields))
		for k, val := range v.GetStructValue().Fields {
			m[k] = valueToAny(val)
		}
		return m
	case *structpb.Value_ListValue:
		list := make([]any, 0, len(v.GetListValue().Values))
		for _, val := range v.GetListValue().Values {
			list = append(list, valueToAny(val))
		}
		return list
	default:
		return nil
	}
}

func toString(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case []byte:
		return string(val)
	default:
		return ""
	}
}

var _ = time.Time{}
