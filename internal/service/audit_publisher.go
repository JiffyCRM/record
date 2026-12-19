package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/JiffyCRM/record/internal/audit"
)

// auditAppender is the slice of the log client the publisher needs.
type auditAppender interface {
	// Append records one entry. Output: error when log is unavailable.
	Append(ctx context.Context, entry audit.Entry) error
}

// logPublisher adapts record domain events to log AppendLog calls.
type logPublisher struct {
	client auditAppender
	logger *slog.Logger
}

// NewLogPublisher builds an EventPublisher backed by log.
// Input: a log client (nil yields the no-op publisher) and a logger.
// Output: the publisher to inject into New.
func NewLogPublisher(client auditAppender, logger *slog.Logger) EventPublisher {
	if client == nil {
		return nopPublisher{}
	}
	return &logPublisher{client: client, logger: logger}
}

// Publish queues an asynchronous best-effort append to log and returns
// immediately; failures are logged in the background and never surface
// to the already-completed record action.
// Input: request context (detached for the write) and the domain event.
// Output: always nil (unknown event types are logged and dropped).
func (p *logPublisher) Publish(ctx context.Context, event DomainEvent) error {
	entry, ok := auditEntryFromEvent(event)
	if !ok {
		p.logger.Warn("unknown domain event type for audit log", "type", event.Type)
		return nil
	}
	go func() {
		callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := p.client.Append(callCtx, entry); err != nil {
			p.logger.Warn("append audit log failed", "event_type", entry.EventType, "error", err)
		}
	}()
	return nil
}

// auditEntryFromEvent maps a record domain event to a log entry.
// Only IDs and the is_agentic flag are forwarded: event.Data may contain
// sensitive field values and is deliberately dropped, as is the event
// timestamp (log assigns its own DB timestamp).
// Input: the domain event. Output: the audit entry and whether it mapped.
func auditEntryFromEvent(event DomainEvent) (audit.Entry, bool) {
	var eventType string
	switch event.Type {
	case "record.created":
		eventType = "create-record"
	case "record.updated":
		eventType = "update-record"
	case "record.deleted":
		eventType = "delete-record"
	default:
		return audit.Entry{}, false
	}
	return audit.Entry{
		OrganizationID: event.OrganizationID,
		ActorID:        event.ActorID,
		EventType:      eventType,
		EntityIDs:      []uuid.UUID{event.EntityDefinitionID},
		RecordIDs:      []uuid.UUID{event.RecordID},
		IsAgentic:      event.IsAgentic,
	}, true
}
