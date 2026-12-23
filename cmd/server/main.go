package main

import (
	"net/http"

	"be-presensi/internal/config"
	"be-presensi/internal/database"

	roleHandler "be-presensi/internal/modules/role/handler"
	roleRepository "be-presensi/internal/modules/role/repository"
	roleRoutes "be-presensi/internal/modules/role/routes"
	roleService "be-presensi/internal/modules/role/service"

	workScheduleHandler "be-presensi/internal/modules/work_schedule/handler"
	workScheduleRepository "be-presensi/internal/modules/work_schedule/repository"
	workScheduleRoutes "be-presensi/internal/modules/work_schedule/routes"
	workScheduleService "be-presensi/internal/modules/work_schedule/service"

	userHandler "be-presensi/internal/modules/user/handler"
	userRepository "be-presensi/internal/modules/user/repository"
	userRoutes "be-presensi/internal/modules/user/routes"
	userService "be-presensi/internal/modules/user/service"

	authHandler "be-presensi/internal/modules/auth/handler"
	authRoutes "be-presensi/internal/modules/auth/routes"
	authService "be-presensi/internal/modules/auth/service"

	schoolLocationHandler "be-presensi/internal/modules/school_location/handler"
	schoolLocationRepository "be-presensi/internal/modules/school_location/repository"
	schoolLocationRoutes "be-presensi/internal/modules/school_location/routes"
	schoolLocationService "be-presensi/internal/modules/school_location/service"

	attendanceHandler "be-presensi/internal/modules/attendance/handler"
	attendanceRepository "be-presensi/internal/modules/attendance/repository"
	attendanceRoutes "be-presensi/internal/modules/attendance/routes"
	attendanceService "be-presensi/internal/modules/attendance/service"

	dailyActivityRepository "be-presensi/internal/modules/daily_activity/repository"

	dailyActivityHandler "be-presensi/internal/modules/daily_activity/handler"
	dailyActivityRoutes "be-presensi/internal/modules/daily_activity/routes"
	dailyActivityService "be-presensi/internal/modules/daily_activity/service"

	"be-presensi/internal/modules/notification/provider/whatsapp"
	notificationRepository "be-presensi/internal/modules/notification/repository"
	notificationService "be-presensi/internal/modules/notification/service"

	notificationHandler "be-presensi/internal/modules/notification/handler"
	notificationRoutes "be-presensi/internal/modules/notification/routes"

	activityCommentHandler "be-presensi/internal/modules/activity_comment/handler"
	activityCommentRepository "be-presensi/internal/modules/activity_comment/repository"
	activityCommentRoutes "be-presensi/internal/modules/activity_comment/routes"
	activityCommentService "be-presensi/internal/modules/activity_comment/service"

	quarterTaskHandler "be-presensi/internal/modules/quarter_task/handler"
	quarterTaskRepository "be-presensi/internal/modules/quarter_task/repository"
	quarterTaskRoutes "be-presensi/internal/modules/quarter_task/routes"
	quarterTaskService "be-presensi/internal/modules/quarter_task/service"

	quarterTaskDetailHandler "be-presensi/internal/modules/quarter_task_detail/handler"
	quarterTaskDetailRepository "be-presensi/internal/modules/quarter_task_detail/repository"
	quarterTaskDetailService "be-presensi/internal/modules/quarter_task_detail/service"

	quarterTaskCommentHandler "be-presensi/internal/modules/quarter_task_comment/handler"
	quarterTaskCommentRepository "be-presensi/internal/modules/quarter_task_comment/repository"
	quarterTaskCommentRoutes "be-presensi/internal/modules/quarter_task_comment/routes"
	quarterTaskCommentService "be-presensi/internal/modules/quarter_task_comment/service"

	inboxHandler "be-presensi/internal/modules/inbox/handler"
	inboxRepository "be-presensi/internal/modules/inbox/repository"
	inboxRoutes "be-presensi/internal/modules/inbox/routes"
	inboxService "be-presensi/internal/modules/inbox/service"

	attendanceLogRepository "be-presensi/internal/modules/attendance/repository"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()
	db := database.Connect(cfg)

	router := gin.Default()

	// Health Check
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "Backend Presensi is running",
		})
	})

	api := router.Group("/api")

	// =========================
	// Role Module
	// =========================
	roleRepo := roleRepository.NewRoleRepository(db)
	roleSvc := roleService.NewRoleService(roleRepo)
	roleHdl := roleHandler.NewRoleHandler(roleSvc)

	roleRoutes.RegisterRoleRoutes(api, roleHdl)

	// =========================
	// Work Schedule Module
	// =========================
	workScheduleRepo := workScheduleRepository.NewWorkScheduleRepository(db)
	workScheduleSvc := workScheduleService.NewWorkScheduleService(workScheduleRepo)
	workScheduleHdl := workScheduleHandler.NewWorkScheduleHandler(workScheduleSvc)

	workScheduleRoutes.RegisterWorkScheduleRoutes(api, workScheduleHdl)

	// =========================
	// School Location Module
	// =========================
	schoolLocationRepo := schoolLocationRepository.NewSchoolLocationRepository(db)
	schoolLocationSvc := schoolLocationService.NewSchoolLocationService(schoolLocationRepo)
	schoolLocationHdl := schoolLocationHandler.NewSchoolLocationHandler(schoolLocationSvc)

	schoolLocationRoutes.RegisterSchoolLocationRoutes(api, schoolLocationHdl)

	// =========================
	// User Module
	// =========================
	userRepo := userRepository.NewUserRepository(db)

	// =========================
	// Inbox Module
	// =========================

	inboxRepo := inboxRepository.NewInboxRepository(db)

	inboxSvc := inboxService.NewInboxService(
		inboxRepo,
	)

	inboxHdl := inboxHandler.NewInboxHandler(
		inboxSvc,
	)

	inboxRoutes.RegisterInboxRoutes(
		router,
		inboxHdl,
	)

	// =========================
	// Notification Module
	// =========================
	whatsappLogRepo := notificationRepository.NewWhatsAppLogRepository(db)
	whatsappConfigRepo := notificationRepository.NewWhatsAppConfigRepository(db)
	whatsappClient := whatsapp.NewWhatsAppClient()

	notificationSvc := notificationService.NewNotificationService(
		whatsappConfigRepo,
		whatsappLogRepo,
		userRepo,
		whatsappClient,
	)

	notificationHdl := notificationHandler.NewWhatsAppHandler(notificationSvc)

	notificationRoutes.RegisterWhatsAppRoutes(
		router,
		notificationHdl,
	)

	// =========================
	// Attendance Module
	// =========================
	attendanceRepo := attendanceRepository.NewAttendanceRepository(db)
	attendanceLogRepo := attendanceLogRepository.NewAttendanceLogRepository(db)

	dailyActivityRepo := dailyActivityRepository.NewDailyActivityRepository(db)

	attendanceSvc := attendanceService.NewAttendanceService(
		db,
		attendanceRepo,
		dailyActivityRepo,
		userRepo,
		roleRepo,
		workScheduleRepo,
		schoolLocationRepo,
		notificationSvc,
		attendanceLogRepo,
	)

	attendanceHdl := attendanceHandler.NewAttendanceHandler(
		attendanceSvc,
		cfg.AppBaseURL,
	)

	attendanceRoutes.RegisterAttendanceRoutes(
		router,
		attendanceHdl,
		userRepo,
		roleRepo,
	)

	// =========================
	// Daily Activity Module
	// =========================
	dailyActivitySvc := dailyActivityService.NewDailyActivityService(
		db,
		attendanceRepo,
		dailyActivityRepo,
		userRepo,
	)

	dailyActivityHdl := dailyActivityHandler.NewDailyActivityHandler(
		dailyActivitySvc,
	)

	dailyActivityRoutes.RegisterDailyActivityRoutes(
		router,
		dailyActivityHdl,
		userRepo,
		roleRepo,
	)

	// =========================
	// Quarter Task Module
	// =========================

	// Repository
	quarterTaskRepo := quarterTaskRepository.NewQuarterTaskRepository(db)

	quarterTaskDetailRepo := quarterTaskDetailRepository.NewQuarterTaskDetailRepository(db)

	// Service Header
	quarterTaskSvc := quarterTaskService.NewQuarterTaskService(
		db,
		quarterTaskRepo,
		quarterTaskDetailRepo,
		userRepo,
	)

	// Service Detail
	// Service Detail
	quarterTaskDetailSvc := quarterTaskDetailService.NewQuarterTaskDetailService(
		db,
		quarterTaskRepo,
		quarterTaskDetailRepo,
		userRepo,
	)

	// Handler Header
	quarterTaskHdl := quarterTaskHandler.NewQuarterTaskHandler(
		quarterTaskSvc,
	)

	// Handler Detail
	quarterTaskDetailHdl := quarterTaskDetailHandler.NewQuarterTaskDetailHandler(
		quarterTaskDetailSvc,
	)

	// Routes
	quarterTaskRoutes.RegisterQuarterTaskRoutes(
		router,
		quarterTaskHdl,
		quarterTaskDetailHdl,
		userRepo,
		roleRepo,
	)

	userSvc := userService.NewUserService(userRepo, db)
	userHdl := userHandler.NewUserHandler(userSvc)

	// =========================
	// Activity Comment Module
	// =========================
	// =========================
	// Activity Comment Module
	// =========================
	activityCommentRepo := activityCommentRepository.NewActivityCommentRepository(db)

	activityCommentSvc := activityCommentService.NewActivityCommentService(
		db,
		cfg,
		activityCommentRepo,
		dailyActivityRepo,
		userRepo,
		notificationSvc,
		inboxSvc,
	)

	activityCommentHdl := activityCommentHandler.NewActivityCommentHandler(
		activityCommentSvc,
	)

	activityCommentRoutes.RegisterActivityCommentRoutes(
		router,
		activityCommentHdl,
		userRepo,
		roleRepo,
	)

	// =========================
	// Quarter Task Comment Module
	// =========================

	quarterTaskCommentRepo := quarterTaskCommentRepository.NewQuarterTaskCommentRepository(db)

	quarterTaskCommentSvc := quarterTaskCommentService.NewQuarterTaskCommentService(
		db,
		cfg,
		quarterTaskCommentRepo,
		quarterTaskDetailRepo,
		userRepo,
		notificationSvc,
		inboxSvc,
	)

	quarterTaskCommentHdl := quarterTaskCommentHandler.NewQuarterTaskCommentHandler(
		quarterTaskCommentSvc,
	)

	quarterTaskCommentRoutes.RegisterQuarterTaskCommentRoutes(
		router,
		quarterTaskCommentHdl,
		userRepo,
		roleRepo,
	)

	// =========================
	// Auth Module
	// =========================

	authSvc := authService.NewAuthService(
		userRepo,
		roleRepo,
		db,
	)

	authHdl := authHandler.NewAuthHandler(authSvc)

	authRoutes.RegisterAuthRoutes(api, authHdl)

	userRoutes.RegisterUserRoutes(api, userHdl)

	address := ":" + cfg.AppPort

	router.Run(address)
}
