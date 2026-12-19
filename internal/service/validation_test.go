package service

import (
	"testing"

	entityv1 "github.com/JiffyCRM/entity/api/entity/v1"
	recordv1 "github.com/JiffyCRM/record/api/record/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func testFieldDefs() []*entityv1.FieldDefinition {
	return []*entityv1.FieldDefinition{
		{Name: "name", FieldType: entityv1.FieldType_FIELD_TYPE_TEXT, IsRequired: true},
		{Name: "status", FieldType: entityv1.FieldType_FIELD_TYPE_ENUM, IsRequired: false, EnumOptions: []string{"new", "qualified"}},
		{Name: "value", FieldType: entityv1.FieldType_FIELD_TYPE_NUMBER, IsRequired: false},
		{Name: "active", FieldType: entityv1.FieldType_FIELD_TYPE_BOOLEAN, IsRequired: false},
		{Name: "email", FieldType: entityv1.FieldType_FIELD_TYPE_EMAIL, IsRequired: false, IsSensitive: true},
		{Name: "phone", FieldType: entityv1.FieldType_FIELD_TYPE_PHONE, IsRequired: false, IsSensitive: true},
	}
}

func structMapTyped(m map[string]any) *structpb.Struct {
	fields := make(map[string]*structpb.Value, len(m))
	for k, v := range m {
		switch val := v.(type) {
		case string:
			fields[k] = structpb.NewStringValue(val)
		case float64:
			fields[k] = structpb.NewNumberValue(val)
		case bool:
			fields[k] = structpb.NewBoolValue(val)
		case nil:
			fields[k] = structpb.NewNullValue()
		default:
			fields[k] = structpb.NewStringValue("")
		}
	}
	return &structpb.Struct{Fields: fields}
}

func TestValidateCreateData_Success(t *testing.T) {
	fields := testFieldDefs()

	req := &recordv1.CreateRecordRequest{
		Data: structMapTyped(map[string]any{
			"name":   "Acme Corp",
			"status": "qualified",
			"value":  10000.0,
			"active": true,
			"email":  "hello@acme.example",
		}),
	}

	result, err := ValidateCreateData(req, fields)
	require.NoError(t, err)
	assert.Equal(t, "Acme Corp", result.Data["name"])
	assert.Equal(t, float64(10000), result.Data["value"])
	assert.Equal(t, true, result.Data["active"])
}

func TestValidateCreateData_MissingRequired(t *testing.T) {
	fields := testFieldDefs()

	req := &recordv1.CreateRecordRequest{
		Data: structMapTyped(map[string]any{
			"status": "qualified",
		}),
	}

	_, err := ValidateCreateData(req, fields)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "required field")
}

func TestValidateCreateData_UndefinedField(t *testing.T) {
	fields := testFieldDefs()

	req := &recordv1.CreateRecordRequest{
		Data: structMapTyped(map[string]any{
			"name":  "Acme",
			"bogus": "not a field",
		}),
	}

	_, err := ValidateCreateData(req, fields)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not defined")
}

func TestValidateCreateData_WrongType(t *testing.T) {
	fields := testFieldDefs()

	req := &recordv1.CreateRecordRequest{
		Data: structMapTyped(map[string]any{
			"name":  "Acme",
			"value": "not a number",
		}),
	}

	_, err := ValidateCreateData(req, fields)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expects a number")
}

func TestValidateUpdateData_Partial(t *testing.T) {
	fields := testFieldDefs()

	req := &recordv1.UpdateRecordRequest{
		Data: structMapTyped(map[string]any{
			"status": "qualified",
		}),
	}

	data, ownerID, err := ValidateUpdateData(req, fields)
	require.NoError(t, err)
	assert.Equal(t, "qualified", data["status"])
	assert.Nil(t, ownerID)
	assert.Len(t, data, 1)
}

func TestValidateUpdateData_EmptyData(t *testing.T) {
	fields := testFieldDefs()

	req := &recordv1.UpdateRecordRequest{}

	data, ownerID, err := ValidateUpdateData(req, fields)
	require.NoError(t, err)
	assert.Empty(t, data)
	assert.Nil(t, ownerID)
}

func TestStructToMapRoundTrip(t *testing.T) {
	original := map[string]any{
		"name":   "Acme",
		"value":  42.0,
		"active": true,
		"email":  nil,
	}

	s := structMapTyped(original)
	back := structToMap(s)

	assert.Equal(t, "Acme", back["name"])
	assert.Equal(t, float64(42), back["value"])
	assert.Equal(t, true, back["active"])
	assert.Nil(t, back["email"])
}
