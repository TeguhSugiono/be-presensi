package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"be-presensi/internal/config"
	notificationService "be-presensi/internal/modules/notification/service"
	"be-presensi/internal/modules/quarter_task_comment/dto"
	"be-presensi/internal/modules/quarter_task_comment/entity"
	quarterTaskCommentRepository "be-presensi/internal/modules/quarter_task_comment/repository"
	quarterTaskDetailRepository "be-presensi/internal/modules/quarter_task_detail/repository"
	userRepository "be-presensi/internal/modules/user/repository"

	inboxDTO "be-presensi/internal/modules/inbox/dto"
	inboxService "be-presensi/internal/modules/inbox/service"

	quarterTaskDetailEntity "be-presensi/internal/modules/quarter_task_detail/entity"

	"gorm.io/gorm"
)

var (
	ErrQuarterTaskCommentForbidden     = errors.New("forbidden to access quarter task comments")
	ErrQuarterTaskCommentRequired      = errors.New("comment is required")
	ErrQuarterTaskCommentInvalid       = errors.New("invalid quarter task comment status")
	ErrQuarterTaskCommentNotFound      = errors.New("quarter task detail not found")
	ErrQuarterTaskNotSubmitted         = errors.New("quarter task detail is not submitted")
	ErrQuarterTaskCommentOwnerNotFound = errors.New("quarter task detail owner not found")
)

// const (
// 	QuarterTaskCommentStatusApproved int16 = 1
// 	QuarterTaskCommentStatusRevision int16 = 2

// 	QuarterTaskDetailStatusApproved = "approved"
// 	QuarterTaskDetailStatusRevision = "revision"
// )

const (
	QuarterTaskCommentStatusApproved int16 = 1
	QuarterTaskCommentStatusRevision int16 = 2
)

type QuarterTaskCommentService interface {
	Create(
		ctx context.Context,
		kepsekID int64,
		req *dto.CreateQuarterTaskCommentRequest,
	) (*entity.QuarterTaskComment, error)

	GetByQuarterTaskDetailID(
		ctx context.Context,
		userID int64,
		quarterTaskDetailID int64,
	) ([]*entity.QuarterTaskComment, error)
}

type quarterTaskCommentService struct {
	db              *gorm.DB
	cfg             *config.Config
	commentRepo     quarterTaskCommentRepository.QuarterTaskCommentRepository
	detailRepo      quarterTaskDetailRepository.QuarterTaskDetailRepository
	userRepo        userRepository.UserRepository
	notificationSvc notificationService.NotificationService
	inboxSvc        *inboxService.InboxService
}

func NewQuarterTaskCommentService(
	db *gorm.DB,
	cfg *config.Config,
	commentRepo quarterTaskCommentRepository.QuarterTaskCommentRepository,
	detailRepo quarterTaskDetailRepository.QuarterTaskDetailRepository,
	userRepo userRepository.UserRepository,
	notificationSvc notificationService.NotificationService,
	inboxSvc *inboxService.InboxService,
) QuarterTaskCommentService {
	return &quarterTaskCommentService{
		db:              db,
		cfg:             cfg,
		commentRepo:     commentRepo,
		detailRepo:      detailRepo,
		userRepo:        userRepo,
		notificationSvc: notificationSvc,
		inboxSvc:        inboxSvc,
	}
}

