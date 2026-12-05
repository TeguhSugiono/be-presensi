package entity

import "time"

type Inbox struct {
	ID            int64      `gorm:"column:id;primaryKey"`
	UserID        int64      `gorm:"column:user_id;not null"`
	ReferenceType string     `gorm:"column:reference_type;type:varchar(50);not null"`
	ReferenceID   *int64     `gorm:"column:reference_id"`
	Title         string     `gorm:"column:title;type:varchar(150);not null"`
	Message       string     `gorm:"column:message;type:text;not null"`
	IsRead        bool       `gorm:"column:is_read;not null;default:false"`
	CreatedBy     *int64     `gorm:"column:created_by"`
	CreatedAt     time.Time  `gorm:"column:created_at;not null"`
	UpdatedBy     *int64     `gorm:"column:updated_by"`
	UpdatedAt     time.Time  `gorm:"column:updated_at;not null"`
	ReadAt        *time.Time `gorm:"column:read_at"`
	IsDeleted     bool       `gorm:"column:is_deleted;not null;default:false"`
}

func (Inbox) TableName() string {
	return "inboxes"
}
