package repositories

import (
	"time"

	"github.com/google/uuid"
	"github.com/justynwen0/project-management-API/config"
	"github.com/justynwen0/project-management-API/models"
	"gorm.io/gorm"
)

type CommentRepository interface {
	FindByCardInternalID(cardInternalID int64) ([]models.CommentResponse, error)
	FindByPublicID(publicID string) (*models.Comment, error)
	FindResponseByPublicID(publicID string) (*models.CommentResponse, error)
	CreateRecord(record *models.CommentRecord) error
	UpdateMessage(publicID string, message string, editedAt time.Time) error
	DeleteWithReplies(publicID string) error
}

type commentRepository struct{}

func NewCommentRepository() CommentRepository {
	return &commentRepository{}
}

type commentRow struct {
	PublicID      uuid.UUID  `gorm:"column:public_id"`
	CardPublicID  uuid.UUID  `gorm:"column:card_public_id"`
	UserPublicID  uuid.UUID  `gorm:"column:user_public_id"`
	UserName      string     `gorm:"column:user_name"`
	UserEmail     string     `gorm:"column:user_email"`
	UserJobRole   string     `gorm:"column:user_job_role"`
	AvatarColor   int64      `gorm:"column:avatar_color"`
	AvatarPreset  string     `gorm:"column:avatar_preset"`
	AvatarBase64  string     `gorm:"column:avatar_base64"`
	Message       string     `gorm:"column:message"`
	ParentID      *uuid.UUID `gorm:"column:parent_id"`
	ReplyToAuthor *string    `gorm:"column:reply_to_author"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	EditedAt      *time.Time `gorm:"column:edited_at"`
}

func toCommentResponse(row commentRow) models.CommentResponse {
	color := row.AvatarColor
	if color == 0 {
		color = 4281621447
	}
	preset := row.AvatarPreset
	if preset == "" {
		preset = "initials"
	}
	var avatarBase64 *string
	if row.AvatarBase64 != "" {
		val := row.AvatarBase64
		avatarBase64 = &val
	}
	var parentID *string
	if row.ParentID != nil {
		val := row.ParentID.String()
		parentID = &val
	}
	return models.CommentResponse{
		ID:                 row.PublicID.String(),
		TaskID:             row.CardPublicID.String(),
		AuthorID:           row.UserPublicID.String(),
		AuthorName:         row.UserName,
		AuthorEmail:        row.UserEmail,
		AuthorRole:         row.UserJobRole,
		AuthorColor:        color,
		AuthorPreset:       preset,
		AuthorAvatarBase64: avatarBase64,
		Content:            row.Message,
		ParentID:           parentID,
		ReplyToAuthor:      row.ReplyToAuthor,
		CreatedAt:          row.CreatedAt,
		EditedAt:           row.EditedAt,
	}
}

func baseCommentQuery() *gorm.DB {
	return config.DB.Table("comments AS c").
		Select("c.public_id, cards.public_id AS card_public_id, u.public_id AS user_public_id, u.name AS user_name, u.email AS user_email, u.job_role AS user_job_role, u.avatar_color, u.avatar_preset, u.avatar_base64, c.message, c.parent_id, c.reply_to_author, c.created_at, c.edited_at").
		Joins("JOIN cards ON cards.internal_id = c.card_internal_id").
		Joins("JOIN users u ON u.internal_id = c.user_internal_id")
}

func (r *commentRepository) FindByCardInternalID(cardInternalID int64) ([]models.CommentResponse, error) {
	var rows []commentRow
	err := baseCommentQuery().
		Where("c.card_internal_id = ?", cardInternalID).
		Order("c.created_at ASC, c.internal_id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	items := make([]models.CommentResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toCommentResponse(row))
	}
	return items, nil
}

func (r *commentRepository) FindByPublicID(publicID string) (*models.Comment, error) {
	var row struct {
		InternalID int64     `gorm:"column:internal_id"`
		PublicID   uuid.UUID `gorm:"column:public_id"`
		CardID     int64     `gorm:"column:card_internal_id"`
		UserID     int64     `gorm:"column:user_internal_id"`
		Message    string    `gorm:"column:message"`
		CreatedAt  time.Time `gorm:"column:created_at"`
	}
	err := config.DB.Table("comments").
		Select("internal_id, public_id, card_internal_id, user_internal_id, message, created_at").
		Where("public_id = ?", publicID).
		Take(&row).Error
	if err != nil {
		return nil, err
	}
	return &models.Comment{
		InternalID: row.InternalID,
		PublicID:   row.PublicID,
		CardID:     row.CardID,
		UserID:     row.UserID,
		Message:    row.Message,
		CreatedAt:  row.CreatedAt,
	}, nil
}

func (r *commentRepository) FindResponseByPublicID(publicID string) (*models.CommentResponse, error) {
	var row commentRow
	err := baseCommentQuery().
		Where("c.public_id = ?", publicID).
		Take(&row).Error
	if err != nil {
		return nil, err
	}
	resp := toCommentResponse(row)
	return &resp, nil
}

func (r *commentRepository) Create(comment *models.Comment) error {
	return config.DB.Table("comments").Create(map[string]interface{}{
		"public_id":        comment.PublicID,
		"card_internal_id": comment.CardID,
		"user_internal_id": comment.UserID,
		"message":          comment.Message,
		"created_at":       comment.CreatedAt,
	}).Error
}

func (r *commentRepository) CreateRecord(record *models.CommentRecord) error {
	return config.DB.Table("comments").Create(map[string]interface{}{
		"public_id":        record.PublicID,
		"card_internal_id": record.CardID,
		"user_internal_id": record.UserID,
		"message":          record.Message,
		"parent_id":        record.ParentID,
		"reply_to_author":  record.ReplyToAuthor,
		"created_at":       record.CreatedAt,
	}).Error
}

func (r *commentRepository) UpdateMessage(publicID string, message string, editedAt time.Time) error {
	return config.DB.Table("comments").
		Where("public_id = ?", publicID).
		Updates(map[string]interface{}{
			"message":   message,
			"edited_at": editedAt,
		}).Error
}

func (r *commentRepository) DeleteWithReplies(publicID string) error {
	return config.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM comments WHERE parent_id = ?", publicID).Error; err != nil {
			return err
		}
		return tx.Exec("DELETE FROM comments WHERE public_id = ?", publicID).Error
	})
}
