package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"be-presensi/internal/modules/inbox/dto"
	"be-presensi/internal/modules/inbox/entity"
	inboxRepository "be-presensi/internal/modules/inbox/repository"

	"gorm.io/gorm"
)

var (
	ErrInboxUserRequired      = errors.New("inbox user is required")
	ErrInboxReferenceRequired = errors.New("inbox reference type is required")
	ErrInboxTitleRequired     = errors.New("inbox title is required")
	ErrInboxMessageRequired   = errors.New("inbox message is required")
	ErrInboxNotFound          = errors.New("inbox not found")
)

type InboxService struct {
	inboxRepo inboxRepository.InboxRepository
}

func NewInboxService(
	inboxRepo inboxRepository.InboxRepository,
) *InboxService {
	return &InboxService{
		inboxRepo: inboxRepo,
	}
}

func (s *InboxService) WithTx(
	tx *gorm.DB,
) *InboxService {
	return &InboxService{
		inboxRepo: s.inboxRepo.WithTx(tx),
	}
}

func (s *InboxService) Create(
	ctx context.Context,
	req dto.CreateInboxRequest,
	createdBy int64,
) (*entity.Inbox, error) {
	req.ReferenceType = strings.TrimSpace(req.ReferenceType)
	req.Title = strings.TrimSpace(req.Title)
	req.Message = strings.TrimSpace(req.Message)

	if req.UserID <= 0 {
		return nil, ErrInboxUserRequired
	}

	if req.ReferenceType == "" {
		return nil, ErrInboxReferenceRequired
	}

	if req.Title == "" {
		return nil, ErrInboxTitleRequired
	}

	if req.Message == "" {
		return nil, ErrInboxMessageRequired
	}

	now := time.Now()

	inbox := &entity.Inbox{
		UserID:        req.UserID,
		ReferenceType: req.ReferenceType,
		ReferenceID:   req.ReferenceID,
		Title:         req.Title,
		Message:       req.Message,
		IsRead:        false,
		CreatedBy:     &createdBy,
		CreatedAt:     now,
		UpdatedBy:     &createdBy,
		UpdatedAt:     now,
		IsDeleted:     false,
	}

	if err := s.inboxRepo.Create(ctx, inbox); err != nil {
		return nil, err
	}

	return inbox, nil
}

func (s *InboxService) GetMyInboxes(
	ctx context.Context,
	userID int64,
) ([]*entity.Inbox, error) {
	if userID <= 0 {
		return nil, ErrInboxUserRequired
	}

	return s.inboxRepo.FindByUserID(ctx, userID)
}

func (s *InboxService) GetUnreadCount(
	ctx context.Context,
	userID int64,
) (int64, error) {
	if userID <= 0 {
		return 0, ErrInboxUserRequired
	}

	return s.inboxRepo.CountUnreadByUserID(ctx, userID)
}

func (s *InboxService) MarkAsRead(
	ctx context.Context,
	id int64,
	userID int64,
) error {
	if id <= 0 || userID <= 0 {
		return ErrInboxNotFound
	}

	err := s.inboxRepo.MarkAsRead(ctx, id, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrInboxNotFound
	}

	return err
}

func (s *InboxService) MarkAllAsRead(
	ctx context.Context,
	userID int64,
) error {
	if userID <= 0 {
		return ErrInboxUserRequired
	}

	return s.inboxRepo.MarkAllAsRead(ctx, userID)
}
