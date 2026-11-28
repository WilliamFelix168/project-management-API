package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ActionType merepresentasikan jenis aktivitas dalam format snake_case.
// Nilai-nilai ini sinkron 1:1 dengan konstanta di aplikasi Flutter
// (ActivityActionTypes pada activity_feed_model.dart).
type ActionType string

const (
	// Project (board)
	ActionProjectCreated ActionType = "project_created"
	ActionProjectUpdated ActionType = "project_updated"

	// Card
	ActionCardCreated ActionType = "card_created"
	ActionCardUpdated ActionType = "card_updated"
	ActionCardDeleted ActionType = "card_deleted"

	// List
	ActionListCreated ActionType = "list_created"
	ActionListUpdated ActionType = "list_updated"
	ActionListDeleted ActionType = "list_deleted"

	// Task
	ActionTaskCreated       ActionType = "task_created"
	ActionTaskUpdated       ActionType = "task_updated"
	ActionTaskCompleted     ActionType = "task_completed"
	ActionTaskReopened      ActionType = "task_reopened"
	ActionTaskDeleted       ActionType = "task_deleted"
	ActionTaskStatusChanged ActionType = "task_status_changed"
	ActionTaskAssigned      ActionType = "task_assigned"
	ActionTaskUnassigned    ActionType = "task_unassigned"

	// Member
	ActionMemberAdded   ActionType = "member_added"
	ActionMemberRemoved ActionType = "member_removed"
)

// ValidActionTypes menyediakan daftar seluruh action_type yang valid.
var ValidActionTypes = map[ActionType]bool{
	ActionProjectCreated:    true,
	ActionProjectUpdated:    true,
	ActionCardCreated:       true,
	ActionCardUpdated:       true,
	ActionCardDeleted:       true,
	ActionListCreated:       true,
	ActionListUpdated:       true,
	ActionListDeleted:       true,
	ActionTaskCreated:       true,
	ActionTaskUpdated:       true,
	ActionTaskCompleted:     true,
	ActionTaskReopened:      true,
	ActionTaskDeleted:       true,
	ActionTaskStatusChanged: true,
	ActionTaskAssigned:      true,
	ActionTaskUnassigned:    true,
	ActionMemberAdded:       true,
	ActionMemberRemoved:     true,
}

// IsValid memeriksa apakah action_type terdaftar.
func (a ActionType) IsValid() bool {
	return ValidActionTypes[a]
}

// JSONMap menyimpan metadata fleksibel ke kolom JSONB.
type JSONMap map[string]any

// Value mengimplementasikan driver.Valuer untuk serialisasi ke database.
func (m JSONMap) Value() (driver.Value, error) {
	if m == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(m)
}

// Scan mengimplementasikan sql.Scanner untuk deserialisasi dari database.
func (m *JSONMap) Scan(value any) error {
	if value == nil {
		*m = JSONMap{}
		return nil
	}

	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return errors.New("unsupported type for JSONMap")
	}

	if len(bytes) == 0 {
		*m = JSONMap{}
		return nil
	}

	var parsed map[string]any
	if err := json.Unmarshal(bytes, &parsed); err != nil {
		return err
	}
	*m = parsed
	return nil
}

// SanitizeMetadata membersihkan key sensitif agar tidak pernah tersimpan
// di activity log.
func SanitizeMetadata(raw map[string]any) JSONMap {
	if raw == nil {
		return JSONMap{}
	}

	blockedKeywords := []string{
		"password", "passwd", "pwd", "token", "secret", "api_key",
		"apikey", "authorization", "cookie", "session", "private_key",
	}

	clean := make(JSONMap, len(raw))
	for k, v := range raw {
		lowerKey := strings.ToLower(strings.TrimSpace(k))
		isBlocked := false
		for _, kw := range blockedKeywords {
			if strings.Contains(lowerKey, kw) {
				isBlocked = true
				break
			}
		}
		if isBlocked {
			continue
		}
		clean[k] = v
	}
	return clean
}

// ProjectActivityLog merepresentasikan satu entri histori aktivitas pada
// tabel project_activity_logs. Mengikuti konvensi tabel existing di repo
// ini: internal_id BIGSERIAL sebagai primary key + public_id UUID.
type ProjectActivityLog struct {
	InternalID      int64     `json:"-" db:"internal_id" gorm:"primaryKey"`
	PublicID        uuid.UUID `json:"-" db:"public_id"`
	BoardInternalID int64     `json:"-" db:"board_internal_id" gorm:"column:board_internal_id"`
	BoardPublicID   uuid.UUID `json:"-" db:"board_public_id"`
	UserInternalID  int64     `json:"-" db:"user_internal_id" gorm:"column:user_internal_id"`
	UserPublicID    uuid.UUID `json:"-" db:"user_public_id"`

	ActionType  ActionType `json:"action_type" db:"action_type"`
	Description string     `json:"description" db:"description"`
	Metadata    JSONMap    `json:"metadata" db:"metadata" gorm:"type:jsonb"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
}

func (ProjectActivityLog) TableName() string {
	return "project_activity_logs"
}

// BeforeCreate mengisi public_id UUID secara otomatis bila belum diset.
func (a *ProjectActivityLog) BeforeCreate(tx *gorm.DB) error {
	if a.PublicID == uuid.Nil {
		a.PublicID = uuid.New()
	}
	if a.Metadata == nil {
		a.Metadata = JSONMap{}
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now()
	}
	return nil
}

// ActivityLogUser adalah proyeksi ringan user untuk response feed.
type ActivityLogUser struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Avatar *string `json:"avatar"`
}

// ActivityLogResponse adalah bentuk JSON satu entri aktivitas yang
// dikonsumsi aplikasi Flutter (lihat ActivityLog.fromJson di Flutter:
// id, project_id, user{id,name,avatar}, action_type, description,
// metadata, created_at).
type ActivityLogResponse struct {
	ID          string          `json:"id"`
	ProjectID   string          `json:"project_id"`
	User        ActivityLogUser `json:"user"`
	ActionType  ActionType      `json:"action_type"`
	Description string          `json:"description"`
	Metadata    JSONMap         `json:"metadata"`
	CreatedAt   time.Time       `json:"created_at"`
}