func (s *quarterTaskCommentService) Create(
	ctx context.Context,
	kepsekID int64,
	req *dto.CreateQuarterTaskCommentRequest,
) (*entity.QuarterTaskComment, error) {
	if kepsekID <= 0 || req == nil {
		return nil, ErrQuarterTaskCommentForbidden
	}

	if req.QuarterTaskDetailID <= 0 {
		return nil, ErrQuarterTaskCommentNotFound
	}

	commentText := strings.TrimSpace(req.Comment)
	if commentText == "" {
		return nil, ErrQuarterTaskCommentRequired
	}

	if req.Status != QuarterTaskCommentStatusApproved &&
		req.Status != QuarterTaskCommentStatusRevision {
		return nil, ErrQuarterTaskCommentInvalid
	}

	// Validate Admin.
	admin, err := s.userRepo.FindByIDWithRole(kepsekID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrQuarterTaskCommentForbidden
		}
		return nil, err
	}

	if admin.Role == nil ||
		!strings.EqualFold(strings.TrimSpace(*admin.Role), "Admin") {
		return nil, ErrQuarterTaskCommentForbidden
	}

	now := time.Now()

	// detailStatus := QuarterTaskDetailStatusApproved
	// if req.Status == QuarterTaskCommentStatusRevision {
	// 	detailStatus = QuarterTaskDetailStatusRevision
	// }

	detailStatus := quarterTaskDetailEntity.QuarterTaskDetailStatusApproved

	if req.Status == QuarterTaskCommentStatusRevision {
		detailStatus = quarterTaskDetailEntity.QuarterTaskDetailStatusRevision
	}

	var comment *entity.QuarterTaskComment
	var ownerID int64

	// Update detail status and save comment atomically.
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txDetailRepo := s.detailRepo.WithTx(tx)
		txCommentRepo := s.commentRepo.WithTx(tx)

		detail, err := txDetailRepo.FindByIDForUpdate(
			ctx,
			req.QuarterTaskDetailID,
		)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrQuarterTaskCommentNotFound
			}
			return err
		}

		// if detail == nil ||
		// 	detail.Status == nil ||
		// 	*detail.Status != "submitted" {
		// 	return ErrQuarterTaskNotSubmitted
		// }

		if detail == nil ||
			detail.Status == nil ||
			*detail.Status != quarterTaskDetailEntity.QuarterTaskDetailStatusSubmitted {
			return ErrQuarterTaskNotSubmitted
		}

		if detail.UserID == nil || *detail.UserID <= 0 {
			return ErrQuarterTaskCommentOwnerNotFound
		}

		ownerID = *detail.UserID

		if err := txDetailRepo.UpdateReviewStatus(
			ctx,
			req.QuarterTaskDetailID,
			detailStatus,
			kepsekID,
			now,
		); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrQuarterTaskNotSubmitted
			}
			return err
		}

		comment = &entity.QuarterTaskComment{
			QuarterTaskDetailID: req.QuarterTaskDetailID,
			KepsekID:            kepsekID,
			Comment:             commentText,
			Status:              req.Status,
			WANotified:          false,
			CreatedBy:           &kepsekID,
			CreatedAt:           now,
			UpdatedBy:           &kepsekID,
			UpdatedAt:           now,
			IsDeleted:           false,
		}

		if err := txCommentRepo.Create(ctx, comment); err != nil {
			return err
		}

		// Buat Inbox untuk pemilik laporan.
		txInboxSvc := s.inboxSvc.WithTx(tx)

		title := "Komentar Target Triwulan"

		message := "Laporan target triwulan Anda telah disetujui oleh Admin."
		if req.Status == QuarterTaskCommentStatusRevision {
			message = "Laporan target triwulan Anda memerlukan revisi."
		}

		message += "\n\nKomentar:\n" + commentText

		inboxReq := inboxDTO.CreateInboxRequest{
			UserID:        ownerID,
			ReferenceType: "quarter_task_comment",
			ReferenceID:   &comment.ID,
			Title:         title,
			Message:       message,
		}

		if _, err := txInboxSvc.Create(ctx, inboxReq, kepsekID); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	// WhatsApp notification is processed after transaction success.
	if !s.cfg.QuarterTaskCommentWhatsAppEnabled {
		return comment, nil
	}

	owner, err := s.userRepo.FindByID(ownerID)
	if err != nil {
		log.Printf(
			"WARNING: failed to find quarter task owner. comment_id=%d user_id=%d error=%v",
			comment.ID,
			ownerID,
			err,
		)
		return comment, nil
	}

	if !owner.IsActive || strings.TrimSpace(owner.PhoneNumber) == "" {
		return comment, nil
	}

	reviewResult := "disetujui"
	if req.Status == QuarterTaskCommentStatusRevision {
		reviewResult = "memerlukan revisi"
	}

	message := fmt.Sprintf(
		"Halo %s,\n\nLaporan target triwulan Anda telah %s oleh Admin.\n\nKomentar:\n%s\n\nSilakan buka aplikasi Presensi untuk melihat detail laporan.",
		owner.FullName,
		reviewResult,
		commentText,
	)

	if err := s.notificationSvc.SendWhatsAppToUser(
		ctx,
		owner.ID,
		owner.PhoneNumber,
		message,
	); err != nil {
		log.Printf(
			"WARNING: failed to send quarter task comment WhatsApp. comment_id=%d user_id=%d error=%v",
			comment.ID,
			owner.ID,
			err,
		)
		return comment, nil
	}

	if err := s.commentRepo.UpdateWANotified(
		ctx,
		comment.ID,
		true,
	); err != nil {
		log.Printf(
			"WARNING: WhatsApp sent but failed to update wa_notified. comment_id=%d error=%v",
			comment.ID,
			err,
		)
		return comment, nil
	}

	comment.WANotified = true

	return comment, nil
}

func (s *quarterTaskCommentService) GetByQuarterTaskDetailID(
	ctx context.Context,
	userID int64,
	quarterTaskDetailID int64,
) ([]*entity.QuarterTaskComment, error) {
	if userID <= 0 {
		return nil, ErrQuarterTaskCommentForbidden
	}

	if quarterTaskDetailID <= 0 {
		return nil, ErrQuarterTaskCommentNotFound
	}

	user, err := s.userRepo.FindByIDWithRole(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrQuarterTaskCommentForbidden
		}
		return nil, err
	}

	detail, err := s.detailRepo.FindByID(
		ctx,
		quarterTaskDetailID,
	)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrQuarterTaskCommentNotFound
		}
		return nil, err
	}

	isAdmin := user.Role != nil &&
		strings.EqualFold(strings.TrimSpace(*user.Role), "Admin")

	if !isAdmin {
		isEmployee := user.Role != nil &&
			(strings.EqualFold(strings.TrimSpace(*user.Role), "Guru") ||
				strings.EqualFold(strings.TrimSpace(*user.Role), "Karyawan"))

		if !isEmployee ||
			detail.UserID == nil ||
			*detail.UserID != userID {
			return nil, ErrQuarterTaskCommentForbidden
		}
	}

	return s.commentRepo.FindByQuarterTaskDetailID(
		ctx,
		quarterTaskDetailID,
	)
}
