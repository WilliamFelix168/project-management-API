package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type User struct {
	InternalID      int64          `json:"internal_id" db:"internal_id" gorm:"primaryKey"`
	PublicID        uuid.UUID      `json:"public_id" db:"public_id"`
	Name            string         `json:"name" db:"name"`
	Email           string         `json:"email" db:"email" gorm:"unique"`
	Password        string         `json:"password" db:"password" gorm:"column:password"`
	Role            string         `json:"role" db:"role"`
	JobRole         string         `json:"job_role" db:"job_role" gorm:"column:job_role;default:''"`
	Phone           string         `json:"phone" db:"phone" gorm:"column:phone;default:''"`
	Bio             string         `json:"bio" db:"bio" gorm:"column:bio;default:''"`
	AvatarColor     int64          `json:"avatar_color" db:"avatar_color" gorm:"column:avatar_color;default:4281621447"`
	AvatarPreset    string         `json:"avatar_preset" db:"avatar_preset" gorm:"column:avatar_preset;default:'initials'"`
	AvatarBase64    string         `json:"avatar_base64" db:"avatar_base64" gorm:"column:avatar_base64;default:''"`
	HasCustomAvatar bool           `json:"has_custom_avatar" db:"has_custom_avatar" gorm:"column:has_custom_avatar;default:false"`
	CreatedAt       time.Time      `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at" db:"updated_at"`
	DeletedAt       gorm.DeletedAt `json:"-" gorm:"index"`
}

type UserResponse struct {
	PublicID        uuid.UUID      `json:"public_id"`
	Name            string         `json:"name"`
	Email           string         `json:"email"`
	Role            string         `json:"role"`
	JobRole         string         `json:"job_role"`
	Phone           string         `json:"phone"`
	Bio             string         `json:"bio"`
	AvatarColor     int64          `json:"avatar_color"`
	AvatarPreset    string         `json:"avatar_preset"`
	AvatarBase64    string         `json:"avatar_base64,omitempty"`
	HasCustomAvatar bool           `json:"has_custom_avatar"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `json:"-"`
}

// BoardMemberResponse is the member shape for board member lists: no password hash, no phone.
type BoardMemberResponse struct {
	InternalID      int64     `json:"internal_id"`
	PublicID        uuid.UUID `json:"public_id"`
	Name            string    `json:"name"`
	Email           string    `json:"email"`
	Role            string    `json:"role"`
	JobRole         string    `json:"job_role"`
	Bio             string    `json:"bio"`
	AvatarColor     int64     `json:"avatar_color"`
	AvatarPreset    string    `json:"avatar_preset"`
	AvatarBase64    string    `json:"avatar_base64"`
	HasCustomAvatar bool      `json:"has_custom_avatar"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// UserListResponse is the item shape for the user list: UserResponse without phone.
type UserListResponse struct {
	PublicID        uuid.UUID      `json:"public_id"`
	Name            string         `json:"name"`
	Email           string         `json:"email"`
	Role            string         `json:"role"`
	JobRole         string         `json:"job_role"`
	Bio             string         `json:"bio"`
	AvatarColor     int64          `json:"avatar_color"`
	AvatarPreset    string         `json:"avatar_preset"`
	AvatarBase64    string         `json:"avatar_base64,omitempty"`
	HasCustomAvatar bool           `json:"has_custom_avatar"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `json:"-"`
}

type UpdateProfileRequest struct {
	Name            *string `json:"name"`
	JobRole         *string `json:"job_role"`
	Phone           *string `json:"phone"`
	Bio             *string `json:"bio"`
	AvatarColor     *int64  `json:"avatar_color"`
	AvatarPreset    *string `json:"avatar_preset"`
	AvatarBase64    *string `json:"avatar_base64"`
	HasCustomAvatar *bool   `json:"has_custom_avatar"`
}
