package repository

import (
	"context"

	"be-presensi/internal/modules/attendance/entity"

	"gorm.io/gorm"
)

type AttendanceLogRepository interface {
	WithTx(tx *gorm.DB) AttendanceLogRepository
	Create(ctx context.Context, log *entity.AttendanceLog) error
}

type attendanceLogRepository struct {
	db *gorm.DB
}

func NewAttendanceLogRepository(db *gorm.DB) AttendanceLogRepository {
	return &attendanceLogRepository{db: db}
}

func (r *attendanceLogRepository) WithTx(tx *gorm.DB) AttendanceLogRepository {
	return &attendanceLogRepository{db: tx}
}

func (r *attendanceLogRepository) Create(
	ctx context.Context,
	log *entity.AttendanceLog,
) error {
	return r.db.WithContext(ctx).Create(log).Error
}
