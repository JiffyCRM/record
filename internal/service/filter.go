package service

import (
	"fmt"
	"sort"
	"strings"

	entityv1 "github.com/JiffyCRM/entity/api/entity/v1"
	recordv1 "github.com/JiffyCRM/record/api/record/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

// System columns that are always filterable/sortable alongside JSONB data fields.
// organization_id is intentionally excluded — it is always the query scope, not a user filter.
var systemColumns = map[string]struct{}{
	"id":                   {},
	"entity_definition_id": {},
	"owner_id":             {},
	"creator_id":           {},
	"created_at":           {},
	"updated_at":           {},
}

// systemColumnType returns the Postgres type category for a system column.
func systemColumnType(field string) string {
	switch field {
	case "id", "organization_id", "entity_definition_id", "owner_id", "creator_id":
		return "uuid"
	case "created_at", "updated_at":
		return "timestamptz"
	default:
		return "text"
	}
}

// FieldInfo describes a field that may be used in filters or sort.
type FieldInfo struct {
	Name        string
	FieldType   string // text, number, enum, boolean, date, datetime, ...
	IsSystem    bool
	IsSensitive bool
	AllowedOps  []string
}

// FilterBuilder builds parameterized WHERE and ORDER BY SQL from Filter[] and Sort[].
// It only ever emits field names and operators from its whitelist; values are
// always parameterized, so raw user input never reaches SQL.
type FilterBuilder struct {
	fields map[string]FieldInfo
}

// NewFilterBuilder creates a builder from entity field definitions plus the
// fixed set of system columns.
func NewFilterBuilder(fields []*entityv1.FieldDefinition) *FilterBuilder {
	b := &FilterBuilder{fields: make(map[string]FieldInfo)}

	// System columns first.
	for name := range systemColumns {
		b.fields[name] = FieldInfo{
			Name:       name,
			FieldType:  systemColumnType(name),
			IsSystem:   true,
			AllowedOps: allowedOpsFor(systemColumnType(name)),
		}
	}

	// Entity data fields.
	for _, f := range fields {
		b.fields[f.GetName()] = FieldInfo{
			Name:        f.GetName(),
			FieldType:   fieldTypeFromProto(f.GetFieldType()),
			IsSystem:    false,
			IsSensitive: f.GetIsSensitive(),
			AllowedOps:  allowedOpsFor(fieldTypeFromProto(f.GetFieldType())),
		}
	}

	return b
}

// FilterableFields returns the sorted list of filterable field metadata.
func (b *FilterBuilder) FilterableFields() []FieldInfo {
	names := make([]string, 0, len(b.fields))
	for name := range b.fields {
		names = append(names, name)
	}
	sort.Strings(names)

	result := make([]FieldInfo, 0, len(names))
	for _, name := range names {
		result = append(result, b.fields[name])
	}
	return result
}

// SortableFields returns the sorted list of sortable field metadata.
func (b *FilterBuilder) SortableFields() []FieldInfo {
	// All filterable fields are sortable in v1.
	return b.FilterableFields()
}

// IsFilterable reports whether a field may be used in a filter.
func (b *FilterBuilder) IsFilterable(field string) bool {
	info, ok := b.fields[field]
	if !ok {
		return false
	}
	return len(info.AllowedOps) > 0
}

// IsSortable reports whether a field may be used in sort.
func (b *FilterBuilder) IsSortable(field string) bool {
	_, ok := b.fields[field]
	return ok
}

// BuildWhere builds a parameterized WHERE clause (excluding the org/entity
// conditions, which are added by the caller) from ordered filters.
//
// Returns the SQL fragment (with $N placeholders) and the args in order.
func (b *FilterBuilder) BuildWhere(filters []*recordv1.Filter) (string, []any, error) {
	if len(filters) == 0 {
		return "", nil, nil
	}

	conditions := make([]string, 0, len(filters))
	args := make([]any, 0, len(filters))
	argIdx := 1

	for _, f := range filters {
		fieldName := f.GetField()
		op := f.GetOp()

		info, ok := b.fields[fieldName]
		if !ok {
			return "", nil, fmt.Errorf("field %q is not filterable", fieldName)
		}

		if !opAllowed(info.AllowedOps, op) {
			return "", nil, fmt.Errorf("operator %q not allowed for field %q", op, fieldName)
		}

		cond, newArgs, err := buildCondition(fieldName, info.FieldType, op, f.GetValue(), &argIdx)
		if err != nil {
			return "", nil, err
		}

		conditions = append(conditions, cond)
		args = append(args, newArgs...)
		// argIdx is already advanced by buildCondition via *argIdx.
	}

	return strings.Join(conditions, " AND "), args, nil
}

// BuildOrderBy builds a parameterized ORDER BY clause from sort clauses.
func (b *FilterBuilder) BuildOrderBy(sortClauses []*recordv1.Sort) (string, error) {
	if len(sortClauses) == 0 {
		return "", nil
	}

	clauses := make([]string, 0, len(sortClauses))
	for _, s := range sortClauses {
		fieldName := s.GetField()
		direction := strings.ToLower(s.GetDirection())

		if _, ok := b.fields[fieldName]; !ok {
			return "", fmt.Errorf("field %q is not sortable", fieldName)
		}

		if direction != "asc" && direction != "desc" && direction != "" {
			return "", fmt.Errorf("invalid sort direction %q for field %q", direction, fieldName)
		}
		if direction == "" {
			direction = "asc"
		}

		// Order by the raw column expression; no user values here.
		expr := columnExpr(fieldName, b.fields[fieldName].FieldType)
		clauses = append(clauses, fmt.Sprintf("%s %s", expr, direction))
	}

	return strings.Join(clauses, ", "), nil
}

// SensitiveFields returns the names of fields marked is_sensitive.
func (b *FilterBuilder) SensitiveFields() []string {
	var result []string
	for name, info := range b.fields {
		if info.IsSensitive {
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return result
}

// ---------------------------------------------------------------------------
// internals
// ---------------------------------------------------------------------------

func allowedOpsFor(fieldType string) []string {
	switch fieldType {
	case "text", "enum", "email", "phone", "url":
		return []string{"eq", "neq", "ilike", "like", "in", "is_null", "is_not_null"}
	case "number", "date", "datetime":
		return []string{"eq", "neq", "gt", "gte", "lt", "lte", "in", "is_null", "is_not_null"}
	case "boolean":
		return []string{"eq", "neq", "in", "is_null", "is_not_null"}
	case "uuid":
		return []string{"eq", "neq", "in", "is_null", "is_not_null"}
	case "timestamptz":
		return []string{"eq", "neq", "gt", "gte", "lt", "lte", "in", "is_null", "is_not_null"}
	default:
		return []string{"eq", "neq", "is_null", "is_not_null"}
	}
}

func opAllowed(allowed []string, op string) bool {
	for _, a := range allowed {
		if a == op {
			return true
		}
	}
	return false
}

func buildCondition(field, fieldType, op string, value *structpb.Value, argIdx *int) (string, []any, error) {
	// Null checks don't use a value.
	if op == "is_null" || op == "is_not_null" {
		expr := columnExpr(field, fieldType)
		if op == "is_not_null" {
			return fmt.Sprintf("%s IS NOT NULL", expr), nil, nil
		}
		return fmt.Sprintf("%s IS NULL", expr), nil, nil
	}

	expr := columnExpr(field, fieldType)
	sqlOp := sqlOperator(op)

	switch op {
	case "in":
		list, ok := protoList(value)
		if !ok {
			return "", nil, fmt.Errorf("operator %q requires a list value", op)
		}
		if len(list) == 0 {
			return "1 = 0", nil, nil // empty IN matches nothing
		}
		placeholders := make([]string, len(list))
		args := make([]any, len(list))
		for i, v := range list {
			native, err := protoToNative(v)
			if err != nil {
				return "", nil, err
			}
			placeholders[i] = fmt.Sprintf("$%d", *argIdx)
			args[i] = native
			*argIdx++
		}
		return fmt.Sprintf("%s %s (%s)", expr, sqlOp, strings.Join(placeholders, ", ")), args, nil

	default:
		native, err := protoToNative(value)
		if err != nil {
			return "", nil, err
		}
		args := []any{native}
		cond := fmt.Sprintf("%s %s $%d", expr, sqlOp, *argIdx)
		*argIdx++
		return cond, args, nil
	}
}

// protoToNative extracts a native Go value from a protobuf Value.
func protoToNative(v *structpb.Value) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch v.Kind.(type) {
	case *structpb.Value_StringValue:
		return v.GetStringValue(), nil
	case *structpb.Value_NumberValue:
		return v.GetNumberValue(), nil
	case *structpb.Value_BoolValue:
		return v.GetBoolValue(), nil
	case *structpb.Value_NullValue:
		return nil, nil
	case *structpb.Value_StructValue:
		m := make(map[string]any, len(v.GetStructValue().Fields))
		for k, val := range v.GetStructValue().Fields {
			native, err := protoToNative(val)
			if err != nil {
				return nil, err
			}
			m[k] = native
		}
		return m, nil
	case *structpb.Value_ListValue:
		list := make([]any, 0, len(v.GetListValue().Values))
		for _, val := range v.GetListValue().Values {
			native, err := protoToNative(val)
			if err != nil {
				return nil, err
			}
			list = append(list, native)
		}
		return list, nil
	default:
		return nil, fmt.Errorf("unsupported protobuf value kind: %v", v.Kind)
	}
}

// protoList extracts a []*structpb.Value from a protobuf Value (ListValue kind).
func protoList(v *structpb.Value) ([]*structpb.Value, bool) {
	if v == nil {
		return nil, false
	}
	if lv, ok := v.Kind.(*structpb.Value_ListValue); ok {
		return lv.ListValue.Values, true
	}
	return nil, false
}

func columnExpr(field, fieldType string) string {
	if _, isSystem := systemColumns[field]; isSystem {
		return field // top-level column
	}
	// JSONB data field - cast by type for correct comparisons.
	switch fieldType {
	case "number":
		return fmt.Sprintf("(data->>'%s')::numeric", field)
	case "date":
		return fmt.Sprintf("(data->>'%s')::date", field)
	case "datetime":
		return fmt.Sprintf("(data->>'%s')::timestamptz", field)
	case "boolean":
		return fmt.Sprintf("(data->>'%s')::boolean", field)
	default:
		// text, enum, email, phone, url, reference, unknown -> text comparison
		return fmt.Sprintf("data->>'%s'", field)
	}
}

func sqlOperator(op string) string {
	switch op {
	case "eq":
		return "="
	case "neq":
		return "<>"
	case "gt":
		return ">"
	case "gte":
		return ">="
	case "lt":
		return "<"
	case "lte":
		return "<="
	case "ilike":
		return "ILIKE"
	case "like":
		return "LIKE"
	case "in":
		return "IN"
	default:
		return "="
	}
}

// rebasePlaceholders rewrites $N placeholders in sql to start at offset+1.
func rebasePlaceholders(sql string, offset int) string {
	result := make([]byte, 0, len(sql))
	i := 0
	for i < len(sql) {
		if sql[i] == '$' {
			j := i + 1
			numStr := ""
			for j < len(sql) && sql[j] >= '0' && sql[j] <= '9' {
				numStr += string(sql[j])
				j++
			}
			if numStr != "" {
				num := 0
				for _, c := range numStr {
					num = num*10 + int(c-'0')
				}
				num += offset
				result = append(result, '$')
				result = append(result, []byte(itoa(num))...)
				i = j
				continue
			}
		}
		result = append(result, sql[i])
		i++
	}
	return string(result)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf []byte
	for n > 0 {
		buf = append(buf, byte('0'+n%10))
		n /= 10
	}
	if neg {
		buf = append(buf, '-')
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf)
}

func fieldTypeFromProto(ft entityv1.FieldType) string {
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
		return "text" // reference stored as UUID/text in data
	case entityv1.FieldType_FIELD_TYPE_EMAIL:
		return "text"
	case entityv1.FieldType_FIELD_TYPE_PHONE:
		return "text"
	case entityv1.FieldType_FIELD_TYPE_URL:
		return "text"
	default:
		return "text"
	}
}
