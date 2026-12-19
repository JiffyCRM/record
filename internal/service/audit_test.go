package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	entityv1 "github.com/JiffyCRM/entity/api/entity/v1"
	recordv1 "github.com/JiffyCRM/record/api/record/v1"
	"github.com/JiffyCRM/record/internal/audit"
	"github.com/JiffyCRM/record/internal/auth"
	"github.com/JiffyCRM/record/internal/store"
)

// fakeAppender records log appends for publisher tests.
type fakeAppender struct {
	mu       sync.Mutex
	entries  []audit.Entry
	attempts int
	err      error
}

// Append records the entry or returns the programmed error.
func (f *fakeAppender) Append(_ context.Context, entry audit.Entry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	if f.err != nil {
		return f.err
	}
	f.entries = append(f.entries, entry)
	return nil
}

// snapshot returns captured entries and attempt count.
func (f *fakeAppender) snapshot() ([]audit.Entry, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]audit.Entry, len(f.entries))
	copy(out, f.entries)
	return out, f.attempts
}

// waitForAppend polls until one append attempt is recorded.
func waitForAppend(t *testing.T, fake *fakeAppender) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, attempts := fake.snapshot(); attempts >= 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for audit append attempt")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// fakePublisher records domain events synchronously for handler tests.
type fakePublisher struct {
	mu     sync.Mutex
	events []DomainEvent
	fn     func(DomainEvent) error
}

// fakePublisherFunc adapts a callback into an EventPublisher.
func fakePublisherFunc(fn func(DomainEvent) error) EventPublisher {
	return &fakePublisher{fn: fn}
}

// Publish records the event and runs the optional callback.
func (f *fakePublisher) Publish(_ context.Context, event DomainEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, event)
	if f.fn != nil {
		return f.fn(event)
	}
	return nil
}

// snapshot returns captured events.
func (f *fakePublisher) snapshot() []DomainEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]DomainEvent, len(f.events))
	copy(out, f.events)
	return out
}

// fakePerm is a stub PermissionChecker.
type fakePerm struct{ allowed bool }

// CheckPermission returns the programmed result.
func (f *fakePerm) CheckPermission(_ context.Context, _, _ uuid.UUID, _ string) (bool, error) {
	return f.allowed, nil
}

// fakeEntityClient is a stub EntityClient with one optional text field.
type fakeEntityClient struct{ entityID uuid.UUID }

// ResolveEntityID returns the fixed entity ID.
func (f *fakeEntityClient) ResolveEntityID(_ context.Context, _ uuid.UUID, _, _ string) (uuid.UUID, error) {
	return f.entityID, nil
}

// ListFields returns one optional text field named "name".
func (f *fakeEntityClient) ListFields(_ context.Context, _, _ uuid.UUID) ([]*entityv1.FieldDefinition, error) {
	return []*entityv1.FieldDefinition{{Name: "name", FieldType: entityv1.FieldType_FIELD_TYPE_TEXT}}, nil
}

// fakeStore is a stub Store with programmable record operations.
type fakeStore struct {
	store.Store

	createFn func(context.Context, store.CreateRecordInput) (store.Record, error)
	getFn    func(context.Context, store.GetRecordInput) (store.Record, error)
	updateFn func(context.Context, store.UpdateRecordInput) (store.Record, error)
	deleteFn func(context.Context, store.DeleteRecordInput) error
}

// CreateRecord delegates to createFn.
func (f *fakeStore) CreateRecord(ctx context.Context, input store.CreateRecordInput) (store.Record, error) {
	if f.createFn != nil {
		return f.createFn(ctx, input)
	}
	return store.Record{}, store.ErrNotFound
}

// GetRecord delegates to getFn.
func (f *fakeStore) GetRecord(ctx context.Context, input store.GetRecordInput) (store.Record, error) {
	if f.getFn != nil {
		return f.getFn(ctx, input)
	}
	return store.Record{}, store.ErrNotFound
}

// UpdateRecord delegates to updateFn.
func (f *fakeStore) UpdateRecord(ctx context.Context, input store.UpdateRecordInput) (store.Record, error) {
	if f.updateFn != nil {
		return f.updateFn(ctx, input)
	}
	return store.Record{}, store.ErrNotFound
}

// DeleteRecord delegates to deleteFn.
func (f *fakeStore) DeleteRecord(ctx context.Context, input store.DeleteRecordInput) error {
	if f.deleteFn != nil {
		return f.deleteFn(ctx, input)
	}
	return store.ErrNotFound
}

func auditTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// contextForUser builds a context carrying userID through the auth interceptor.
func contextForUser(t *testing.T, userID uuid.UUID) context.Context {
	t.Helper()
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(auth.MetadataKey, userID.String()))
	var captured context.Context
	_, err := auth.UnaryServerInterceptor()(ctx, nil, &grpc.UnaryServerInfo{
		FullMethod: "/record.v1.RecordService/CreateRecord",
	}, func(ctx context.Context, _ any) (any, error) {
		captured = ctx
		return nil, nil
	})
	if err != nil {
		t.Fatalf("auth interceptor error = %v", err)
	}
	return captured
}

