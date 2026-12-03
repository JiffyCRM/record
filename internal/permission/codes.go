package permission

const (
	// Wildcard grants every permission. Reserved for the bootstrap Owner role
	// in membership; never assignable through role/invitation APIs.
	Wildcard = "*"

	// Record service permissions (registered in the membership catalogue so
	// roles can reference them).
	RecordCreate = "record.create"
	RecordRead   = "record.read"
	RecordUpdate = "record.update"
	RecordDelete = "record.delete"
)
