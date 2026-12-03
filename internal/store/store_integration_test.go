package store_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/JiffyCRM/record/internal/migrate"
	"github.com/JiffyCRM/record/internal/store"
)

func setupTestDB(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	var dsn string

	if envDSN := os.Getenv("TEST_DATABASE_URL"); envDSN != "" {
		dsn = envDSN
	} else {
		container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("record"),
			tcpostgres.WithUsername("record"),
			tcpostgres.WithPassword("record"),
		)
		if err != nil {
			t.Skipf("Docker is not available for integration tests: %v", err)
		}
		t.Cleanup(func() {
			_ = container.Terminate(context.Background())
		})

		dsn, err = container.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			t.Fatalf("get container connection string: %v", err)
		}
	}

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse database config: %v", err)
	}
	poolConfig.MaxConns = 25

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	deadline := time.Now().Add(45 * time.Second)
	for {
		pingCtx, pingCancel := context.WithTimeout(ctx, 2*time.Second)
		err = pool.Ping(pingCtx)
		pingCancel()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("database did not become ready: %v", err)
		}
		time.Sleep(250 * time.Millisecond)
	}

	migrationsDir := filepath.Join("..", "..", "migrations")
	if err := migrate.Up(ctx, pool, migrationsDir); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	return pool, dsn
}

func truncateRecords(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, "TRUNCATE records RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate records: %v", err)
	}
}

func newRecordInput(orgID, entityDefID, creatorID uuid.UUID, data map[string]any) store.CreateRecordInput {
	return store.CreateRecordInput{
		ID:                 uuid.New(),
		OrganizationID:     orgID,
		EntityDefinitionID: entityDefID,
		Data:               data,
		OwnerID:            creatorID,
		CreatorID:          creatorID,
	}
}

func TestStore_CreateGetUpdateDelete(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" && os.Getenv("DOCKER_AVAILABLE") != "true" {
		t.Skip("skipping integration test: no Docker database")
	}

	ctx := context.Background()
	pool, _ := setupTestDB(t)
	truncateRecords(t, ctx, pool)
	st := store.NewPostgres(pool)

	orgID := uuid.New()
	entityDefID := uuid.New()
	creatorID := uuid.New()

	// Create
	record, err := st.CreateRecord(ctx, newRecordInput(orgID, entityDefID, creatorID, map[string]any{
		"name":  "Acme Corp",
		"value": 10000.0,
		"active": true,
	}))
	require.NoError(t, err)
	assert.NotNil(t, record.ID)
	assert.Equal(t, orgID, record.OrganizationID)
	assert.Equal(t, entityDefID, record.EntityDefinitionID)
	assert.Equal(t, creatorID, record.CreatorID)
	assert.Equal(t, "Acme Corp", record.Data["name"])
	assert.Equal(t, float64(10000), record.Data["value"])
	assert.True(t, record.Data["active"].(bool))
	assert.NotZero(t, record.CreatedAt)
	assert.NotZero(t, record.UpdatedAt)

	// Get
	fetched, err := st.GetRecord(ctx, store.GetRecordInput{OrganizationID: orgID, ID: record.ID})
	require.NoError(t, err)
	assert.Equal(t, record.ID, fetched.ID)
	assert.Equal(t, "Acme Corp", fetched.Data["name"])

	// Update
	updated, err := st.UpdateRecord(ctx, store.UpdateRecordInput{
		OrganizationID: orgID,
		ID:             record.ID,
		Data:           map[string]any{"name": "Acme Updated", "value": 20000.0},
	})
	require.NoError(t, err)
	assert.Equal(t, "Acme Updated", updated.Data["name"])
	assert.Equal(t, float64(20000), updated.Data["value"])

	// Delete
	err = st.DeleteRecord(ctx, store.DeleteRecordInput{OrganizationID: orgID, ID: record.ID})
	require.NoError(t, err)

	// Verify hard delete
	_, err = st.GetRecord(ctx, store.GetRecordInput{OrganizationID: orgID, ID: record.ID})
	assert.Error(t, err)
	assert.True(t, store.ErrNotFound == err || err.Error() == "not found", "expected not found, got %v", err)
}

