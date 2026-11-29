package services

import (
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/justynwen0/project-management-API/models"
	"github.com/justynwen0/project-management-API/repositories"
	"github.com/justynwen0/project-management-API/utils"
)

const (
	DefaultAvatarColor   int64 = 4281621447
	MaxAvatarBase64Chars int   = 400000
)

type UserService interface {
	Register(user *models.User) error
	Login(email, password string) (*models.User, error)
	GetByID(id uint) (*models.User, error)
	GetByPublicID(id string) (*models.User, error)
	GetAllPagination(filter, sort string, limit, offset int) ([]models.User, int64, error)
	Update(user *models.User) error
	UpdateProfile(publicID string, req *models.UpdateProfileRequest) error
	Delete(id uint) error
}

type userService struct {
	repo repositories.UserRepository
}

func NewUserService(repo repositories.UserRepository) UserService {
	return &userService{repo}
}

func (s *userService) Register(user *models.User) error {
	existingUser, _ := s.repo.FindByEmail(user.Email)
	if existingUser.InternalID != 0 {
		return errors.New("email already registered")
	}
	hased, err := utils.HashPassword(user.Password)
	if err != nil {
		return err
	}

	user.Password = hased
	user.Role = "user"
	user.PublicID = uuid.New()

	return s.repo.Create(user)
}

func (s *userService) Login(email, password string) (*models.User, error) {
	user, err := s.repo.FindByEmail(email)
	if err != nil {
		return nil, errors.New("invalid credential")
	}
	if !utils.CheckPasswordHash(password, user.Password) {
		return nil, errors.New("invalid credential")
	}
	return user, nil

}
func (s *userService) GetByID(id uint) (*models.User, error) {
	return s.repo.FindByID(id)
}
func (s *userService) GetByPublicID(id string) (*models.User, error) {
	return s.repo.FindByPublicID(id)
}
func (s *userService) GetAllPagination(filter, sort string, limit, offset int) ([]models.User, int64, error) {
	return s.repo.FindAllPagination(filter, sort, limit, offset)
}
func (s *userService) Update(user *models.User) error {
	return s.repo.Update(user)
}

func (s *userService) UpdateProfile(publicID string, req *models.UpdateProfileRequest) error {
	if req == nil {
		return errors.New("request body is required")
	}

	fields := make(map[string]interface{})
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if trimmed == "" {
			return errors.New("nama lengkap wajib diisi")
		}
		fields["name"] = trimmed
	}
	if req.JobRole != nil {
		fields["job_role"] = strings.TrimSpace(*req.JobRole)
	}
	if req.Phone != nil {
		fields["phone"] = strings.TrimSpace(*req.Phone)
	}
	if req.Bio != nil {
		fields["bio"] = strings.TrimSpace(*req.Bio)
	}
	if req.AvatarColor != nil && *req.AvatarColor != 0 {
		fields["avatar_color"] = *req.AvatarColor
	}
	if req.AvatarPreset != nil {
		preset := strings.TrimSpace(*req.AvatarPreset)
		if preset == "" {
			preset = "initials"
		}
		fields["avatar_preset"] = preset
	}
	if req.AvatarBase64 != nil {
		encoded := strings.TrimSpace(*req.AvatarBase64)
		if len(encoded) > MaxAvatarBase64Chars {
			return errors.New("ukuran foto profil melebihi batas")
		}
		fields["avatar_base64"] = encoded
		if req.HasCustomAvatar == nil {
			fields["has_custom_avatar"] = encoded != ""
		}
	}
	if req.HasCustomAvatar != nil {
		fields["has_custom_avatar"] = *req.HasCustomAvatar
	}

	return s.repo.UpdateProfileFields(publicID, fields)
}

func (s *userService) Delete(id uint) error {
	return s.repo.Delete(id)
}
