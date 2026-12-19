package audit

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	logv1 "github.com/JiffyCRM/record/api/log/v1"
)

const requestTimeout = 5 * time.Second

// Entry is one audit append request to the log service.
type Entry struct {
	OrganizationID uuid.UUID
	ActorID        uuid.UUID
	EventType      string
	EntityIDs      []uuid.UUID
	RecordIDs      []uuid.UUID
	FieldIDs       []uuid.UUID
	RoleIDs        []uuid.UUID
	TargetUserIDs  []uuid.UUID
	IsAgentic      bool
}

// Client is a log AppendLog client.
type Client struct {
	conn   *grpc.ClientConn
	client logv1.LogClient
}

// New dials log at addr without blocking.
// Input: log gRPC address (host:port).
// Output: a ready Client, or an error when the target cannot be constructed.
func New(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("create log client: %w", err)
	}
	return &Client{
		conn:   conn,
		client: logv1.NewLogClient(conn),
	}, nil
}

// Close releases the underlying gRPC connection.
// Output: the connection close error, if any.
func (c *Client) Close() error {
	return c.conn.Close()
}

// Append sends one entry to log, attaching the actor as x-user-id.
// Input: entry with actor as the originating user.
// Output: wrapped log RPC error, if any.
func (c *Client) Append(ctx context.Context, entry Entry) error {
	callCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	callCtx = metadata.NewOutgoingContext(callCtx, metadata.Pairs("x-user-id", entry.ActorID.String()))

	_, err := c.client.AppendLog(callCtx, &logv1.AppendLogRequest{
		OrganizationId: entry.OrganizationID.String(),
		ActorId:        entry.ActorID.String(),
		EventType:      entry.EventType,
		EntityIds:      uuidStrings(entry.EntityIDs),
		RecordIds:      uuidStrings(entry.RecordIDs),
		FieldIds:       uuidStrings(entry.FieldIDs),
		RoleIds:        uuidStrings(entry.RoleIDs),
		TargetUserIds:  uuidStrings(entry.TargetUserIDs),
		IsAgentic:      entry.IsAgentic,
	})
	if err != nil {
		return fmt.Errorf("log AppendLog: %w", err)
	}
	return nil
}

// uuidStrings renders UUIDs as strings for repeated proto fields.
// Input: parsed UUIDs. Output: string slice (nil when empty).
func uuidStrings(ids []uuid.UUID) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}
