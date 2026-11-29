package models

import (
	"encoding/json"
	"time"
)

// ============================================================================
// Offline Mode & Automatic Synchronization — DTO & tabel pendukung.
// Mengikuti template v2 (PostgreSQL adapted). File ini murni tambahan:
// tidak mengubah model existing mana pun.
//
// Pemetaan entitas sync ke tabel aplikasi ini:
//   - "board"   -> tabel boards   (di aplikasi ini board adalah project)
//   - "list"    -> tabel lists
//   - "card"    -> tabel cards    (kartu kanban adalah task)
//   - "comment" -> tabel comments
// ID yang dipakai di seluruh kontrak sync adalah public_id (UUID);
// internal_id (BIGINT) hanya dipakai sebagai tie-break cursor pull
// komposit (updated_at, internal_id).
// ============================================================================

// EntityType enumerates syncable domain entities in dependency order.
type EntityType string

const (
	EntityBoard   EntityType = "board"
	EntityList    EntityType = "list"
	EntityCard    EntityType = "card"
	EntityComment EntityType = "comment"
)

// SyncOperationType enumerates mutation types sent by offline clients.
type SyncOperationType string

const (
	OpCreate SyncOperationType = "CREATE"
	OpUpdate SyncOperationType = "UPDATE"
	OpDelete SyncOperationType = "DELETE"
)

// SyncResultStatus describes the per-operation outcome returned in Push responses.
type SyncResultStatus string

const (
	ResultApplied   SyncResultStatus = "applied"
	ResultMerged    SyncResultStatus = "merged"
	ResultConflict  SyncResultStatus = "conflict"
	ResultDuplicate SyncResultStatus = "duplicate"
	ResultError     SyncResultStatus = "error"
)

// SyncIdempotencyKey persists processed client mutations to prevent
// duplicates on retry (tabel sync_idempotency_keys, migrasi 000018).
// Primary key komposit (idempotency_key, user_public_id) sesuai template v2.
type SyncIdempotencyKey struct {
	IdempotencyKey string          `gorm:"primaryKey;size:128" json:"idempotency_key"`
	UserPublicID   string          `gorm:"primaryKey;type:uuid" json:"user_public_id"`
	EntityType     string          `gorm:"size:32;not null" json:"entity_type"`
	OperationType  string          `gorm:"size:16;not null" json:"operation_type"`
	EntityPublicID *string         `gorm:"type:uuid" json:"entity_public_id,omitempty"`
	Status         string          `gorm:"size:32;not null" json:"status"`
	ResponseJSON   json.RawMessage `gorm:"type:jsonb;not null" json:"response_json"`
	CreatedAt      time.Time       `json:"created_at"`
	ExpiresAt      time.Time       `gorm:"index" json:"expires_at"`
}

func (SyncIdempotencyKey) TableName() string {
	return "sync_idempotency_keys"
}

// SyncPushRequest is the payload sent to POST /api/v1/sync/push.
type SyncPushRequest struct {
	DeviceID   string             `json:"device_id"`
	Operations []SyncOperationDTO `json:"operations"`
}

// SyncOperationDTO represents a single queued offline mutation from the client.
type SyncOperationDTO struct {
	OperationID     string                 `json:"operation_id"`
	IdempotencyKey  string                 `json:"idempotency_key"`
	BoardPublicID   string                 `json:"board_public_id"`
	BoardLocalID    string                 `json:"board_local_id,omitempty"`
	EntityType      EntityType             `json:"entity_type"`
	OperationType   SyncOperationType      `json:"operation_type"`
	EntityLocalID   string                 `json:"entity_local_id"`
	EntityPublicID  *string                `json:"entity_public_id,omitempty"`
	ParentLocalID   *string                `json:"parent_local_id,omitempty"`
	ParentPublicID  *string                `json:"parent_public_id,omitempty"`
	BaseVersion     int64                  `json:"base_version"`
	BaseSnapshot    map[string]interface{} `json:"base_snapshot,omitempty"`
	ChangedFields   []string               `json:"changed_fields,omitempty"`
	Payload         map[string]interface{} `json:"payload"`
	ClientTimestamp time.Time              `json:"client_timestamp"`
}

// FieldConflict describes a field-level conflict between client and server state.
type FieldConflict struct {
	Field       string      `json:"field"`
	BaseValue   interface{} `json:"base_value,omitempty"`
	LocalValue  interface{} `json:"local_value"`
	ServerValue interface{} `json:"server_value"`
}

// SyncOperationResult communicates the exact outcome of each operation in a push batch.
type SyncOperationResult struct {
	OperationID    string            `json:"operation_id"`
	Status         SyncResultStatus  `json:"status"`
	EntityType     EntityType        `json:"entity_type"`
	EntityLocalID  string            `json:"entity_local_id"`
	EntityPublicID string            `json:"entity_public_id,omitempty"`
	NewVersion     int64             `json:"new_version,omitempty"`
	ServerRecord   map[string]any    `json:"server_record,omitempty"`
	Conflicts      []FieldConflict   `json:"conflicts,omitempty"`
	ConflictType   string            `json:"conflict_type,omitempty"` // "field_conflict" | "delete_update_conflict"
	ErrorCode      string            `json:"error_code,omitempty"`
	ErrorMessage   string            `json:"error_message,omitempty"`
}

// SyncPushResponse aggregates per-operation results without masking partial failures.
type SyncPushResponse struct {
	ServerTime    time.Time             `json:"server_time"`
	IDMappings    map[string]string     `json:"id_mappings"` // entity_local_id -> entity_public_id
	Results       []SyncOperationResult `json:"results"`
	AppliedCount  int                   `json:"applied_count"`
	MergedCount   int                   `json:"merged_count"`
	ConflictCount int                   `json:"conflict_count"`
	ErrorCount    int                   `json:"error_count"`
}

// SyncTombstone tells clients to delete/hide records removed on the server.
type SyncTombstone struct {
	EntityType    EntityType `json:"entity_type"`
	PublicID      string     `json:"public_id"`
	BoardPublicID string     `json:"board_public_id,omitempty"`
	DeletedAt     time.Time  `json:"deleted_at"`
}

// SyncPullResponse returns incremental changes since the client's last cursor.
type SyncPullResponse struct {
	ServerTime time.Time         `json:"server_time"`
	Cursor     string            `json:"cursor"`
	NextCursor string            `json:"next_cursor"`
	HasMore    bool              `json:"has_more"`
	Boards     []map[string]any  `json:"boards"`
	Lists      []map[string]any  `json:"lists"`
	Cards      []map[string]any  `json:"cards"`
	Comments   []map[string]any  `json:"comments"`
	Activities []map[string]any  `json:"activities"`
	Tombstones []SyncTombstone   `json:"tombstones"`
}

// SyncStatusResponse reports backend sync availability and latest cursor.
type SyncStatusResponse struct {
	Status       string    `json:"status"`
	ServerTime   time.Time `json:"server_time"`
	LatestCursor string    `json:"latest_cursor"`
}
