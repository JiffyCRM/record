package service

import (
	"testing"

	"github.com/google/uuid"
	entityv1 "github.com/JiffyCRM/entity/api/entity/v1"
	recordv1 "github.com/JiffyCRM/record/api/record/v1"
	"google.golang.org/protobuf/types/known/structpb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testFields() []*entityv1.FieldDefinition {
	return []*entityv1.FieldDefinition{
		{Name: "name", FieldType: entityv1.FieldType_FIELD_TYPE_TEXT, IsSensitive: false},
		{Name: "status", FieldType: entityv1.FieldType_FIELD_TYPE_ENUM, IsSensitive: false, EnumOptions: []string{"new", "qualified"}},
		{Name: "value", FieldType: entityv1.FieldType_FIELD_TYPE_NUMBER, IsSensitive: false},
		{Name: "phone", FieldType: entityv1.FieldType_FIELD_TYPE_PHONE, IsSensitive: true},
		{Name: "email", FieldType: entityv1.FieldType_FIELD_TYPE_EMAIL, IsSensitive: true},
		{Name: "active", FieldType: entityv1.FieldType_FIELD_TYPE_BOOLEAN, IsSensitive: false},
		{Name: "created_at", FieldType: entityv1.FieldType_FIELD_TYPE_DATETIME, IsSensitive: false},
	}
}

func TestFilterBuilder_IsFilterable(t *testing.T) {
	fb := NewFilterBuilder(testFields())

	assert.True(t, fb.IsFilterable("name"))
	assert.True(t, fb.IsFilterable("status"))
	assert.True(t, fb.IsFilterable("id"))           // system column
	assert.True(t, fb.IsFilterable("created_at"))   // system column
	assert.False(t, fb.IsFilterable("nonexistent"))
	assert.False(t, fb.IsFilterable("organization_id")) // not exposed as filterable (it's the scope)
}

func TestFilterBuilder_IsSortable(t *testing.T) {
	fb := NewFilterBuilder(testFields())

	assert.True(t, fb.IsSortable("name"))
	assert.True(t, fb.IsSortable("id"))
	assert.True(t, fb.IsSortable("created_at"))
	assert.False(t, fb.IsSortable("nonexistent"))
}

func TestFilterBuilder_SensitiveFields(t *testing.T) {
	fb := NewFilterBuilder(testFields())

	sensitive := fb.SensitiveFields()
	assert.ElementsMatch(t, []string{"email", "phone"}, sensitive)
}

func TestFilterBuilder_BuildWhere_Ordered(t *testing.T) {
	fb := NewFilterBuilder(testFields())

	// eq on text field
	where, args, err := fb.BuildWhere([]*recordv1.Filter{
		{Field: "name", Op: "eq", Value: structpb.NewStringValue("Acme")},
	})
	require.NoError(t, err)
	assert.Contains(t, where, "data->>'name'")
	assert.Equal(t, []any{"Acme"}, args)

	// gte on number field (cast)
	where, args, err = fb.BuildWhere([]*recordv1.Filter{
		{Field: "value", Op: "gte", Value: structpb.NewNumberValue(1000)},
	})
	require.NoError(t, err)
	assert.Contains(t, where, "(data->>'value')::numeric")
	assert.Equal(t, []any{float64(1000)}, args)

	// is_null on a field
	where, args, err = fb.BuildWhere([]*recordv1.Filter{
		{Field: "phone", Op: "is_null"},
	})
	require.NoError(t, err)
	assert.Equal(t, "data->>'phone' IS NULL", where)
	assert.Empty(t, args)

	// is_not_null
	where, args, err = fb.BuildWhere([]*recordv1.Filter{
		{Field: "phone", Op: "is_not_null"},
	})
	require.NoError(t, err)
	assert.Equal(t, "data->>'phone' IS NOT NULL", where)
	assert.Empty(t, args)

	// in operator
	where, args, err = fb.BuildWhere([]*recordv1.Filter{
		{Field: "status", Op: "in", Value: structpb.NewListValue(&structpb.ListValue{
			Values: []*structpb.Value{
				structpb.NewStringValue("new"),
				structpb.NewStringValue("qualified"),
			},
		})},
	})
	require.NoError(t, err)
	assert.Contains(t, where, "IN (")
	assert.Len(t, args, 2)

	// Multiple filters are ANDed in order
	where, args, err = fb.BuildWhere([]*recordv1.Filter{
		{Field: "status", Op: "eq", Value: structpb.NewStringValue("qualified")},
		{Field: "name", Op: "ilike", Value: structpb.NewStringValue("%acme%")},
		{Field: "value", Op: "gte", Value: structpb.NewNumberValue(10000)},
	})
	require.NoError(t, err)
	assert.Contains(t, where, "data->>'status' = $1")
	assert.Contains(t, where, "data->>'name' ILIKE $2")
	assert.Contains(t, where, "(data->>'value')::numeric >= $3")
	assert.Equal(t, []any{"qualified", "%acme%", float64(10000)}, args)
}

func TestFilterBuilder_BuildWhere_Errors(t *testing.T) {
	fb := NewFilterBuilder(testFields())

	// Unknown field
	_, _, err := fb.BuildWhere([]*recordv1.Filter{
		{Field: "nonexistent", Op: "eq", Value: structpb.NewStringValue("x")},
	})
	assert.Error(t, err)

	// Disallowed operator for field type (gt on text)
	_, _, err = fb.BuildWhere([]*recordv1.Filter{
		{Field: "name", Op: "gt", Value: structpb.NewStringValue("x")},
	})
	assert.Error(t, err)

	// Wrong value type (in requires a list)
	_, _, err = fb.BuildWhere([]*recordv1.Filter{
		{Field: "status", Op: "in", Value: structpb.NewStringValue("new")},
	})
	assert.Error(t, err)
}

func TestFilterBuilder_BuildOrderBy(t *testing.T) {
	fb := NewFilterBuilder(testFields())

	orderBy, err := fb.BuildOrderBy([]*recordv1.Sort{
		{Field: "value", Direction: "desc"},
		{Field: "created_at", Direction: "asc"},
	})
	require.NoError(t, err)
	assert.Contains(t, orderBy, "(data->>'value')::numeric desc")
	assert.Contains(t, orderBy, "created_at asc")

	// Default direction is asc
	orderBy, err = fb.BuildOrderBy([]*recordv1.Sort{
		{Field: "name"},
	})
	require.NoError(t, err)
	assert.Contains(t, orderBy, "data->>'name' asc")

	// Unknown field
	_, err = fb.BuildOrderBy([]*recordv1.Sort{
		{Field: "nonexistent"},
	})
	assert.Error(t, err)

	// Invalid direction
	_, err = fb.BuildOrderBy([]*recordv1.Sort{
		{Field: "name", Direction: "sideways"},
	})
	assert.Error(t, err)
}

func TestFilterBuilder_SystemColumnWhere(t *testing.T) {
	fb := NewFilterBuilder(testFields())

	// UUID system column comparison
	where, args, err := fb.BuildWhere([]*recordv1.Filter{
		{Field: "id", Op: "eq", Value: structpb.NewStringValue(uuid.New().String())},
	})
	require.NoError(t, err)
	assert.Equal(t, "id = $1", where)
	assert.Len(t, args, 1)

	// Timestamptz system column comparison
	where, args, err = fb.BuildWhere([]*recordv1.Filter{
		{Field: "created_at", Op: "gte", Value: structpb.NewStringValue("2024-01-01T00:00:00Z")},
	})
	require.NoError(t, err)
	assert.Equal(t, "created_at >= $1", where)
	assert.Len(t, args, 1)
}
