package services

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/justynwen0/project-management-API/models"
	"gorm.io/gorm"
)

type stubUserRepo struct {
	usersByPub  map[string]*models.User
	lastUpdates map[string]interface{}
}

func newStubUserRepo(users ...*models.User) *stubUserRepo {
	m := make(map[string]*models.User)
	for _, u := range users {
		m[u.PublicID.String()] = u
	}
	return &stubUserRepo{usersByPub: m}
}

func (s *stubUserRepo) Create(user *models.User) error                  { return nil }
func (s *stubUserRepo) FindByEmail(email string) (*models.User, error) { return nil, gorm.ErrRecordNotFound }
func (s *stubUserRepo) FindByID(id uint) (*models.User, error)         { return nil, gorm.ErrRecordNotFound }
func (s *stubUserRepo) FindByPublicID(publicID string) (*models.User, error) {
	u, ok := s.usersByPub[publicID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return u, nil
}
func (s *stubUserRepo) FindAllPagination(filter, sort string, limit, offset int) ([]models.User, int64, error) {
	return nil, 0, nil
}
func (s *stubUserRepo) Update(user *models.User) error { return nil }
func (s *stubUserRepo) UpdateProfileFields(publicID string, fields map[string]interface{}) error {
	if _, ok := s.usersByPub[publicID]; !ok {
		return gorm.ErrRecordNotFound
	}
	s.lastUpdates = fields
	return nil
}
func (s *stubUserRepo) Delete(id uint) error { return nil }

type stubCardRepo struct {
	cardsByPub map[string]*models.Card
}

func newStubCardRepo(cards ...*models.Card) *stubCardRepo {
	m := make(map[string]*models.Card)
	for _, c := range cards {
		m[c.PublicID.String()] = c
	}
	return &stubCardRepo{cardsByPub: m}
}

func (s *stubCardRepo) Create(card *models.Card) error                     { return nil }
func (s *stubCardRepo) Update(card *models.Card) error                     { return nil }
func (s *stubCardRepo) Delete(id uint) error                               { return nil }
func (s *stubCardRepo) FindByID(id uint) (*models.Card, error)             { return nil, gorm.ErrRecordNotFound }
func (s *stubCardRepo) FindByListID(listID string) ([]models.Card, error)  { return nil, nil }
func (s *stubCardRepo) FindCardPositionByListID(id int64) (*models.CardPosition, error) {
	return nil, gorm.ErrRecordNotFound
}
func (s *stubCardRepo) UpdatePosition(listID string, position []string) error              { return nil }
func (s *stubCardRepo) AddAssignees(cardID uint, userIDs []uint) error                     { return nil }
func (s *stubCardRepo) RemoveAssignees(cardID uint, userIDs []uint) error                  { return nil }
func (s *stubCardRepo) AddAssigneesByPublicID(publicID string, userUUIDs []string) error   { return nil }
func (s *stubCardRepo) CountAllCards() (int64, error)                                      { return 0, nil }
func (s *stubCardRepo) CountOverdueCards(now string) (int64, error)                        { return 0, nil }
func (s *stubCardRepo) GetTaskCountByAssignee() ([]models.AssigneeTaskCount, error)        { return nil, nil }
func (s *stubCardRepo) GetTaskPercentage() ([]models.TaskPercentage, error)                { return nil, nil }
func (s *stubCardRepo) FindByPublicID(publicID string) (*models.Card, error) {
	c, ok := s.cardsByPub[publicID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return c, nil
}

type stubCommentRepo struct {
	comments map[string]*models.CommentRecord
	users    map[int64]*models.User
	cards    map[int64]*models.Card
}

func newStubCommentRepo(users []*models.User, cards []*models.Card) *stubCommentRepo {
	um := make(map[int64]*models.User)
	for _, u := range users {
		um[u.InternalID] = u
	}
	cm := make(map[int64]*models.Card)
	for _, c := range cards {
		cm[c.InternalID] = c
	}
	return &stubCommentRepo{
		comments: make(map[string]*models.CommentRecord),
		users:    um,
		cards:    cm,
	}
}

func (s *stubCommentRepo) toResp(c *models.CommentRecord) models.CommentResponse {
	u := s.users[c.UserID]
	card := s.cards[c.CardID]
	var parentID *string
	if c.ParentID != nil {
		val := c.ParentID.String()
		parentID = &val
	}
	return models.CommentResponse{
		ID:            c.PublicID.String(),
		TaskID:        card.PublicID.String(),
		AuthorID:      u.PublicID.String(),
		AuthorName:    u.Name,
		AuthorEmail:   u.Email,
		AuthorRole:    u.JobRole,
		AuthorColor:   u.AvatarColor,
		AuthorPreset:  u.AvatarPreset,
		Content:       c.Message,
		ParentID:      parentID,
		ReplyToAuthor: c.ReplyToAuthor,
		CreatedAt:     c.CreatedAt,
		EditedAt:      c.EditedAt,
	}
}

func (s *stubCommentRepo) FindByCardInternalID(cardInternalID int64) ([]models.CommentResponse, error) {
	var out []models.CommentResponse
	for _, c := range s.comments {
		if c.CardID == cardInternalID {
			out = append(out, s.toResp(c))
		}
	}
	return out, nil
}

func (s *stubCommentRepo) FindByPublicID(publicID string) (*models.Comment, error) {
	c, ok := s.comments[publicID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return &models.Comment{
		InternalID: c.InternalID,
		PublicID:   c.PublicID,
		CardID:     c.CardID,
		UserID:     c.UserID,
		Message:    c.Message,
		CreatedAt:  c.CreatedAt,
	}, nil
}

func (s *stubCommentRepo) FindResponseByPublicID(publicID string) (*models.CommentResponse, error) {
	c, ok := s.comments[publicID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	resp := s.toResp(c)
	return &resp, nil
}

func (s *stubCommentRepo) CreateRecord(record *models.CommentRecord) error {
	s.comments[record.PublicID.String()] = record
	return nil
}

func (s *stubCommentRepo) UpdateMessage(publicID string, message string, editedAt time.Time) error {
	c, ok := s.comments[publicID]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	c.Message = message
	c.EditedAt = &editedAt
	return nil
}

func (s *stubCommentRepo) DeleteWithReplies(publicID string) error {
	for id, c := range s.comments {
		if c.ParentID != nil && c.ParentID.String() == publicID {
			delete(s.comments, id)
		}
	}
	delete(s.comments, publicID)
	return nil
}

func strPtr(s string) *string { return &s }
func int64Ptr(v int64) *int64 { return &v }
func boolPtr(v bool) *bool    { return &v }

func TestUserServiceUpdateProfile(t *testing.T) {
	userPub := uuid.New()
	user := &models.User{InternalID: 1, PublicID: userPub, Name: "JK", Email: "jk@example.com", Role: "user"}
	repo := newStubUserRepo(user)
	svc := NewUserService(repo)

	if err := svc.UpdateProfile(userPub.String(), &models.UpdateProfileRequest{Name: strPtr("   ")}); err == nil {
		t.Fatal("expected error for blank name")
	}

	oversized := strings.Repeat("a", MaxAvatarBase64Chars+1)
	if err := svc.UpdateProfile(userPub.String(), &models.UpdateProfileRequest{AvatarBase64: &oversized}); err == nil {
		t.Fatal("expected error for oversized avatar_base64")
	}

	err := svc.UpdateProfile(userPub.String(), &models.UpdateProfileRequest{
		Name:            strPtr("Felix JK"),
		JobRole:         strPtr("Mobile Developer"),
		Phone:           strPtr("0812345"),
		Bio:             strPtr("Flutter + Go"),
		AvatarColor:     int64Ptr(4281621447),
		AvatarPreset:    strPtr("developer"),
		AvatarBase64:    strPtr(""),
		HasCustomAvatar: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.lastUpdates["job_role"] != "Mobile Developer" {
		t.Fatalf("expected job_role to be updated, got %v", repo.lastUpdates["job_role"])
	}
	if _, touchesAuthRole := repo.lastUpdates["role"]; touchesAuthRole {
		t.Fatal("auth role must not be modified by UpdateProfile")
	}
}

func TestCommentServiceLifecycleAndOwnership(t *testing.T) {
	author := &models.User{
		InternalID:   1,
		PublicID:     uuid.New(),
		Name:         "JK",
		Email:        "jk@example.com",
		JobRole:      "Mobile Developer",
		AvatarColor:  4281621447,
		AvatarPreset: "initials",
	}
	otherUser := &models.User{
		InternalID: 2,
		PublicID:   uuid.New(),
		Name:       "Jerry",
		Email:      "jerry@example.com",
	}
	card := &models.Card{InternalID: 10, PublicID: uuid.New(), Title: "Task 1"}

	userRepo := newStubUserRepo(author, otherUser)
	cardRepo := newStubCardRepo(card)
	commentRepo := newStubCommentRepo([]*models.User{author, otherUser}, []*models.Card{card})
	svc := NewCommentService(commentRepo, cardRepo, userRepo)

	created, err := svc.Create(card.PublicID.String(), author.PublicID.String(), &models.CreateCommentRequest{
		Content: "Halo tim!",
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if created.Content != "Halo tim!" || created.AuthorRole != "Mobile Developer" {
		t.Fatalf("unexpected created response: %+v", created)
	}

	reply, err := svc.Create(card.PublicID.String(), otherUser.PublicID.String(), &models.CreateCommentRequest{
		Content:  "Siap!",
		ParentID: &created.ID,
	})
	if err != nil {
		t.Fatalf("reply create failed: %v", err)
	}
	if reply.ParentID == nil || *reply.ParentID != created.ID {
		t.Fatalf("expected reply parent_id=%s, got %v", created.ID, reply.ParentID)
	}
	if reply.ReplyToAuthor == nil || *reply.ReplyToAuthor != "JK" {
		t.Fatalf("expected reply_to_author=JK, got %v", reply.ReplyToAuthor)
	}

	if _, err := svc.Update(created.ID, otherUser.PublicID.String(), &models.UpdateCommentRequest{Content: "Hacked"}); !errors.Is(err, ErrForbiddenCommentAction) {
		t.Fatalf("expected ErrForbiddenCommentAction on foreign edit, got %v", err)
	}

	edited, err := svc.Update(created.ID, author.PublicID.String(), &models.UpdateCommentRequest{Content: "Halo tim (updated)!"})
	if err != nil || edited.EditedAt == nil || edited.Content != "Halo tim (updated)!" {
		t.Fatalf("edit failed: edited=%+v err=%v", edited, err)
	}

	if err := svc.Delete(created.ID, otherUser.PublicID.String()); !errors.Is(err, ErrForbiddenCommentAction) {
		t.Fatalf("expected ErrForbiddenCommentAction on foreign delete, got %v", err)
	}

	if err := svc.Delete(created.ID, author.PublicID.String()); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	remaining, err := svc.ListByCard(card.PublicID.String())
	if err != nil || len(remaining) != 0 {
		t.Fatalf("expected parent and reply to be deleted, remaining=%d err=%v", len(remaining), err)
	}
}
