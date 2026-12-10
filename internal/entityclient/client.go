package entityclient

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	entityv1 "github.com/JiffyCRM/entity/api/entity/v1"
)

const requestTimeout = 5 * time.Second

// Client wraps the entity-service gRPC client used by record-service.
// It is responsible for:
//   - Resolving an entity name (slug) to its entity_definition_id.
//   - Fetching field definitions for an entity (for validation, sensitivity,
//     and filter/sort metadata).
type Client struct {
	conn   *grpc.ClientConn
	client entityv1.EntityServiceClient
}

func New(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("create entity client: %w", err)
	}
	return &Client{
		conn:   conn,
		client: entityv1.NewEntityServiceClient(conn),
	}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

// outgoingCtx derives a timeout context that forwards the caller's incoming
// metadata (x-user-id) as outgoing metadata; incoming metadata is not sent
// on outgoing calls automatically, and entity-service requires it.
func outgoingCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	callCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		callCtx = metadata.NewOutgoingContext(callCtx, md)
	}
	return callCtx, cancel
}

// ResolveEntityID returns the entity_definition_id for the given entity.
// If entityID is non-empty it is returned as-is (canonical path).
// If entityName is provided instead, it is resolved via ListEntities by slug.
func (c *Client) ResolveEntityID(ctx context.Context, organizationID uuid.UUID, entityID, entityName string) (uuid.UUID, error) {
	if entityID != "" {
		parsed, err := uuid.Parse(entityID)
		if err != nil {
			return uuid.Nil, fmt.Errorf("invalid entity_definition_id: %w", err)
		}
		return parsed, nil
	}

	if entityName == "" {
		return uuid.Nil, fmt.Errorf("entity_definition_id or entity_name is required")
	}

	listCtx, cancel := outgoingCtx(ctx)
	defer cancel()

	resp, err := c.client.ListEntities(listCtx, &entityv1.ListEntitiesRequest{
		OrganizationId: organizationID.String(),
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("list entities: %w", err)
	}

	for _, e := range resp.GetEntities() {
		if e.GetName() == entityName {
			return uuid.Parse(e.GetId())
		}
	}

	return uuid.Nil, fmt.Errorf("entity %q not found in organization %s", entityName, organizationID)
}

// ListFields fetches all field definitions for an entity, ordered by sort_order.
func (c *Client) ListFields(ctx context.Context, organizationID, entityID uuid.UUID) ([]*entityv1.FieldDefinition, error) {
	listCtx, cancel := outgoingCtx(ctx)
	defer cancel()

	resp, err := c.client.ListFields(listCtx, &entityv1.ListFieldsRequest{
		OrganizationId: organizationID.String(),
		EntityId:       entityID.String(),
	})
	if err != nil {
		return nil, fmt.Errorf("list fields: %w", err)
	}

	fields := make([]*entityv1.FieldDefinition, 0, len(resp.GetFields()))
	for _, f := range resp.GetFields() {
		fields = append(fields, f)
	}
	return fields, nil
}
