package repository

import (
	"context"
	"time"

	"be-presensi/internal/modules/inbox/entity"

	"gorm.io/gorm"
)

type InboxRepository interface {
	WithTx(tx *gorm.DB) InboxRepository

	Create(
		ctx context.Context,
		inbox *entity.Inbox,
	) error

	FindByUserID(
		ctx context.Context,
		userID int64,
	) ([]*entity.Inbox, error)

	CountUnreadByUserID(
		ctx context.Context,
		userID int64,
	) (int64, error)

	MarkAsRead(
		ctx context.Context,
		id int64,
		userID int64,
	) error

	MarkAllAsRead(
		ctx context.Context,
		userID int64,
	) error
}

type inboxRepository struct {
	db *gorm.DB
}

func NewInboxRepository(
	db *gorm.DB,
) InboxRepository {
	return &inboxRepository{db: db}
}

func (r *inboxRepository) WithTx(
	tx *gorm.DB,
) InboxRepository {
	return &inboxRepository{db: tx}
}

func (r *inboxRepository) Create(
	ctx context.Context,
	inbox *entity.Inbox,
) error {
	return r.db.WithContext(ctx).Create(inbox).Error
}

func (r *inboxRepository) FindByUserID(
	ctx context.Context,
	userID int64,
) ([]*entity.Inbox, error) {
	var inboxes []*entity.Inbox

	err := r.db.WithContext(ctx).
		Where(
			"user_id = ? AND is_deleted = ?",
			userID,
			false,
		).
		Order("created_at DESC, id DESC").
		Find(&inboxes).Error

	if err != nil {
		return nil, err
	}

	return inboxes, nil
}

func (r *inboxRepository) CountUnreadByUserID(
	ctx context.Context,
	userID int64,
) (int64, error) {
	var count int64

	err := r.db.WithContext(ctx).
		Model(&entity.Inbox{}).
		Where(
			"user_id = ? AND is_read = ? AND is_deleted = ?",
			userID,
			false,
			false,
		).
		Count(&count).Error

	if err != nil {
		return 0, err
	}

	return count, nil
}

func (r *inboxRepository) MarkAsRead(
	ctx context.Context,
	id int64,
	userID int64,
) error {
	now := time.Now()

	result := r.db.WithContext(ctx).
		Model(&entity.Inbox{}).
		Where(
			"id = ? AND user_id = ? AND is_deleted = ?",
			id,
			userID,
			false,
		).
		Updates(map[string]interface{}{
			"is_read":    true,
			"read_at":    gorm.Expr("COALESCE(read_at, ?)", now),
			"updated_at": now,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (r *inboxRepository) MarkAllAsRead(
	ctx context.Context,
	userID int64,
) error {
	now := time.Now()

	return r.db.WithContext(ctx).
		Model(&entity.Inbox{}).
		Where(
			"user_id = ? AND is_read = ? AND is_deleted = ?",
			userID,
			false,
			false,
		).
		Updates(map[string]interface{}{
			"is_read":    true,
			"read_at":    now,
			"updated_at": now,
		}).Error
}
