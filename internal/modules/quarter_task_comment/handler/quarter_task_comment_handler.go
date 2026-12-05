package handler

import (
	"errors"
	"net/http"
	"strconv"

	"be-presensi/internal/modules/auth/middleware"
	"be-presensi/internal/modules/quarter_task_comment/dto"
	"be-presensi/internal/modules/quarter_task_comment/entity"
	"be-presensi/internal/modules/quarter_task_comment/service"
	"be-presensi/internal/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type QuarterTaskCommentHandler struct {
	service service.QuarterTaskCommentService
}

func NewQuarterTaskCommentHandler(
	quarterTaskCommentService service.QuarterTaskCommentService,
) *QuarterTaskCommentHandler {
	return &QuarterTaskCommentHandler{
		service: quarterTaskCommentService,
	}
}

func (h *QuarterTaskCommentHandler) Create(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(
			c,
			http.StatusUnauthorized,
			"invalid authenticated user",
		)
		return
	}

	var req dto.CreateQuarterTaskCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid quarter task comment request",
		)
		return
	}

	comment, err := h.service.Create(
		c.Request.Context(),
		userID,
		&req,
	)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusCreated,
		"quarter task comment created successfully",
		toQuarterTaskCommentResponse(comment),
	)
}

func (h *QuarterTaskCommentHandler) GetByQuarterTaskDetailID(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(
			c,
			http.StatusUnauthorized,
			"invalid authenticated user",
		)
		return
	}

	detailID, err := strconv.ParseInt(
		c.Param("id"),
		10,
		64,
	)
	if err != nil || detailID <= 0 {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid quarter task detail id",
		)
		return
	}

	comments, err := h.service.GetByQuarterTaskDetailID(
		c.Request.Context(),
		userID,
		detailID,
	)
	if err != nil {
		h.handleError(c, err)
		return
	}

	responses := make([]dto.QuarterTaskCommentResponse, 0, len(comments))

	for _, comment := range comments {
		responses = append(
			responses,
			toQuarterTaskCommentResponse(comment),
		)
	}

	response.Success(
		c,
		http.StatusOK,
		"quarter task comments retrieved successfully",
		responses,
	)
}

func toQuarterTaskCommentResponse(
	comment *entity.QuarterTaskComment,
) dto.QuarterTaskCommentResponse {
	return dto.QuarterTaskCommentResponse{
		ID:                  comment.ID,
		QuarterTaskDetailID: comment.QuarterTaskDetailID,
		KepsekID:            comment.KepsekID,
		Comment:             comment.Comment,
		Status:              comment.Status,
		WANotified:          comment.WANotified,
		CreatedAt:           comment.CreatedAt.Format("2006-01-02 15:04:05"),
	}
}

func (h *QuarterTaskCommentHandler) handleError(
	c *gin.Context,
	err error,
) {
	switch {
	case errors.Is(err, service.ErrQuarterTaskCommentForbidden):
		response.Error(
			c,
			http.StatusForbidden,
			err.Error(),
		)

	case errors.Is(err, service.ErrQuarterTaskCommentNotFound),
		errors.Is(err, service.ErrQuarterTaskCommentOwnerNotFound),
		errors.Is(err, gorm.ErrRecordNotFound):
		response.Error(
			c,
			http.StatusNotFound,
			err.Error(),
		)

	case errors.Is(err, service.ErrQuarterTaskNotSubmitted):
		response.Error(
			c,
			http.StatusConflict,
			err.Error(),
		)

	case errors.Is(err, service.ErrQuarterTaskCommentRequired),
		errors.Is(err, service.ErrQuarterTaskCommentInvalid):
		response.Error(
			c,
			http.StatusBadRequest,
			err.Error(),
		)

	default:
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to process quarter task comment",
		)
	}
}
