package service

import (
	"fmt"

	"github.com/google/uuid"
	entityv1 "github.com/JiffyCRM/entity/api/entity/v1"
	recordv1 "github.com/JiffyCRM/record/api/record/v1"
)

// ValidationResult holds the cleaned write payload.
type ValidationResult struct {
	Data    map[string]any
	OwnerID uuid.UUID
}

// ValidateCreateData checks the CreateRecordRequest data against field definitions.
func ValidateCreateData(req *recordv1.CreateRecordRequest, fields []*entityv1.FieldDefinition) (ValidationResult, error) {
	fieldMap := make(map[string]*entityv1.FieldDefinition, len(fields))
	for _, f := range fields {
		fieldMap[f.GetName()] = f
	}

	data := structToMap(req.GetData())

	// All keys in data must be defined fields.
	for key := range data {
		if _, ok := fieldMap[key]; !ok {
			return ValidationResult{}, fmt.Errorf("field %q is not defined on this entity", key)
		}
	}

	// Required fields must be present.
	for _, f := range fields {
		if f.GetIsRequired() {
			if _, present := data[f.GetName()]; !present {
				return ValidationResult{}, fmt.Errorf("required field %q is missing", f.GetName())
			}
		}
	}

	if err := coerceTypes(data, fieldMap); err != nil {
		return ValidationResult{}, err
	}

	ownerID := uuid.Nil
	if req.OwnerId != nil && *req.OwnerId != "" {
		parsed, err := uuid.Parse(*req.OwnerId)
		if err != nil {
			return ValidationResult{}, fmt.Errorf("invalid owner_id: %w", err)
		}
		ownerID = parsed
	}

	return ValidationResult{Data: data, OwnerID: ownerID}, nil
}

// ValidateUpdateData checks the UpdateRecordRequest data against field definitions.
// Only keys present in data are validated (partial update).
func ValidateUpdateData(req *recordv1.UpdateRecordRequest, fields []*entityv1.FieldDefinition) (map[string]any, *uuid.UUID, error) {
	fieldMap := make(map[string]*entityv1.FieldDefinition, len(fields))
	for _, f := range fields {
		fieldMap[f.GetName()] = f
	}

	data := structToMap(req.GetData())

	for key := range data {
		if _, ok := fieldMap[key]; !ok {
			return nil, nil, fmt.Errorf("field %q is not defined on this entity", key)
		}
	}

	if err := coerceTypes(data, fieldMap); err != nil {
		return nil, nil, err
	}

	var ownerID *uuid.UUID
	if req.OwnerId != nil && *req.OwnerId != "" {
		parsed, err := uuid.Parse(*req.OwnerId)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid owner_id: %w", err)
		}
		ownerID = &parsed
	}

	return data, ownerID, nil
}

// coerceTypes ensures each value matches its field's expected Go type.
// JSON numbers arrive as float64, booleans as bool, strings as string.
func coerceTypes(data map[string]any, fieldMap map[string]*entityv1.FieldDefinition) error {
	for key, value := range data {
		if value == nil {
			continue // null is allowed for optional fields
		}
		f, ok := fieldMap[key]
		if !ok {
			continue
		}
		ft := fieldTypeFromProto(f.GetFieldType())
		switch ft {
		case "number":
			switch value.(type) {
			case float64, float32, int, int64:
				// ok
			default:
				return fmt.Errorf("field %q expects a number, got %T", key, value)
			}
		case "boolean":
			if _, ok := value.(bool); !ok {
				return fmt.Errorf("field %q expects a boolean, got %T", key, value)
			}
		case "text", "enum", "email", "phone", "url", "reference":
			if _, ok := value.(string); !ok {
				return fmt.Errorf("field %q expects a string, got %T", key, value)
			}
		case "date", "datetime":
			if _, ok := value.(string); !ok {
				return fmt.Errorf("field %q expects a date/time string, got %T", key, value)
			}
		}
	}
	return nil
}
