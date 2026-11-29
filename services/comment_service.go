package services

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/justynwen0/project-management-API/models"
	"github.com/justynwen0/project-management-API/repositories"
	"gorm.io/gorm"
)

var (
	ErrInvalidCardID          = errors.New("format id card tidak valid")
	ErrCardNotFound           = errors.New("card tidak ditemukan")
	ErrInvalidCommentID       = errors.New("format id komentar tidak valid")
	ErrCommentNotFound        = errors.New("komentar tidak ditemukan")
	ErrEmptyCommentContent    = errors.New("isi komentar wajib diisi")
	ErrInvalidParentCommentID = errors.New("format parent_id komentar tidak valid")
	ErrParentCommentNotFound  = errors.New("komentar induk tidak ditemukan pada card ini")
	ErrForbiddenCommentAction = errors.New("anda hanya dapat mengubah atau menghapus komentar milik sendiri")
)

type CommentService interface {
	ListByCard(cardPublicID string) ([]models.CommentResponse, error)
	Create(cardPublicID string, userPublicID string, req *models.CreateCommentRequest) (*models.CommentResponse, error)
	Update(commentPublicID string, userPublicID string, req *models.UpdateCommentRequest) (*models.CommentResponse, error)
	Delete(commentPublicID string, userPublicID string) error
}

type commentService struct {
	commentRepo repositories.CommentRepository
	cardRepo    repositories.CardRepository
	userRepo    repositories.UserRepository
}

func NewCommentService(
	commentRepo repositories.CommentRepository,
	cardRepo repositories.CardRepository,
	userRepo repositories.UserRepository,
) CommentService {
	return &commentService{
		commentRepo: commentRepo,
		cardRepo:    cardRepo,
		userRepo:    userRepo,
	}
}

func resolveCommentText(content string, message string) string {
	trimmed := strings.TrimSpace(content)
	if trimmed != "" {
		return trimmed
	}
	return strings.TrimSpace(message)
}

func (s *commentService) ListByCard(cardPublicID string) ([]models.CommentResponse, error) {
	if _, err := uuid.Parse(cardPublicID); err != nil {
		return nil, ErrInvalidCardID
	}
	card, err := s.cardRepo.FindByPublicID(cardPublicID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCardNotFound
		}
		return nil, err
	}
	return s.commentRepo.FindByCardInternalID(card.InternalID)
}

func (s *commentService) Create(
	cardPublicID string,
	userPublicID string,
	req *models.CreateCommentRequest,
) (*models.CommentResponse, error) {
	if _, err := uuid.Parse(cardPublicID); err != nil {
		return nil, ErrInvalidCardID
	}
	if req == nil {
		return nil, ErrEmptyCommentContent
	}
	content := resolveCommentText(req.Content, req.Message)
	if content == "" {
		return nil, ErrEmptyCommentContent
	}

	card, err := s.cardRepo.FindByPublicID(cardPublicID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCardNotFound
		}
		return nil, err
	}

	user, err := s.userRepo.FindByPublicID(userPublicID)
	if err != nil {
		return nil, err
	}

	var parentUUID *uuid.UUID
	replyToAuthor := req.ReplyToAuthor
	if req.ParentID != nil && strings.TrimSpace(*req.ParentID) != "" {
		parsedParent, err := uuid.Parse(strings.TrimSpace(*req.ParentID))
		if err != nil {
			return nil, ErrInvalidParentCommentID
		}
		parentComment, err := s.commentRepo.FindByPublicID(parsedParent.String())
		if err != nil || parentComment.CardID != card.InternalID {
			return nil, ErrParentCommentNotFound
		}
		parentUUID = &parsedParent
		if replyToAuthor == nil || strings.TrimSpace(*replyToAuthor) == "" {
			if parentResp, err := s.commentRepo.FindResponseByPublicID(parsedParent.String()); err == nil {
				authorName := parentResp.AuthorName
				replyToAuthor = &authorName
			}
		}
	}

	record := &models.CommentRecord{
		PublicID:      uuid.New(),
		CardID:        card.InternalID,
		UserID:        user.InternalID,
		Message:       content,
		ParentID:      parentUUID,
		ReplyToAuthor: replyToAuthor,
		CreatedAt:     time.Now().UTC(),
	}

	if err := s.commentRepo.CreateRecord(record); err != nil {
		return nil, err
	}
	return s.commentRepo.FindResponseByPublicID(record.PublicID.String())
}

func (s *commentService) Update(
	commentPublicID string,
	userPublicID string,
	req *models.UpdateCommentRequest,
) (*models.CommentResponse, error) {
	if _, err := uuid.Parse(commentPublicID); err != nil {
		return nil, ErrInvalidCommentID
	}
	if req == nil {
		return nil, ErrEmptyCommentContent
	}
	content := resolveCommentText(req.Content, req.Message)
	if content == "" {
		return nil, ErrEmptyCommentContent
	}

	comment, err := s.commentRepo.FindByPublicID(commentPublicID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCommentNotFound
		}
		return nil, err
	}

	user, err := s.userRepo.FindByPublicID(userPublicID)
	if err != nil {
		return nil, err
	}
	if comment.UserID != user.InternalID {
		return nil, ErrForbiddenCommentAction
	}

	if err := s.commentRepo.UpdateMessage(commentPublicID, content, time.Now().UTC()); err != nil {
		return nil, err
	}
	return s.commentRepo.FindResponseByPublicID(commentPublicID)
}

func (s *commentService) Delete(commentPublicID string, userPublicID string) error {
	if _, err := uuid.Parse(commentPublicID); err != nil {
		return ErrInvalidCommentID
	}
	comment, err := s.commentRepo.FindByPublicID(commentPublicID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCommentNotFound
		}
		return err
	}

	user, err := s.userRepo.FindByPublicID(userPublicID)
	if err != nil {
		return err
	}
	if comment.UserID != user.InternalID {
		return ErrForbiddenCommentAction
	}

	return s.commentRepo.DeleteWithReplies(commentPublicID)
}
