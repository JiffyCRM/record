package service

import (
	"context"
	"time"

	mcpv1 "github.com/JiffyCRM/mcp-proto/api/mcp/v1"
	"github.com/JiffyCRM/record/internal/permission"
	recordv1 "github.com/JiffyCRM/record/api/record/v1"
)

// MCPDescribe advertises the record-service tools available to AI agents.
//
// Field descriptions come from entity-service (field_definition.description);
// this RPC only advertises agent-callable record CRUD tools with the
// appropriate JSON Schema input and permission codes.
func (s *RecordService) MCPDescribe(ctx context.Context, req *recordv1.MCPDescribeRequest) (*recordv1.MCPDescribeResponse, error) {
	_ = req // organization_id / user_id available for future per-agent filtering

	tools := []*mcpv1.ToolDefinition{
		{
			Name:                "CreateRecord",
			Description:         "Create a new CRM record for an entity (Account, Contact, Lead, Deal, Activity, Task, or custom). Field values follow the entity's field definitions from entity-service.",
			Schema:              `{"type":"object","properties":{"organization_id":{"type":"string","format":"uuid","description":"Tenant organization ID"},"entity_definition_id":{"type":"string","format":"uuid","description":"Canonical entity definition ID (UUID)"},"entity_name":{"type":"string","description":"Entity slug (e.g. 'account'), resolved server-side if entity_definition_id is omitted"},"data":{"type":"object","description":"Field values keyed by field name/slug"},"owner_id":{"type":"string","format":"uuid","description":"Optional owner internal_id; defaults to creator"},"strip_sensitive":{"type":"boolean","description":"Agent gateway sets true to strip sensitive fields; human UI leaves false/unset"}},"required":["organization_id","data"]}`,
			RequiresPermission:  true,
			PermissionCode:      permission.RecordCreate,
		},
		{
			Name:                "GetRecord",
			Description:         "Fetch a single CRM record by ID. Sensitive fields are stripped when strip_sensitive is true.",
			Schema:              `{"type":"object","properties":{"organization_id":{"type":"string","format":"uuid","description":"Tenant organization ID"},"record_id":{"type":"string","format":"uuid","description":"Record ID"},"strip_sensitive":{"type":"boolean","description":"Agent gateway sets true to strip sensitive fields"}},"required":["organization_id","record_id"]}`,
			RequiresPermission:  true,
			PermissionCode:      permission.RecordRead,
		},
		{
			Name:                "UpdateRecord",
			Description:         "Update a CRM record's field values and/or owner (partial update). Only provided fields are validated and written.",
			Schema:              `{"type":"object","properties":{"organization_id":{"type":"string","format":"uuid","description":"Tenant organization ID"},"record_id":{"type":"string","format":"uuid","description":"Record ID"},"data":{"type":"object","description":"Field values to update, keyed by field name/slug"},"owner_id":{"type":"string","format":"uuid","description":"Optional new owner internal_id"},"strip_sensitive":{"type":"boolean","description":"Agent gateway sets true to strip sensitive fields from the response"}},"required":["organization_id","record_id","data"]}`,
			RequiresPermission:  true,
			PermissionCode:      permission.RecordUpdate,
		},
		{
			Name:                "DeleteRecord",
			Description:         "Permanently delete a CRM record (hard delete, no restore).",
			Schema:              `{"type":"object","properties":{"organization_id":{"type":"string","format":"uuid","description":"Tenant organization ID"},"record_id":{"type":"string","format":"uuid","description":"Record ID"}},"required":["organization_id","record_id"]}`,
			RequiresPermission:  true,
			PermissionCode:      permission.RecordDelete,
		},
		{
			Name:                "ListRecords",
			Description:         "List CRM records with ordered filters, multi-field sort, and pagination in one request. Returns total_count for pagination controls.",
			Schema:              `{"type":"object","properties":{"organization_id":{"type":"string","format":"uuid","description":"Tenant organization ID"},"entity_definition_id":{"type":"string","format":"uuid","description":"Canonical entity definition ID (UUID)"},"entity_name":{"type":"string","description":"Entity slug (e.g. 'account'), resolved server-side"},"filters":{"type":"array","description":"Ordered filter conditions (ANDed). Each: {field, op, value}. Ops: eq, neq, gt, gte, lt, lte, ilike, like, in, is_null, is_not_null"},"sort":{"type":"array","description":"Multi-field sort. Each: {field, direction: 'asc'|'desc'}"},"limit":{"type":"integer","description":"Page size (mandatory)"},"offset":{"type":"integer","description":"Page offset (mandatory)"},"strip_sensitive":{"type":"boolean","description":"Agent gateway sets true to strip sensitive fields"}},"required":["organization_id","limit","offset"]}`,
			RequiresPermission:  true,
			PermissionCode:      permission.RecordRead,
		},
	}

	return &recordv1.MCPDescribeResponse{
		Tools:         tools,
		ServerVersion: "v0.1.0",
		GeneratedAt:   time.Now().UnixMilli(),
	}, nil
}

// Ensure RecordService implements the MCPDescribe RPC from the generated proto.
var _ recordv1.RecordServiceServer = (*RecordService)(nil)