func TestStore_Isolation_OrgACannotSeeOrgB(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" && os.Getenv("DOCKER_AVAILABLE") != "true" {
		t.Skip("skipping integration test: no Docker database")
	}

	ctx := context.Background()
	pool, _ := setupTestDB(t)
	truncateRecords(t, ctx, pool)
	st := store.NewPostgres(pool)

	orgA := uuid.New()
	orgB := uuid.New()
	entityDefID := uuid.New()
	creatorID := uuid.New()

	// Create a record in org A
	recordA, err := st.CreateRecord(ctx, newRecordInput(orgA, entityDefID, creatorID, map[string]any{
		"name": "Org A Record",
	}))
	require.NoError(t, err)

	// Create a record in org B with same entity def
	_, err = st.CreateRecord(ctx, newRecordInput(orgB, entityDefID, creatorID, map[string]any{
		"name": "Org B Record",
	}))
	require.NoError(t, err)

	// Org B cannot see org A's record via GetRecord
	_, err = st.GetRecord(ctx, store.GetRecordInput{OrganizationID: orgB, ID: recordA.ID})
	assert.Error(t, err)
	assert.True(t, store.ErrNotFound == err || err.Error() == "not found", "org B should not see org A's record, got %v", err)

	// Org B's list should not include org A's record
	records, err := st.ListRecords(ctx, store.ListRecordsInput{
		OrganizationID: orgB,
		Query:          "SELECT id, organization_id, entity_definition_id, data, owner_id, creator_id, created_at, updated_at FROM records WHERE organization_id = $1 AND entity_definition_id = $2 ORDER BY created_at DESC, id DESC LIMIT $3 OFFSET $4",
		Args:           []any{orgB, entityDefID, 50, 0},
	})
	require.NoError(t, err)
	assert.Len(t, records, 1)
	assert.Equal(t, orgB, records[0].OrganizationID)
	assert.Equal(t, "Org B Record", records[0].Data["name"])
}

func TestStore_ListRecords_FilterAndSort(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" && os.Getenv("DOCKER_AVAILABLE") != "true" {
		t.Skip("skipping integration test: no Docker database")
	}

	ctx := context.Background()
	pool, _ := setupTestDB(t)
	truncateRecords(t, ctx, pool)
	st := store.NewPostgres(pool)

	orgID := uuid.New()
	entityDefID := uuid.New()
	creatorID := uuid.New()

	// Create three records with different values
	_, err := st.CreateRecord(ctx, newRecordInput(orgID, entityDefID, creatorID, map[string]any{
		"name":  "Alpha",
		"value": 10.0,
		"status": "new",
	}))
	require.NoError(t, err)

	_, err = st.CreateRecord(ctx, newRecordInput(orgID, entityDefID, creatorID, map[string]any{
		"name":  "Beta",
		"value": 30.0,
		"status": "qualified",
	}))
	require.NoError(t, err)

	_, err = st.CreateRecord(ctx, newRecordInput(orgID, entityDefID, creatorID, map[string]any{
		"name":  "Gamma",
		"value": 20.0,
		"status": "qualified",
	}))
	require.NoError(t, err)

	// Filter: status = qualified AND value >= 20 (ordered conditions)
	records, err := st.ListRecords(ctx, store.ListRecordsInput{
		OrganizationID: orgID,
		Query: `
			SELECT id, organization_id, entity_definition_id, data, owner_id, creator_id, created_at, updated_at
			FROM records
			WHERE organization_id = $1 AND entity_definition_id = $2
			  AND (data->>'status') = $3
			  AND (data->>'value')::numeric >= $4
			ORDER BY (data->>'value')::numeric DESC
			LIMIT $5 OFFSET $6
		`,
		Args: []any{orgID, entityDefID, "qualified", 20.0, 50, 0},
	})
	require.NoError(t, err)
	assert.Len(t, records, 2)
	assert.Equal(t, "Beta", records[0].Data["name"])   // value=30, first desc
	assert.Equal(t, "Gamma", records[1].Data["name"]) // value=20, second desc

	// Sort by name asc
	records, err = st.ListRecords(ctx, store.ListRecordsInput{
		OrganizationID: orgID,
		Query: `
			SELECT id, organization_id, entity_definition_id, data, owner_id, creator_id, created_at, updated_at
			FROM records
			WHERE organization_id = $1 AND entity_definition_id = $2
			ORDER BY data->>'name' ASC
			LIMIT $3 OFFSET $4
		`,
		Args: []any{orgID, entityDefID, 50, 0},
	})
	require.NoError(t, err)
	assert.Len(t, records, 3)
	assert.Equal(t, "Alpha", records[0].Data["name"])
	assert.Equal(t, "Beta", records[1].Data["name"])
	assert.Equal(t, "Gamma", records[2].Data["name"])
}

