package dto

type CreateInboxRequest struct {
	UserID        int64  `json:"user_id" binding:"required"`
	ReferenceType string `json:"reference_type" binding:"required"`
	ReferenceID   *int64 `json:"reference_id"`
	Title         string `json:"title" binding:"required"`
	Message       string `json:"message" binding:"required"`
}

type InboxResponse struct {
	ID            int64  `json:"id"`
	UserID        int64  `json:"user_id"`
	ReferenceType string `json:"reference_type"`
	ReferenceID   *int64 `json:"reference_id"`
	Title         string `json:"title"`
	Message       string `json:"message"`
	IsRead        bool   `json:"is_read"`
	CreatedAt     string `json:"created_at"`
	ReadAt        string `json:"read_at"`
}
