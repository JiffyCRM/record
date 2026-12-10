package permission

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	membershipv1 "github.com/JiffyCRM/membership/api/membership/v1"
)

const requestTimeout = 5 * time.Second

type Client struct {
	conn   *grpc.ClientConn
	client membershipv1.MembershipServiceClient
}

func New(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("create membership client: %w", err)
	}
	return &Client{
		conn:   conn,
		client: membershipv1.NewMembershipServiceClient(conn),
	}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) CheckPermission(ctx context.Context, organizationID, internalID uuid.UUID, code string) (bool, error) {
	callCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	// membership requires x-user-id metadata; incoming metadata is not
	// sent on outgoing calls automatically, so attach it explicitly.
	callCtx = metadata.NewOutgoingContext(callCtx, metadata.Pairs("x-user-id", internalID.String()))

	internalIDStr := internalID.String()
	resp, err := c.client.CheckPermission(callCtx, &membershipv1.CheckPermissionRequest{
		OrganizationId: organizationID.String(),
		InternalId:     &internalIDStr,
		Permission:     code,
	})
	if err != nil {
		return false, fmt.Errorf("membership CheckPermission: %w", err)
	}
	return resp.GetAllowed(), nil
}