func TestStore_ListRecords_Pagination(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" && os.Getenv("DOCKER_AVAILABLE") != "true" {
		t.Skip("skipping integration test: no Docker database")
	}

	ctx := context.Background()
	pool, _ := setupTestDB(t)
	truncateRecords(t, ctx, pool)
	st := store.NewPostgres(pool)

	orgID := uuid.New()
	entityDefID := uuid.New()
	creatorID := uuid.New()

	// Create 5 records
	for i := 0; i < 5; i++ {
		_, err := st.CreateRecord(ctx, newRecordInput(orgID, entityDefID, creatorID, map[string]any{
			"name":   "Record",
			"value": float64(i),
		}))
		require.NoError(t, err)
	}

	// Page 1: limit 2 offset 0
	page1, err := st.ListRecords(ctx, store.ListRecordsInput{
		OrganizationID: orgID,
		Query: `
			SELECT id, organization_id, entity_definition_id, data, owner_id, creator_id, created_at, updated_at
			FROM records
			WHERE organization_id = $1 AND entity_definition_id = $2
			ORDER BY created_at DESC, id DESC
			LIMIT $3 OFFSET $4
		`,
		Args: []any{orgID, entityDefID, 2, 0},
	})
	require.NoError(t, err)
	assert.Len(t, page1, 2)

	// Page 2: limit 2 offset 2
	page2, err := st.ListRecords(ctx, store.ListRecordsInput{
		OrganizationID: orgID,
		Query: `
			SELECT id, organization_id, entity_definition_id, data, owner_id, creator_id, created_at, updated_at
			FROM records
			WHERE organization_id = $1 AND entity_definition_id = $2
			ORDER BY created_at DESC, id DESC
			LIMIT $3 OFFSET $4
		`,
		Args: []any{orgID, entityDefID, 2, 2},
	})
	require.NoError(t, err)
	assert.Len(t, page2, 2)

	// Page 3: limit 2 offset 4
	page3, err := st.ListRecords(ctx, store.ListRecordsInput{
		OrganizationID: orgID,
		Query: `
			SELECT id, organization_id, entity_definition_id, data, owner_id, creator_id, created_at, updated_at
			FROM records
			WHERE organization_id = $1 AND entity_definition_id = $2
			ORDER BY created_at DESC, id DESC
			LIMIT $3 OFFSET $4
		`,
		Args: []any{orgID, entityDefID, 2, 4},
	})
	require.NoError(t, err)
	assert.Len(t, page3, 1)
}

func TestStore_CountRecords(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" && os.Getenv("DOCKER_AVAILABLE") != "true" {
		t.Skip("skipping integration test: no Docker database")
	}

	ctx := context.Background()
	pool, _ := setupTestDB(t)
	truncateRecords(t, ctx, pool)
	st := store.NewPostgres(pool)

	orgID := uuid.New()
	entityDefID := uuid.New()
	creatorID := uuid.New()

	for i := 0; i < 3; i++ {
		_, err := st.CreateRecord(ctx, newRecordInput(orgID, entityDefID, creatorID, map[string]any{
			"name": "Record",
		}))
		require.NoError(t, err)
	}

	count, err := st.CountRecords(ctx, store.CountRecordsInput{
		OrganizationID: orgID,
		Query: `
			SELECT COUNT(*) FROM records
			WHERE organization_id = $1 AND entity_definition_id = $2
		`,
		Args: []any{orgID, entityDefID},
	})
	require.NoError(t, err)
	assert.Equal(t, 3, count)
}

func TestStore_DeleteRecord_HardDelete(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" && os.Getenv("DOCKER_AVAILABLE") != "true" {
		t.Skip("skipping integration test: no Docker database")
	}

	ctx := context.Background()
	pool, _ := setupTestDB(t)
	truncateRecords(t, ctx, pool)
	st := store.NewPostgres(pool)

	orgID := uuid.New()
	entityDefID := uuid.New()
	creatorID := uuid.New()

	record, err := st.CreateRecord(ctx, newRecordInput(orgID, entityDefID, creatorID, map[string]any{
		"name": "ToDelete",
	}))
	require.NoError(t, err)

	err = st.DeleteRecord(ctx, store.DeleteRecordInput{OrganizationID: orgID, ID: record.ID})
	require.NoError(t, err)

	// Verify the row is gone (hard delete)
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM records WHERE id = $1", record.ID).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count)

	// Delete non-existent record returns ErrNotFound
	err = st.DeleteRecord(ctx, store.DeleteRecordInput{OrganizationID: orgID, ID: uuid.New()})
	assert.Error(t, err)
	assert.True(t, store.ErrNotFound == err || err.Error() == "not found", "expected not found, got %v", err)
}
