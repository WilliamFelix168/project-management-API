package repositories

import (
	"time"

	"github.com/google/uuid"
	"github.com/justynwen0/project-management-API/config"
	"github.com/justynwen0/project-management-API/models"
)

type ActivityLogRepository interface {
	Create(log *models.ProjectActivityLog) error
	FindByBoardPublicID(boardPublicID string, limit, offset int) ([]models.ActivityLogResponse, int64, error)

	// Helper resolusi board (read-only ke tabel existing) untuk pencatatan
	// aktivitas dari middleware.
	FindBoardByPublicID(publicID string) (*models.Board, error)
	FindBoardByListPublicID(listPublicID string) (*models.Board, error)
	FindBoardByCardPublicID(cardPublicID string) (*models.Board, error)
}

type activityLogRepository struct {
}

func NewActivityLogRepository() ActivityLogRepository {
	return &activityLogRepository{}
}

func (r *activityLogRepository) Create(log *models.ProjectActivityLog) error {
	return config.DB.Create(log).Error
}

// activityLogRow adalah hasil JOIN project_activity_logs dengan users
// untuk kebutuhan response feed (nama user ditampilkan di aplikasi).
type activityLogRow struct {
	PublicID      uuid.UUID         `gorm:"column:public_id"`
	BoardPublicID uuid.UUID         `gorm:"column:board_public_id"`
	UserPublicID  uuid.UUID         `gorm:"column:user_public_id"`
	UserName      string            `gorm:"column:user_name"`
	ActionType    models.ActionType `gorm:"column:action_type"`
	Description   string            `gorm:"column:description"`
	Metadata      models.JSONMap    `gorm:"column:metadata"`
	CreatedAt     time.Time         `gorm:"column:created_at"`
}

func (r *activityLogRepository) FindByBoardPublicID(boardPublicID string, limit, offset int) ([]models.ActivityLogResponse, int64, error) {
	var total int64
	err := config.DB.Model(&models.ProjectActivityLog{}).
		Where("board_public_id = ?", boardPublicID).
		Count(&total).Error
	if err != nil {
		return nil, 0, err
	}

	var rows []activityLogRow
	err = config.DB.Table("project_activity_logs AS pal").
		Select("pal.public_id, pal.board_public_id, pal.user_public_id, u.name AS user_name, pal.action_type, pal.description, pal.metadata, pal.created_at").
		Joins("JOIN users u ON u.internal_id = pal.user_internal_id").
		Where("pal.board_public_id = ?", boardPublicID).
		Order("pal.created_at DESC, pal.internal_id DESC").
		Limit(limit).
		Offset(offset).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	items := make([]models.ActivityLogResponse, 0, len(rows))
	for _, row := range rows {
		metadata := row.Metadata
		if metadata == nil {
			metadata = models.JSONMap{}
		}
		items = append(items, models.ActivityLogResponse{
			ID:        row.PublicID.String(),
			ProjectID: row.BoardPublicID.String(),
			User: models.ActivityLogUser{
				ID:   row.UserPublicID.String(),
				Name: row.UserName,
			},
			ActionType:  row.ActionType,
			Description: row.Description,
			Metadata:    metadata,
			CreatedAt:   row.CreatedAt,
		})
	}
	return items, total, nil
}

func (r *activityLogRepository) FindBoardByPublicID(publicID string) (*models.Board, error) {
	var board models.Board
	err := config.DB.Where("public_id = ?", publicID).First(&board).Error
	return &board, err
}

func (r *activityLogRepository) FindBoardByListPublicID(listPublicID string) (*models.Board, error) {
	var list models.List
	if err := config.DB.Where("public_id = ?", listPublicID).First(&list).Error; err != nil {
		return nil, err
	}
	return r.FindBoardByPublicID(list.BoardPublicID.String())
}

func (r *activityLogRepository) FindBoardByCardPublicID(cardPublicID string) (*models.Board, error) {
	var card models.Card
	if err := config.DB.Where("public_id = ?", cardPublicID).First(&card).Error; err != nil {
		return nil, err
	}
	var list models.List
	if err := config.DB.Where("internal_id = ?", card.ListID).First(&list).Error; err != nil {
		return nil, err
	}
	return r.FindBoardByPublicID(list.BoardPublicID.String())
}
