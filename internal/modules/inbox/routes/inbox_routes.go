package routes

import (
	"be-presensi/internal/modules/auth/middleware"
	"be-presensi/internal/modules/inbox/handler"

	"github.com/gin-gonic/gin"
)

func RegisterInboxRoutes(
	router *gin.Engine,
	inboxHandler *handler.InboxHandler,
) {
	group := router.Group("/api/inboxes")
	group.Use(middleware.AuthMiddleware())

	group.GET(
		"",
		inboxHandler.GetMyInboxes,
	)

	group.GET(
		"/unread-count",
		inboxHandler.GetUnreadCount,
	)

	group.PATCH(
		"/:id/read",
		inboxHandler.MarkAsRead,
	)

	group.PATCH(
		"/read-all",
		inboxHandler.MarkAllAsRead,
	)
}
