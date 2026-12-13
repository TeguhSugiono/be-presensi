package entity

import (
	"time"

	"gorm.io/datatypes"
)

type AttendanceLog struct {
	ID             int64          `gorm:"column:id;primaryKey"`
	AttendanceID   *int64         `gorm:"column:attendance_id"`
	UserID         int64          `gorm:"column:user_id;not null"`
	AttendanceDate time.Time      `gorm:"column:attendance_date;type:date;not null"`
	AttendanceType string         `gorm:"column:attendance_type;type:varchar(20);not null"`
	OldData        datatypes.JSON `gorm:"column:old_data;type:jsonb"`
	NewData        datatypes.JSON `gorm:"column:new_data;type:jsonb"`
	Description    *string        `gorm:"column:description;type:text"`
	ChangedBy      int64          `gorm:"column:changed_by;not null"`
	ChangedAt      time.Time      `gorm:"column:changed_at;not null"`
}

func (AttendanceLog) TableName() string {
	return "attendance_logs"
}