func TestLogPublisherForwardsEventIsAgentic(t *testing.T) {
	// The agent service sets is_agentic on the RPC request; handlers copy it
	// onto the domain event and the publisher forwards it.
	appender := &fakeAppender{}
	publisher := NewLogPublisher(appender, auditTestLogger())

	err := publisher.Publish(context.Background(), DomainEvent{
		Type:               "record.created",
		RecordID:           uuid.New(),
		OrganizationID:     uuid.New(),
		EntityDefinitionID: uuid.New(),
		ActorID:            uuid.New(),
		IsAgentic:          true,
	})
	if err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	waitForAppend(t, appender)
	entries, _ := appender.snapshot()
	if len(entries) != 1 || !entries[0].IsAgentic {
		t.Fatalf("entries = %+v, want one agentic entry", entries)
	}
}

func TestCreateRecordAgenticFlag(t *testing.T) {
	orgID, userID, entityID := uuid.New(), uuid.New(), uuid.New()
	fake := &fakeStore{createFn: func(_ context.Context, input store.CreateRecordInput) (store.Record, error) {
		return store.Record{ID: input.ID, OrganizationID: orgID, EntityDefinitionID: entityID, Data: input.Data}, nil
	}}
	var captured DomainEvent
	publisher := fakePublisherFunc(func(event DomainEvent) error {
		captured = event
		return nil
	})
	svc := newAuditTestService(fake, &fakePerm{allowed: true}, publisher, entityID)

	data := &structpb.Struct{Fields: map[string]*structpb.Value{"name": structpb.NewStringValue("Acme")}}
	if _, err := svc.CreateRecord(contextForUser(t, userID), &recordv1.CreateRecordRequest{
		OrganizationId:     orgID.String(),
		EntityDefinitionId: entityID.String(),
		Data:               data,
		IsAgentic:          true,
	}); err != nil {
		t.Fatalf("CreateRecord() error = %v", err)
	}
	if !captured.IsAgentic {
		t.Fatal("event is_agentic = false, want true from request field")
	}
}

func TestLogPublisherMapsIDsOnly(t *testing.T) {
	orgID, actorID, entityID, recordID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	appender := &fakeAppender{}
	publisher := NewLogPublisher(appender, auditTestLogger())

	err := publisher.Publish(context.Background(), DomainEvent{
		Type:               "record.created",
		RecordID:           recordID,
		OrganizationID:     orgID,
		EntityDefinitionID: entityID,
		ActorID:            actorID,
		Data:               map[string]any{"secret_field": "must-not-leak"},
	})
	if err != nil {
		t.Fatalf("Publish() error = %v, want nil (async best-effort)", err)
	}
	waitForAppend(t, appender)

	entries, _ := appender.snapshot()
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.EventType != "create-record" || entry.OrganizationID != orgID || entry.ActorID != actorID {
		t.Fatalf("entry = %+v", entry)
	}
	if len(entry.EntityIDs) != 1 || entry.EntityIDs[0] != entityID {
		t.Fatalf("entity_ids = %v, want [%s]", entry.EntityIDs, entityID)
	}
	if len(entry.RecordIDs) != 1 || entry.RecordIDs[0] != recordID {
		t.Fatalf("record_ids = %v, want [%s]", entry.RecordIDs, recordID)
	}
	if entry.IsAgentic {
		t.Fatal("is_agentic = true, want false until agent propagation")
	}
}

func TestLogPublisherErrorSwallowedAndUnknownDropped(t *testing.T) {
	appender := &fakeAppender{err: errors.New("log unavailable")}
	publisher := NewLogPublisher(appender, auditTestLogger())

	if err := publisher.Publish(context.Background(), DomainEvent{Type: "record.updated"}); err != nil {
		t.Fatalf("Publish() error = %v, want nil", err)
	}
	waitForAppend(t, appender)

	unknown := &fakeAppender{}
	if err := NewLogPublisher(unknown, auditTestLogger()).Publish(context.Background(), DomainEvent{Type: "record.exploded"}); err != nil {
		t.Fatalf("Publish(unknown) error = %v, want nil", err)
	}
	if _, attempts := unknown.snapshot(); attempts != 0 {
		t.Fatalf("unknown event attempts = %d, want 0", attempts)
	}
}

func newAuditTestService(st store.Store, perm *fakePerm, publisher EventPublisher, entityID uuid.UUID) *RecordService {
	return New(st, &fakeEntityClient{entityID: entityID}, perm, publisher, auditTestLogger())
}

