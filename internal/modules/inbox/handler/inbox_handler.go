package handler

import (
	"errors"
	"net/http"
	"strconv"

	"be-presensi/internal/modules/auth/middleware"
	"be-presensi/internal/modules/inbox/dto"
	"be-presensi/internal/modules/inbox/entity"
	"be-presensi/internal/modules/inbox/service"
	"be-presensi/internal/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type InboxHandler struct {
	service *service.InboxService
}

func NewInboxHandler(
	inboxService *service.InboxService,
) *InboxHandler {
	return &InboxHandler{
		service: inboxService,
	}
}

func (h *InboxHandler) GetMyInboxes(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(
			c,
			http.StatusUnauthorized,
			"invalid authenticated user",
		)
		return
	}

	inboxes, err := h.service.GetMyInboxes(
		c.Request.Context(),
		userID,
	)
	if err != nil {
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve inboxes",
		)
		return
	}

	responses := make([]dto.InboxResponse, 0, len(inboxes))

	for _, inbox := range inboxes {
		responses = append(
			responses,
			toInboxResponse(inbox),
		)
	}

	response.Success(
		c,
		http.StatusOK,
		"inboxes retrieved successfully",
		responses,
	)
}

func (h *InboxHandler) GetUnreadCount(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(
			c,
			http.StatusUnauthorized,
			"invalid authenticated user",
		)
		return
	}

	count, err := h.service.GetUnreadCount(
		c.Request.Context(),
		userID,
	)
	if err != nil {
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve unread inbox count",
		)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"unread inbox count retrieved successfully",
		gin.H{
			"unread_count": count,
		},
	)
}

func (h *InboxHandler) MarkAsRead(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(
			c,
			http.StatusUnauthorized,
			"invalid authenticated user",
		)
		return
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid inbox id",
		)
		return
	}

	if err := h.service.MarkAsRead(
		c.Request.Context(),
		id,
		userID,
	); err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"inbox marked as read successfully",
		[]interface{}{},
	)
}

func (h *InboxHandler) MarkAllAsRead(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(
			c,
			http.StatusUnauthorized,
			"invalid authenticated user",
		)
		return
	}

	if err := h.service.MarkAllAsRead(
		c.Request.Context(),
		userID,
	); err != nil {
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to mark all inboxes as read",
		)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"all inboxes marked as read successfully",
		[]interface{}{},
	)
}

func toInboxResponse(
	inbox *entity.Inbox,
) dto.InboxResponse {
	readAt := ""

	if inbox.ReadAt != nil {
		readAt = inbox.ReadAt.Format("2006-01-02 15:04:05")
	}

	return dto.InboxResponse{
		ID:            inbox.ID,
		UserID:        inbox.UserID,
		ReferenceType: inbox.ReferenceType,
		ReferenceID:   inbox.ReferenceID,
		Title:         inbox.Title,
		Message:       inbox.Message,
		IsRead:        inbox.IsRead,
		CreatedAt:     inbox.CreatedAt.Format("2006-01-02 15:04:05"),
		ReadAt:        readAt,
	}
}

func (h *InboxHandler) handleError(
	c *gin.Context,
	err error,
) {
	switch {
	case errors.Is(err, service.ErrInboxNotFound),
		errors.Is(err, gorm.ErrRecordNotFound):
		response.Error(
			c,
			http.StatusNotFound,
			"inbox not found",
		)

	default:
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to update inbox",
		)
	}
}
