package routes

import (
	"be-presensi/internal/modules/auth/middleware"
	"be-presensi/internal/modules/quarter_task_comment/handler"
	roleRepository "be-presensi/internal/modules/role/repository"
	userRepository "be-presensi/internal/modules/user/repository"

	"github.com/gin-gonic/gin"
)

func RegisterQuarterTaskCommentRoutes(
	router *gin.Engine,
	quarterTaskCommentHandler *handler.QuarterTaskCommentHandler,
	userRepo userRepository.UserRepository,
	roleRepo roleRepository.RoleRepository,
) {
	group := router.Group("/api/quarter-task-details")
	group.Use(middleware.AuthMiddleware())

	// Admin: memberikan review terhadap submission.
	group.POST(
		"/comments",
		middleware.AdminMiddleware(userRepo, roleRepo),
		quarterTaskCommentHandler.Create,
	)

	// Admin, Guru, dan Karyawan: melihat riwayat komentar
	// sesuai hak akses yang divalidasi oleh service.
	group.GET(
		"/:id/comments",
		quarterTaskCommentHandler.GetByQuarterTaskDetailID,
	)
}
