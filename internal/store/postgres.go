package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/structpb"
)

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

func (s *Postgres) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// inTx runs fn inside a transaction with app.current_organization_id set via
// SET LOCAL so RLS sees the right organization for the duration of the tx.
// The setting is scoped to the transaction and rolls back with it.
func (s *Postgres) inTx(ctx context.Context, orgID uuid.UUID, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, "SELECT set_config('app.current_organization_id', $1, true)", orgID.String()); err != nil {
		return fmt.Errorf("set current organization: %w", err)
	}

	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (s *Postgres) CreateRecord(ctx context.Context, input CreateRecordInput) (Record, error) {
	var record Record
	err := s.inTx(ctx, input.OrganizationID, func(tx pgx.Tx) error {
		dataJSON, err := marshalData(input.Data)
		if err != nil {
			return err
		}
		row := tx.QueryRow(ctx, query("record_create"),
			input.ID, input.OrganizationID, input.EntityDefinitionID, dataJSON,
			input.OwnerID, input.CreatorID)
		record, err = scanRecordRow(row)
		return err
	})
	return record, err
}

func (s *Postgres) GetRecord(ctx context.Context, input GetRecordInput) (Record, error) {
	var record Record
	err := s.inTx(ctx, input.OrganizationID, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, query("record_get"), input.ID, input.OrganizationID)
		r, err := scanRecordRow(row)
		if err != nil {
			return err
		}
		record = r
		return nil
	})
	return record, err
}

func (s *Postgres) UpdateRecord(ctx context.Context, input UpdateRecordInput) (Record, error) {
	var record Record
	err := s.inTx(ctx, input.OrganizationID, func(tx pgx.Tx) error {
		dataJSON, err := marshalData(input.Data)
		if err != nil {
			return err
		}
		row := tx.QueryRow(ctx, query("record_update"),
			input.ID, input.OrganizationID, dataJSON, input.OwnerID)
		record, err = scanRecordRow(row)
		return err
	})
	return record, err
}

func (s *Postgres) DeleteRecord(ctx context.Context, input DeleteRecordInput) error {
	return s.inTx(ctx, input.OrganizationID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, query("record_delete"), input.ID, input.OrganizationID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *Postgres) ListRecords(ctx context.Context, input ListRecordsInput) ([]Record, error) {
	var records []Record
	err := s.inTx(ctx, input.OrganizationID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, input.Query, input.Args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		records = make([]Record, 0)
		for rows.Next() {
			r, err := scanRecordRow(rows)
			if err != nil {
				return err
			}
			records = append(records, r)
		}
		return rows.Err()
	})
	return records, err
}

func (s *Postgres) CountRecords(ctx context.Context, input CountRecordsInput) (int, error) {
	var count int
	err := s.inTx(ctx, input.OrganizationID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, input.Query, input.Args...).Scan(&count)
	})
	return count, err
}

func marshalData(data map[string]any) ([]byte, error) {
	if data == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(data)
}

func unmarshalData(raw []byte) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// toProtoData converts map[string]any to a protobuf Struct.
func toProtoData(data map[string]any) *structpb.Struct {
	fields := make(map[string]*structpb.Value, len(data))
	for k, v := range data {
		fields[k] = toProtoValue(v)
	}
	return &structpb.Struct{Fields: fields}
}

func toProtoValue(v any) *structpb.Value {
	switch val := v.(type) {
	case string:
		return structpb.NewStringValue(val)
	case float64:
		return structpb.NewNumberValue(val)
	case float32:
		return structpb.NewNumberValue(float64(val))
	case int:
		return structpb.NewNumberValue(float64(val))
	case int64:
		return structpb.NewNumberValue(float64(val))
	case bool:
		return structpb.NewBoolValue(val)
	case nil:
		return structpb.NewNullValue()
	default:
		return structpb.NewStringValue(fmt.Sprintf("%v", v))
	}
}
