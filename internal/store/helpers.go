package store

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func scanRecordRow(row pgx.Row) (Record, error) {
	var record Record
	var dataJSON []byte
	var ownerID *uuid.UUID

	if err := row.Scan(
		&record.ID,
		&record.OrganizationID,
		&record.EntityDefinitionID,
		&dataJSON,
		&ownerID,
		&record.CreatorID,
		&record.CreatedAt,
		&record.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Record{}, ErrNotFound
		}
		return Record{}, err
	}

	if ownerID != nil {
		record.OwnerID = *ownerID
	}

	data, err := unmarshalData(dataJSON)
	if err != nil {
		return Record{}, fmt.Errorf("unmarshal data: %w", err)
	}
	record.Data = data

	return record, nil
}
