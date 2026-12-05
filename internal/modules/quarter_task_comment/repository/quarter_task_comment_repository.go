package repository

import (
	"context"

	"be-presensi/internal/modules/quarter_task_comment/entity"

	"gorm.io/gorm"
)

type QuarterTaskCommentRepository interface {
	WithTx(tx *gorm.DB) QuarterTaskCommentRepository

	Create(
		ctx context.Context,
		comment *entity.QuarterTaskComment,
	) error

	FindByQuarterTaskDetailID(
		ctx context.Context,
		quarterTaskDetailID int64,
	) ([]*entity.QuarterTaskComment, error)

	UpdateWANotified(
		ctx context.Context,
		id int64,
		notified bool,
	) error
}

type quarterTaskCommentRepository struct {
	db *gorm.DB
}

func NewQuarterTaskCommentRepository(
	db *gorm.DB,
) QuarterTaskCommentRepository {
	return &quarterTaskCommentRepository{db: db}
}

func (r *quarterTaskCommentRepository) WithTx(
	tx *gorm.DB,
) QuarterTaskCommentRepository {
	return &quarterTaskCommentRepository{db: tx}
}

func (r *quarterTaskCommentRepository) Create(
	ctx context.Context,
	comment *entity.QuarterTaskComment,
) error {
	return r.db.WithContext(ctx).Create(comment).Error
}

func (r *quarterTaskCommentRepository) FindByQuarterTaskDetailID(
	ctx context.Context,
	quarterTaskDetailID int64,
) ([]*entity.QuarterTaskComment, error) {
	var comments []*entity.QuarterTaskComment

	err := r.db.WithContext(ctx).
		Where(
			"quarter_task_detail_id = ? AND is_deleted = ?",
			quarterTaskDetailID,
			false,
		).
		Order("created_at ASC, id ASC").
		Find(&comments).Error

	if err != nil {
		return nil, err
	}

	return comments, nil
}

func (r *quarterTaskCommentRepository) UpdateWANotified(
	ctx context.Context,
	id int64,
	notified bool,
) error {
	result := r.db.WithContext(ctx).
		Model(&entity.QuarterTaskComment{}).
		Where("id = ? AND is_deleted = ?", id, false).
		Update("wa_notified", notified)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}
