package services

import (
	"errors"

	"github.com/google/uuid"
	"github.com/justynwen0/project-management-API/models"
	"github.com/justynwen0/project-management-API/repositories"
	"gorm.io/gorm"
)

const (
	DefaultActivityPage  = 1
	DefaultActivityLimit = 20
	MaxActivityLimit     = 100
)

var (
	ErrBoardNotFoundForActivity = errors.New("board tidak ditemukan")
	ErrInvalidBoardID           = errors.New("format board id tidak valid")
)

type ActivityLogService interface {
	GetBoardActivities(boardPublicID string, page, limit int) ([]models.ActivityLogResponse, int64, int, error)
	RecordActivity(board *models.Board, userInternalID int64, userPublicID uuid.UUID, actionType models.ActionType, description string, metadata map[string]any) error
}

type activityLogService struct {
	repo repositories.ActivityLogRepository
}

func NewActivityLogService(repo repositories.ActivityLogRepository) ActivityLogService {
	return &activityLogService{repo: repo}
}

// GetBoardActivities mengembalikan satu halaman feed aktivitas untuk sebuah
// board beserta total data dan total halaman.
func (s *activityLogService) GetBoardActivities(boardPublicID string, page, limit int) ([]models.ActivityLogResponse, int64, int, error) {
	if _, err := uuid.Parse(boardPublicID); err != nil {
		return nil, 0, 0, ErrInvalidBoardID
	}
	if page < 1 {
		page = DefaultActivityPage
	}
	if limit < 1 {
		limit = DefaultActivityLimit
	}
	if limit > MaxActivityLimit {
		limit = MaxActivityLimit
	}

	if _, err := s.repo.FindBoardByPublicID(boardPublicID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, 0, ErrBoardNotFoundForActivity
		}
		return nil, 0, 0, err
	}

	offset := (page - 1) * limit
	items, total, err := s.repo.FindByBoardPublicID(boardPublicID, limit, offset)
	if err != nil {
		return nil, 0, 0, err
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}
	return items, total, totalPages, nil
}

// RecordActivity menyimpan satu entri aktivitas. Dipakai oleh middleware
// pencatat aktivitas; error dikembalikan agar pemanggil bisa memutuskan
// (middleware mengabaikannya agar request utama tidak pernah terganggu).
func (s *activityLogService) RecordActivity(board *models.Board, userInternalID int64, userPublicID uuid.UUID, actionType models.ActionType, description string, metadata map[string]any) error {
	if board == nil || !actionType.IsValid() {
		return nil
	}
	entry := &models.ProjectActivityLog{
		BoardInternalID: board.InternalID,
		BoardPublicID:   board.PublicID,
		UserInternalID:  userInternalID,
		UserPublicID:    userPublicID,
		ActionType:      actionType,
		Description:     description,
		Metadata:        models.SanitizeMetadata(metadata),
	}
	return s.repo.Create(entry)
}