func TestCreateRecordPublishesEvent(t *testing.T) {
	orgID, userID, entityID := uuid.New(), uuid.New(), uuid.New()
	fake := &fakeStore{createFn: func(_ context.Context, input store.CreateRecordInput) (store.Record, error) {
		return store.Record{ID: input.ID, OrganizationID: orgID, EntityDefinitionID: entityID, Data: input.Data}, nil
	}}
	publisher := &fakePublisher{}
	svc := newAuditTestService(fake, &fakePerm{allowed: true}, publisher, entityID)

	data := &structpb.Struct{Fields: map[string]*structpb.Value{"name": structpb.NewStringValue("Acme")}}
	resp, err := svc.CreateRecord(contextForUser(t, userID), &recordv1.CreateRecordRequest{
		OrganizationId:     orgID.String(),
		EntityDefinitionId: entityID.String(),
		Data:               data,
	})
	if err != nil {
		t.Fatalf("CreateRecord() error = %v", err)
	}

	events := publisher.snapshot()
	if len(events) != 1 || events[0].Type != "record.created" {
		t.Fatalf("events = %+v, want one record.created", events)
	}
	if events[0].ActorID != userID || events[0].RecordID.String() != resp.GetRecord().GetId() {
		t.Fatalf("event = %+v, resp record = %+v", events[0], resp.GetRecord())
	}
}

func TestCreateRecordNoEventOnDenialOrStoreError(t *testing.T) {
	orgID, userID, entityID := uuid.New(), uuid.New(), uuid.New()
	data := &structpb.Struct{Fields: map[string]*structpb.Value{"name": structpb.NewStringValue("Acme")}}
	req := &recordv1.CreateRecordRequest{OrganizationId: orgID.String(), EntityDefinitionId: entityID.String(), Data: data}

	// Permission denied.
	deniedPublisher := &fakePublisher{}
	deniedSvc := newAuditTestService(&fakeStore{}, &fakePerm{allowed: false}, deniedPublisher, entityID)
	if _, err := deniedSvc.CreateRecord(contextForUser(t, userID), req); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("denied code = %v (err=%v), want PermissionDenied", status.Code(err), err)
	}
	if len(deniedPublisher.snapshot()) != 0 {
		t.Fatal("events published on permission denial")
	}

	// Store failure.
	failPublisher := &fakePublisher{}
	failStore := &fakeStore{createFn: func(context.Context, store.CreateRecordInput) (store.Record, error) {
		return store.Record{}, errors.New("boom")
	}}
	failSvc := newAuditTestService(failStore, &fakePerm{allowed: true}, failPublisher, entityID)
	if _, err := failSvc.CreateRecord(contextForUser(t, userID), req); err == nil {
		t.Fatal("expected store error")
	}
	if len(failPublisher.snapshot()) != 0 {
		t.Fatal("events published on store error")
	}
}

func TestGetRecordPublishesNothing(t *testing.T) {
	orgID, userID, entityID, recordID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	fake := &fakeStore{getFn: func(_ context.Context, input store.GetRecordInput) (store.Record, error) {
		return store.Record{ID: recordID, OrganizationID: orgID, EntityDefinitionID: entityID, Data: map[string]any{"name": "Acme"}}, nil
	}}
	publisher := &fakePublisher{}
	svc := newAuditTestService(fake, &fakePerm{allowed: true}, publisher, entityID)

	if _, err := svc.GetRecord(contextForUser(t, userID), &recordv1.GetRecordRequest{
		OrganizationId: orgID.String(),
		RecordId:       recordID.String(),
	}); err != nil {
		t.Fatalf("GetRecord() error = %v", err)
	}
	if len(publisher.snapshot()) != 0 {
		t.Fatal("events published on read")
	}
}

func TestDeleteRecordPublishesEvent(t *testing.T) {
	orgID, userID, entityID, recordID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	fake := &fakeStore{
		getFn: func(_ context.Context, input store.GetRecordInput) (store.Record, error) {
			return store.Record{ID: recordID, OrganizationID: orgID, EntityDefinitionID: entityID}, nil
		},
		deleteFn: func(_ context.Context, input store.DeleteRecordInput) error { return nil },
	}
	publisher := &fakePublisher{}
	svc := newAuditTestService(fake, &fakePerm{allowed: true}, publisher, entityID)

	if _, err := svc.DeleteRecord(contextForUser(t, userID), &recordv1.DeleteRecordRequest{
		OrganizationId: orgID.String(),
		RecordId:       recordID.String(),
	}); err != nil {
		t.Fatalf("DeleteRecord() error = %v", err)
	}
	events := publisher.snapshot()
	if len(events) != 1 || events[0].Type != "record.deleted" || events[0].EntityDefinitionID != entityID || events[0].RecordID != recordID {
		t.Fatalf("events = %+v, want one record.deleted with entity/record subjects", events)
	}
}
