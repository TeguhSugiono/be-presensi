package dto

type CreateQuarterTaskCommentRequest struct {
	QuarterTaskDetailID int64  `json:"quarter_task_detail_id" binding:"required"`
	Comment             string `json:"comment" binding:"required"`
	Status              int16  `json:"status" binding:"required,oneof=1 2"`
}

type QuarterTaskCommentResponse struct {
	ID                  int64  `json:"id"`
	QuarterTaskDetailID int64  `json:"quarter_task_detail_id"`
	KepsekID            int64  `json:"kepsek_id"`
	Comment             string `json:"comment"`
	Status              int16  `json:"status"`
	WANotified          bool   `json:"wa_notified"`
	CreatedAt           string `json:"created_at"`
}
