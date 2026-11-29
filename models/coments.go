package models

import (
	"time"

	"github.com/google/uuid"
)

type Comment struct {
	InternalID int64     `json:"internal_id" db:"internal_id" gorm:"primaryKey;autoIncrement"`
	PublicID   uuid.UUID `json:"public_id" db:"public_id"`
	CardID     int64     `json:"card_internal_id" db:"card_internal_id"`
	CardPubID  uuid.UUID `json:"card_id" db:"card_id"`
	UserID     int64     `json:"user_internal_id" db:"user_internal_id"`
	UserPubID  uuid.UUID `json:"user_id" db:"user_id"`
	Message    string    `json:"message" db:"message"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}

type CommentRecord struct {
	InternalID    int64
	PublicID      uuid.UUID
	CardID        int64
	UserID        int64
	Message       string
	ParentID      *uuid.UUID
	ReplyToAuthor *string
	CreatedAt     time.Time
	EditedAt      *time.Time
}

type CommentResponse struct {
	ID                 string     `json:"id"`
	TaskID             string     `json:"task_id"`
	AuthorID           string     `json:"author_id"`
	AuthorName         string     `json:"author_name"`
	AuthorEmail        string     `json:"author_email"`
	AuthorRole         string     `json:"author_role"`
	AuthorColor        int64      `json:"author_color"`
	AuthorPreset       string     `json:"author_preset"`
	AuthorAvatarBase64 *string    `json:"author_avatar_base64,omitempty"`
	Content            string     `json:"content"`
	ParentID           *string    `json:"parent_id,omitempty"`
	ReplyToAuthor      *string    `json:"reply_to_author,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	EditedAt           *time.Time `json:"edited_at,omitempty"`
}

type CreateCommentRequest struct {
	Content       string  `json:"content"`
	Message       string  `json:"message"`
	ParentID      *string `json:"parent_id"`
	ReplyToAuthor *string `json:"reply_to_author"`
}

type UpdateCommentRequest struct {
	Content string `json:"content"`
	Message string `json:"message"`
}
