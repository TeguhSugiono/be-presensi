package handler

import (
	"bytes"
	"errors"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"be-presensi/internal/modules/attendance/dto"
	"be-presensi/internal/modules/attendance/service"
	"be-presensi/internal/modules/auth/middleware"
	"be-presensi/internal/response"

	attendanceStorage "be-presensi/internal/modules/attendance/storage"

	"github.com/jung-kurt/gofpdf"
	"github.com/xuri/excelize/v2"

	"github.com/gin-gonic/gin"
)

type AttendanceHandler struct {
	attendanceService *service.AttendanceService
	appBaseURL        string
}

func NewAttendanceHandler(
	attendanceService *service.AttendanceService,
	appBaseURL string,
) *AttendanceHandler {
	return &AttendanceHandler{
		attendanceService: attendanceService,
		appBaseURL:        strings.TrimRight(appBaseURL, "/"),
	}
}

// CheckIn godoc
// POST /api/attendances/check-in
func (h *AttendanceHandler) CheckIn(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	var req dto.CheckInAttendanceRequest
	if err := c.ShouldBind(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid check-in request")
		return
	}

	fileHeader, err := c.FormFile("check_in_photo")
	if err != nil {
		response.Error(c, http.StatusBadRequest, "check-in photo is required")
		return
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	attendanceDate, err := time.ParseInLocation(
		"2006-01-02",
		req.CheckInDate,
		loc,
	)
	if err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"Format tanggal absensi tidak valid",
		)
		return
	}

	photoPath, err := attendanceStorage.SaveAttendancePhoto(
		fileHeader,
		"check-in",
		attendanceDate,
	)
	if err != nil {
		h.handlePhotoUploadError(c, err)
		return
	}

	req.CheckInPhoto = photoPath

	attendance, err := h.attendanceService.CheckIn(
		c.Request.Context(),
		userID,
		req,
	)
	if err != nil {
		_ = os.Remove(photoPath)
		h.handleAttendanceError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusCreated,
		"check-in successful",
		//dto.ToAttendanceResponse(attendance),
		dto.ToAttendanceResponse(attendance, h.appBaseURL),
	)
}

// CheckOut godoc
// POST /api/attendances/:id/check-out
func (h *AttendanceHandler) CheckOut(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	// attendanceID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	// if err != nil || attendanceID <= 0 {
	// 	response.Error(c, http.StatusBadRequest, "invalid attendance id")
	// 	return
	// }

	var req dto.CheckOutAttendanceRequest
	if err := c.ShouldBind(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid check-out request")
		return
	}

	fileHeader, err := c.FormFile("check_out_photo")
	if err != nil {
		response.Error(c, http.StatusBadRequest, "check-out photo is required")
		return
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	attendanceDate, err := time.ParseInLocation(
		"2006-01-02",
		req.CheckOutDate,
		loc,
	)
	if err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"Format tanggal absensi tidak valid",
		)
		return
	}

	photoPath, err := attendanceStorage.SaveAttendancePhoto(
		fileHeader,
		"check-out",
		attendanceDate,
	)
	if err != nil {
		h.handlePhotoUploadError(c, err)
		return
	}

	req.CheckOutPhoto = photoPath

	attendance, err := h.attendanceService.CheckOut(
		c.Request.Context(),
		userID,
		&req,
	)
	if err != nil {
		_ = os.Remove(photoPath)
		h.handleAttendanceError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"check-out successful",
		//dto.ToAttendanceResponse(attendance),
		dto.ToAttendanceResponse(attendance, h.appBaseURL),
	)
}

func (h *AttendanceHandler) CheckInPhoto(c *gin.Context) {
	h.serveAttendancePhoto(c, "check-in")
}

func (h *AttendanceHandler) CheckOutPhoto(c *gin.Context) {
	h.serveAttendancePhoto(c, "check-out")
}
func (h *AttendanceHandler) serveAttendancePhoto(
	c *gin.Context,
	photoType string,
) {
	// Validate attendance ID.
	attendanceID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || attendanceID <= 0 {
		response.Error(c, http.StatusBadRequest, "invalid attendance id")
		return
	}

	// Retrieve photo path without authentication.
	photoPath, err := h.attendanceService.GetAttendancePhoto(
		c.Request.Context(),
		attendanceID,
		photoType,
	)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrAttendanceNotFound),
			errors.Is(err, service.ErrAttendancePhotoNotFound):
			response.Error(c, http.StatusNotFound, "attendance photo not found")

		default:
			c.Error(err)
			response.Error(
				c,
				http.StatusInternalServerError,
				"failed to retrieve attendance photo",
			)
		}
		return
	}

	// Only permit files inside the expected attendance photo directory.
	expectedDir := filepath.Join("assets", "attendance", photoType)
	cleanPath := filepath.Clean(photoPath)

	if filepath.IsAbs(cleanPath) ||
		cleanPath != expectedDir &&
			!strings.HasPrefix(cleanPath, expectedDir+string(filepath.Separator)) {
		response.Error(c, http.StatusNotFound, "attendance photo not found")
		return
	}

	absolutePath, err := filepath.Abs(cleanPath)
	if err != nil {
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve attendance photo",
		)
		return
	}

	expectedAbsoluteDir, err := filepath.Abs(expectedDir)
	if err != nil {
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve attendance photo",
		)
		return
	}

	relativePath, err := filepath.Rel(expectedAbsoluteDir, absolutePath)
	if err != nil ||
		relativePath == ".." ||
		strings.HasPrefix(relativePath, ".."+string(filepath.Separator)) {
		response.Error(c, http.StatusNotFound, "attendance photo not found")
		return
	}

	fileInfo, err := os.Stat(absolutePath)
	if err != nil || !fileInfo.Mode().IsRegular() {
		response.Error(c, http.StatusNotFound, "attendance photo not found")
		return
	}

	// Display image directly in browser.
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Type", "image/jpeg")
	c.File(absolutePath)
}

// FindAllPaginated godoc
// GET /api/attendances/paginated?page=1&per_page=10&search=

func (h *AttendanceHandler) FindAllPaginated(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 {
		response.Error(c, http.StatusBadRequest, "invalid page")
		return
	}

	perPage, err := strconv.Atoi(c.DefaultQuery("per_page", "10"))
	if err != nil || perPage < 1 {
		response.Error(c, http.StatusBadRequest, "invalid per_page")
		return
	}

	if perPage > 100 {
		perPage = 100
	}

	search := strings.TrimSpace(c.Query("search"))

	// Optional date range filter.
	dateStartParam := strings.TrimSpace(c.Query("date_start"))
	dateEndParam := strings.TrimSpace(c.Query("date_end"))

	// Kedua parameter harus diisi bersama.
	if (dateStartParam == "") != (dateEndParam == "") {
		response.Error(
			c,
			http.StatusBadRequest,
			"date_start and date_end must be provided together",
		)
		return
	}

	var dateStart *time.Time
	var dateEnd *time.Time

	if dateStartParam != "" {
		loc, err := time.LoadLocation("Asia/Jakarta")
		if err != nil {
			loc = time.FixedZone("WIB", 7*60*60)
		}

		parsedStart, err := time.ParseInLocation(
			"2006-01-02",
			dateStartParam,
			loc,
		)
		if err != nil {
			response.Error(
				c,
				http.StatusBadRequest,
				"invalid date_start format, use YYYY-MM-DD",
			)
			return
		}

		parsedEnd, err := time.ParseInLocation(
			"2006-01-02",
			dateEndParam,
			loc,
		)
		if err != nil {
			response.Error(
				c,
				http.StatusBadRequest,
				"invalid date_end format, use YYYY-MM-DD",
			)
			return
		}

		if parsedStart.After(parsedEnd) {
			response.Error(
				c,
				http.StatusBadRequest,
				"date_start must be less than or equal to date_end",
			)
			return
		}

		dateStart = &parsedStart
		dateEnd = &parsedEnd
	}

	// attendances, total, err := h.attendanceService.FindAllPaginated(
	// 	c.Request.Context(),
	// 	userID,
	// 	search,
	// 	date,
	// 	page,
	// 	perPage,
	// )

	attendances, total, err := h.attendanceService.FindAllPaginated(
		c.Request.Context(),
		userID,
		search,
		dateStart,
		dateEnd,
		page,
		perPage,
	)

	if err != nil {
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve attendances",
		)
		return
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	emptyString := ""

	data := make([]dto.AttendanceListResponse, 0, len(attendances))

	for _, attendance := range attendances {
		item := dto.AttendanceListResponse{
			ID: attendance.ID,
			// UserName:           &attendance.UserName,
			UserName:           attendance.UserName,
			ScheduledStartTime: attendance.ScheduledStartTime,
			ScheduledEndTime:   attendance.ScheduledEndTime,

			CheckInPhoto:  &emptyString,
			KeteranganIn:  &emptyString,
			CheckOutPhoto: &emptyString,
			KeteranganOut: &emptyString,
		}

		// User ID.
		item.UserID = attendance.UserID

		// Attendance date.
		if attendance.AttendanceDate != nil {
			attendanceDate := attendance.AttendanceDate.In(loc)
			value := attendanceDate.Format("2006-01-02")
			item.AttendanceDate = &value
			item.DayName = attendanceDayName(attendanceDate)

			if attendanceDate.Weekday() == time.Sunday {
				if attendance.CheckInTime == nil {
					libur := "Libur"
					item.CheckInTime = &libur
				}
				if attendance.CheckOutTime == nil {
					libur := "Libur"
					item.CheckOutTime = &libur
				}
			}
		}

		// Check-in information.
		if attendance.CheckInTime != nil {
			value := attendance.CheckInTime.In(loc).Format("2006-01-02 15:04:05")
			item.CheckInTime = &value
		}

		// if attendance.CheckInPhoto != nil {
		// 	item.CheckInPhoto = attendance.CheckInPhoto
		// }

		if attendance.CheckInPhoto != nil &&
			attendance.ID != nil &&
			*attendance.ID > 0 {
			photoURL := h.appBaseURL +
				"/api/attendances/" +
				strconv.FormatInt(*attendance.ID, 10) +
				"/check-in-photo"

			item.CheckInPhoto = &photoURL
		}

		item.CheckInLat = attendance.CheckInLat
		item.CheckInLng = attendance.CheckInLng
		item.IsOutOfAreaIn = attendance.IsOutOfAreaIn

		if attendance.KeteranganIn != nil {
			item.KeteranganIn = attendance.KeteranganIn
		}

		item.IsLate = attendance.IsLate

		// Check-out information.
		if attendance.CheckOutTime != nil {
			value := attendance.CheckOutTime.In(loc).Format("2006-01-02 15:04:05")
			item.CheckOutTime = &value
		}

		// if attendance.CheckOutPhoto != nil {
		// 	item.CheckOutPhoto = attendance.CheckOutPhoto
		// }

		if attendance.CheckOutPhoto != nil &&
			attendance.ID != nil &&
			*attendance.ID > 0 {
			photoURL := h.appBaseURL +
				"/api/attendances/" +
				strconv.FormatInt(*attendance.ID, 10) +
				"/check-out-photo"

			item.CheckOutPhoto = &photoURL
		}

		item.CheckOutLat = attendance.CheckOutLat
		item.CheckOutLng = attendance.CheckOutLng

		if attendance.KeteranganOut != nil {
			item.KeteranganOut = attendance.KeteranganOut
		}

		item.IsOutOfArea = attendance.IsOutOfArea

		// Audit information.
		if attendance.CreatedAt != nil {
			value := attendance.CreatedAt.In(loc).Format("2006-01-02 15:04:05")
			item.CreatedAt = &value
		}

		if attendance.UpdatedAt != nil {
			value := attendance.UpdatedAt.In(loc).Format("2006-01-02 15:04:05")
			item.UpdatedAt = &value
		}

		data = append(data, item)
	}

	response.Success(
		c,
		http.StatusOK,
		"attendances retrieved successfully",
		gin.H{
			"items": data,
			"pagination": gin.H{
				"page":        page,
				"per_page":    perPage,
				"total":       total,
				"total_pages": int(math.Ceil(float64(total) / float64(perPage))),
			},
		},
	)
}

func (h *AttendanceHandler) handlePhotoUploadError(
	c *gin.Context,
	err error,
) {
	switch {
	case errors.Is(err, attendanceStorage.ErrPhotoRequired),
		errors.Is(err, attendanceStorage.ErrInvalidPhoto),
		errors.Is(err, attendanceStorage.ErrInvalidPhotoType),
		errors.Is(err, attendanceStorage.ErrPhotoCompression):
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
			"failed to process attendance photo",
		)
	}
}

func (h *AttendanceHandler) handleAttendanceError(
	c *gin.Context,
	err error,
) {
	switch {

	case errors.Is(err, service.ErrAttendanceTimeMismatch):
		response.Error(
			c,
			http.StatusBadRequest,
			"Waktu yang anda kirim, tidak sesuai dengan waktu saat ini, Silahkan untuk lakukan absen kembali",
		)

	case errors.Is(err, service.ErrInvalidAttendanceTime):
		response.Error(
			c,
			http.StatusBadRequest,
			"Format tanggal atau waktu absensi tidak valid",
		)

	case errors.Is(err, service.ErrAttendanceUserNotFound),
		errors.Is(err, service.ErrAttendanceRoleNotFound),
		errors.Is(err, service.ErrAttendanceNotFound):
		response.Error(
			c,
			http.StatusNotFound,
			err.Error(),
		)

	case errors.Is(err, service.ErrDailyActivityRequired),
		errors.Is(err, service.ErrDailyActivityNotSubmitted):
		response.Error(
			c,
			http.StatusBadRequest,
			"Silakan submit Daily Activity terlebih dahulu sebelum melakukan checkout.",
		)

	case errors.Is(err, service.ErrAttendanceAlreadyExists),
		errors.Is(err, service.ErrAttendanceAlreadyCheckedOut),
		errors.Is(err, service.ErrAttendanceScheduleNotEnded),
		errors.Is(err, service.ErrDailyActivityLocked),
		errors.Is(err, service.ErrAttendanceScheduleRequired):
		response.Error(
			c,
			http.StatusConflict,
			err.Error(),
		)

	case errors.Is(err, service.ErrInvalidCoordinates):

	case errors.Is(err, service.ErrSchoolLocationUnavailable):
		response.Error(
			c,
			http.StatusServiceUnavailable,
			err.Error(),
		)

	case errors.Is(err, service.ErrInvalidAttendanceStatus),
		errors.Is(err, service.ErrAttendanceStatusRequired):
		response.Error(c, http.StatusBadRequest, err.Error())

	case errors.Is(err, service.ErrAttendanceAdminOnly):
		response.Error(c, http.StatusForbidden, err.Error())

	default:
		// Detail error dicatat di server, bukan dibocorkan ke client.
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to process attendance",
		)
	}
}

func (h *AttendanceHandler) CheckInDetail(c *gin.Context) {
	h.getAttendanceDetail(c, "check-in")
}

func (h *AttendanceHandler) CheckOutDetail(c *gin.Context) {
	h.getAttendanceDetail(c, "check-out")
}

func (h *AttendanceHandler) getAttendanceDetail(
	c *gin.Context,
	detailType string,
) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	attendanceID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || attendanceID <= 0 {
		response.Error(c, http.StatusBadRequest, "invalid attendance id")
		return
	}

	attendance, err := h.attendanceService.GetAttendanceDetail(
		c.Request.Context(),
		userID,
		attendanceID,
	)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrAttendanceNotFound),
			errors.Is(err, service.ErrAttendanceUserNotFound),
			errors.Is(err, service.ErrAttendanceRoleNotFound):
			response.Error(c, http.StatusNotFound, "attendance not found")
		default:
			c.Error(err)
			response.Error(c, http.StatusInternalServerError, "failed to retrieve attendance detail")
		}
		return
	}

	switch detailType {

	case "check-in":
		if attendance.CheckInTime == nil ||
			attendance.CheckInPhoto == nil ||
			attendance.CheckInLat == nil ||
			attendance.CheckInLng == nil {
			response.Error(c, http.StatusNotFound, "check-in detail not found")
			return
		}

		loc, _ := time.LoadLocation("Asia/Jakarta")
		if loc == nil {
			loc = time.FixedZone("WIB", 7*60*60)
		}
		attendanceDate := attendance.AttendanceDate.In(loc)

		response.Success(
			c,
			http.StatusOK,
			"check-in detail retrieved successfully",
			dto.AttendanceCheckInDetailResponse{
				ID:             attendance.ID,
				AttendanceDate: attendanceDate.Format("2006-01-02"),
				DayName:        attendanceDayName(attendanceDate),
				CheckInTime:    attendance.CheckInTime.In(loc).Format("2006-01-02 15:04:05"),
				PhotoURL:       h.appBaseURL + "/api/attendances/" + strconv.FormatInt(attendance.ID, 10) + "/check-in-photo",
				Latitude:       *attendance.CheckInLat,
				Longitude:      *attendance.CheckInLng,
				Keterangan:     attendance.KeteranganIn,
			},
		)

	case "check-out":
		if attendance.CheckOutTime == nil ||
			attendance.CheckOutPhoto == nil ||
			attendance.CheckOutLat == nil ||
			attendance.CheckOutLng == nil {
			response.Error(c, http.StatusNotFound, "check-out detail not found")
			return
		}

		loc, _ := time.LoadLocation("Asia/Jakarta")
		if loc == nil {
			loc = time.FixedZone("WIB", 7*60*60)
		}
		attendanceDate := attendance.AttendanceDate.In(loc)

		response.Success(
			c,
			http.StatusOK,
			"check-out detail retrieved successfully",
			dto.AttendanceCheckOutDetailResponse{
				ID:             attendance.ID,
				AttendanceDate: attendanceDate.Format("2006-01-02"),
				DayName:        attendanceDayName(attendanceDate),
				CheckOutTime:   attendance.CheckOutTime.In(loc).Format("2006-01-02 15:04:05"),
				PhotoURL:       h.appBaseURL + "/api/attendances/" + strconv.FormatInt(attendance.ID, 10) + "/check-out-photo",
				Latitude:       *attendance.CheckOutLat,
				Longitude:      *attendance.CheckOutLng,
				Keterangan:     attendance.KeteranganOut,
			},
		)
	}
}

// GetTodayAttendance godoc
// GET /api/attendances/today
func (h *AttendanceHandler) GetTodayAttendance(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	attendance, err := h.attendanceService.GetTodayAttendance(
		c.Request.Context(),
		userID,
	)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrAttendanceNotFound):
			response.Error(c, http.StatusNotFound, "attendance not found")

		case errors.Is(err, service.ErrAttendanceUserNotFound),
			errors.Is(err, service.ErrAttendanceRoleNotFound):
			response.Error(c, http.StatusNotFound, err.Error())

		default:
			c.Error(err)
			response.Error(
				c,
				http.StatusInternalServerError,
				"failed to retrieve today's attendance",
			)
		}
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"attendance detail retrieved successfully",
		dto.ToAttendanceTodayResponse(attendance, h.appBaseURL),
	)
}

func (h *AttendanceHandler) GetSummary(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	dateParam := strings.TrimSpace(c.Query("date"))

	var date time.Time

	if dateParam == "" {
		date = time.Now().In(loc)
	} else {
		parsedDate, err := time.ParseInLocation(
			"2006-01-02",
			dateParam,
			loc,
		)
		if err != nil {
			response.Error(
				c,
				http.StatusBadRequest,
				"invalid date format, use YYYY-MM-DD",
			)
			return
		}

		date = parsedDate
	}

	summary, err := h.attendanceService.GetSummary(
		c.Request.Context(),
		date,
	)
	if err != nil {
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve attendance summary",
		)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"attendance summary retrieved successfully",
		summary,
	)
}

func (h *AttendanceHandler) GetSummaryRange(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	dateStartParam := strings.TrimSpace(c.Query("date_start"))
	dateEndParam := strings.TrimSpace(c.Query("date_end"))

	if dateStartParam == "" || dateEndParam == "" {
		response.Error(
			c,
			http.StatusBadRequest,
			"date_start and date_end are required",
		)
		return
	}

	dateStart, err := time.ParseInLocation(
		"2006-01-02",
		dateStartParam,
		loc,
	)
	if err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid date_start format, use YYYY-MM-DD",
		)
		return
	}

	dateEnd, err := time.ParseInLocation(
		"2006-01-02",
		dateEndParam,
		loc,
	)
	if err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid date_end format, use YYYY-MM-DD",
		)
		return
	}

	if dateStart.After(dateEnd) {
		response.Error(
			c,
			http.StatusBadRequest,
			"date_start cannot be after date_end",
		)
		return
	}

	summary, err := h.attendanceService.GetSummaryRange(
		c.Request.Context(),
		userID,
		dateStart,
		dateEnd,
	)
	if err != nil {
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve attendance summary",
		)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"attendance summary range retrieved successfully",
		summary,
	)
}

// AdminUpdateAttendance godoc
// PUT /api/attendances/admin-update
func (h *AttendanceHandler) AdminUpdateAttendance(c *gin.Context) {
	adminID, ok := middleware.GetUserID(c)
	if !ok || adminID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	var req dto.AdminUpdateAttendanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid attendance update request")
		return
	}

	attendance, err := h.attendanceService.AdminUpdateAttendance(
		c.Request.Context(),
		adminID,
		req,
	)
	if err != nil {
		h.handleAttendanceError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"attendance updated successfully",
		dto.ToAttendanceResponse(attendance, h.appBaseURL),
	)
}

func attendanceDayName(value time.Time) string {
	dayNames := [...]string{
		"Minggu",
		"Senin",
		"Selasa",
		"Rabu",
		"Kamis",
		"Jumat",
		"Sabtu",
	}
	return dayNames[value.Weekday()]
}

// ExportExcel godoc
// GET /api/attendances/export/excel
func (h *AttendanceHandler) ExportExcel(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	// Rentang tanggal wajib diisi.
	dateStartParam := strings.TrimSpace(c.Query("date_start"))
	dateEndParam := strings.TrimSpace(c.Query("date_end"))

	if dateStartParam == "" || dateEndParam == "" {
		response.Error(
			c,
			http.StatusBadRequest,
			"date_start and date_end are required",
		)
		return
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	dateStart, err := time.ParseInLocation(
		"2006-01-02",
		dateStartParam,
		loc,
	)
	if err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid date_start format, use YYYY-MM-DD",
		)
		return
	}

	dateEnd, err := time.ParseInLocation(
		"2006-01-02",
		dateEndParam,
		loc,
	)
	if err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid date_end format, use YYYY-MM-DD",
		)
		return
	}

	if dateStart.After(dateEnd) {
		response.Error(
			c,
			http.StatusBadRequest,
			"date_start must be less than or equal to date_end",
		)
		return
	}

	// User ID opsional untuk Admin.
	var selectedUserID int64

	userIDParam := strings.TrimSpace(c.Query("user_id"))
	if userIDParam != "" {
		selectedUserID, err = strconv.ParseInt(userIDParam, 10, 64)
		if err != nil || selectedUserID <= 0 {
			response.Error(
				c,
				http.StatusBadRequest,
				"invalid user_id",
			)
			return
		}
	}

	attendances, err := h.attendanceService.FindAllForExport(
		c.Request.Context(),
		userID,
		selectedUserID,
		dateStart,
		dateEnd,
	)

	if err != nil {
		if errors.Is(err, service.ErrAttendanceUserNotFound) {
			response.Error(
				c,
				http.StatusNotFound,
				err.Error(),
			)
			return
		}

		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve attendance export data",
		)
		return
	}

	// Membuat workbook Excel.
	file := excelize.NewFile()
	defer func() {
		_ = file.Close()
	}()

	sheetName := "Laporan Absensi"

	if err := file.SetSheetName("Sheet1", sheetName); err != nil {
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to prepare Excel sheet",
		)
		return
	}

	headers := []string{
		"No",
		"Tanggal",
		"Hari",
		"Nama Pegawai",
		"Jadwal Masuk",
		"Jadwal Pulang",
		"Jam Masuk",
		"Keterangan Masuk",
		"Jam Pulang",
		"Keterangan Pulang",
		"Status Absensi",
	}

	for i, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err := file.SetCellValue(sheetName, cell, header); err != nil {
			response.Error(
				c,
				http.StatusInternalServerError,
				"failed to write Excel header",
			)
			return
		}
	}

	// Style header.
	headerStyle, err := file.NewStyle(&excelize.Style{
		Font: &excelize.Font{
			Bold:  true,
			Color: "FFFFFF",
		},
		Fill: excelize.Fill{
			Type:    "pattern",
			Color:   []string{"4472C4"},
			Pattern: 1,
		},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
		},
		Border: []excelize.Border{
			{
				Type:  "bottom",
				Color: "000000",
				Style: 1,
			},
		},
	})
	if err != nil {
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to create Excel style",
		)
		return
	}

	if err := file.SetCellStyle(
		sheetName,
		"A1",
		"K1",
		headerStyle,
	); err != nil {
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to apply Excel style",
		)
		return
	}

	// Style isi tabel.
	bodyStyle, err := file.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{
			Vertical: "center",
		},
		Border: []excelize.Border{
			{Type: "bottom", Color: "D9E1F2", Style: 1},
		},
	})
	if err != nil {
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to create Excel body style",
		)
		return
	}

	// Style warna teks untuk status absensi.
	onTimeStyle, err := file.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "008000"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to create on-time style")
		return
	}

	lateStyle, err := file.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "F97300"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to create late style")
		return
	}

	absentStyle, err := file.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FF0000"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to create absent style")
		return
	}

	for i, attendance := range attendances {
		row := i + 2

		attendanceDate := time.Time{}
		dayName := "-"
		dateValue := "-"

		if attendance.AttendanceDate != nil {
			attendanceDate = attendance.AttendanceDate.In(loc)
			dateValue = attendanceDate.Format("02-01-2006")
			dayName = attendanceDayName(attendanceDate)
		}

		checkIn := "-"
		checkOut := "-"

		if attendance.CheckInTime != nil {
			checkIn = attendance.CheckInTime.In(loc).Format("15:04:05")
		} else if attendance.AttendanceDate != nil &&
			attendanceDate.Weekday() == time.Sunday {
			checkIn = "Libur"
		}

		if attendance.CheckOutTime != nil {
			checkOut = attendance.CheckOutTime.In(loc).Format("15:04:05")
		} else if attendance.AttendanceDate != nil &&
			attendanceDate.Weekday() == time.Sunday {
			checkOut = "Libur"
		}

		scheduledStart := "-"
		if attendance.ScheduledStartTime != nil {
			scheduledStart = *attendance.ScheduledStartTime
		}

		scheduledEnd := "-"
		if attendance.ScheduledEndTime != nil {
			scheduledEnd = *attendance.ScheduledEndTime
		}

		keteranganIn := "-"
		if attendance.KeteranganIn != nil &&
			strings.TrimSpace(*attendance.KeteranganIn) != "" {
			keteranganIn = *attendance.KeteranganIn
		}

		keteranganOut := "-"
		if attendance.KeteranganOut != nil &&
			strings.TrimSpace(*attendance.KeteranganOut) != "" {
			keteranganOut = *attendance.KeteranganOut
		}

		attendanceStatus := "-"
		if attendance.StatusIn != nil {
			switch *attendance.StatusIn {
			case 1:
				if attendance.IsLate != nil && *attendance.IsLate {
					attendanceStatus = "Terlambat"
				} else {
					attendanceStatus = "Tepat Waktu"
				}
			case 2:
				attendanceStatus = "Tidak Hadir"
			}
		}

		values := []interface{}{
			i + 1,
			dateValue,
			dayName,
			attendance.UserName,
			scheduledStart,
			scheduledEnd,
			checkIn,
			keteranganIn,
			checkOut,
			keteranganOut,
			attendanceStatus,
		}

		for col, value := range values {
			cell, _ := excelize.CoordinatesToCellName(col+1, row)

			if err := file.SetCellValue(sheetName, cell, value); err != nil {
				response.Error(
					c,
					http.StatusInternalServerError,
					"failed to write Excel data",
				)
				return
			}
		}
	}

	if len(attendances) > 0 {
		if err := file.SetCellStyle(
			sheetName,
			"A2",
			"K"+strconv.Itoa(len(attendances)+1),
			bodyStyle,
		); err != nil {
			response.Error(
				c,
				http.StatusInternalServerError,
				"failed to apply Excel body style",
			)
			return
		}
	}

	// Terapkan warna teks pada kolom Status Absensi (kolom K).
	for i, attendance := range attendances {
		if attendance.StatusIn == nil {
			continue
		}

		var statusStyle int
		switch *attendance.StatusIn {
		case 1:
			if attendance.IsLate != nil && *attendance.IsLate {
				statusStyle = lateStyle
			} else {
				statusStyle = onTimeStyle
			}
		case 2:
			statusStyle = absentStyle
		default:
			continue
		}

		statusCell, _ := excelize.CoordinatesToCellName(11, i+2)
		if err := file.SetCellStyle(sheetName, statusCell, statusCell, statusStyle); err != nil {
			response.Error(c, http.StatusInternalServerError, "failed to apply attendance status style")
			return
		}
	}

	// Lebar kolom.
	columnWidths := map[string]float64{
		"A": 8,
		"B": 15,
		"C": 15,
		"D": 28,
		"E": 16,
		"F": 16,
		"G": 16,
		"H": 28,
		"I": 16,
		"J": 28,
		"K": 20,
	}

	for column, width := range columnWidths {
		if err := file.SetColWidth(sheetName, column, column, width); err != nil {
			response.Error(
				c,
				http.StatusInternalServerError,
				"failed to set Excel column width",
			)
			return
		}
	}

	_ = file.SetRowHeight(sheetName, 1, 25)
	_ = file.SetPanes(sheetName, &excelize.Panes{
		Freeze:      true,
		Split:       false,
		XSplit:      0,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})

	buffer, err := file.WriteToBuffer()
	if err != nil {
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to generate Excel file",
		)
		return
	}

	filename := "laporan_absensi_" +
		dateStart.Format("20060102") + "_" +
		dateEnd.Format("20060102") + ".xlsx"

	c.Header(
		"Content-Disposition",
		`attachment; filename="`+filename+`"`,
	)
	c.Header(
		"Content-Type",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	)
	c.Header("Cache-Control", "no-store")

	c.Data(
		http.StatusOK,
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		buffer.Bytes(),
	)
}

// ExportPDF godoc
// GET /api/attendances/export/pdf
func (h *AttendanceHandler) ExportPDF(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	// Rentang tanggal wajib diisi.
	dateStartParam := strings.TrimSpace(c.Query("date_start"))
	dateEndParam := strings.TrimSpace(c.Query("date_end"))

	if dateStartParam == "" || dateEndParam == "" {
		response.Error(
			c,
			http.StatusBadRequest,
			"date_start and date_end are required",
		)
		return
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	dateStart, err := time.ParseInLocation(
		"2006-01-02",
		dateStartParam,
		loc,
	)
	if err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid date_start format, use YYYY-MM-DD",
		)
		return
	}

	dateEnd, err := time.ParseInLocation(
		"2006-01-02",
		dateEndParam,
		loc,
	)
	if err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid date_end format, use YYYY-MM-DD",
		)
		return
	}

	if dateStart.After(dateEnd) {
		response.Error(
			c,
			http.StatusBadRequest,
			"date_start must be less than or equal to date_end",
		)
		return
	}

	// User ID opsional untuk Admin.
	var selectedUserID int64

	userIDParam := strings.TrimSpace(c.Query("user_id"))
	if userIDParam != "" {
		selectedUserID, err = strconv.ParseInt(userIDParam, 10, 64)
		if err != nil || selectedUserID <= 0 {
			response.Error(
				c,
				http.StatusBadRequest,
				"invalid user_id",
			)
			return
		}
	}

	// Ambil data absensi menggunakan service yang sama dengan Excel.
	attendances, err := h.attendanceService.FindAllForExport(
		c.Request.Context(),
		userID,
		selectedUserID,
		dateStart,
		dateEnd,
	)

	if err != nil {
		if errors.Is(err, service.ErrAttendanceUserNotFound) {
			response.Error(
				c,
				http.StatusNotFound,
				err.Error(),
			)
			return
		}

		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve attendance export data",
		)
		return
	}

	// Membuat PDF A4 landscape.
	pdf := gofpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(8, 8, 8)
	pdf.SetAutoPageBreak(true, 8)
	pdf.SetTitle("Laporan Absensi", false)

	pdf.AddPage()

	pageWidth, pageHeight := pdf.GetPageSize()

	// Judul laporan.
	pdf.SetFont("Arial", "B", 14)
	pdf.CellFormat(
		0,
		8,
		"LAPORAN ABSENSI",
		"",
		1,
		"C",
		false,
		0,
		"",
	)

	pdf.SetFont("Arial", "", 9)
	pdf.CellFormat(
		0,
		6,
		"Periode: "+dateStart.Format("02-01-2006")+
			" s/d "+dateEnd.Format("02-01-2006"),
		"",
		1,
		"C",
		false,
		0,
		"",
	)

	pdf.Ln(4)

	// Lebar kolom total disesuaikan dengan halaman A4 landscape.
	headers := []string{
		"No",
		"Tanggal",
		"Hari",
		"Nama Pegawai",
		"Jadwal Masuk",
		"Jadwal Pulang",
		"Jam Masuk",
		"Keterangan Masuk",
		"Jam Pulang",
		"Keterangan Pulang",
		"Status Absensi",
	}

	widths := []float64{
		8, 19, 15, 38, 19,
		19, 19, 48, 19, 57, 20,
	}

	// Menggambar header tabel.
	drawTableHeader := func() {
		pdf.SetFont("Arial", "B", 6.5)
		pdf.SetFillColor(68, 114, 196)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetDrawColor(0, 0, 0)

		for i, header := range headers {
			pdf.CellFormat(
				widths[i],
				8,
				header,
				"1",
				0,
				"C",
				true,
				0,
				"",
			)
		}

		pdf.Ln(-1)

		pdf.SetTextColor(0, 0, 0)
		pdf.SetFont("Arial", "", 6.5)
	}

	drawTableHeader()

	lineHeight := 3.2

	// Menggambar data absensi.
	for i, attendance := range attendances {
		attendanceDate := time.Time{}
		dayName := "-"
		dateValue := "-"

		if attendance.AttendanceDate != nil {
			attendanceDate = attendance.AttendanceDate.In(loc)
			dateValue = attendanceDate.Format("02-01-2006")
			dayName = attendanceDayName(attendanceDate)
		}

		checkIn := "-"
		checkOut := "-"

		if attendance.CheckInTime != nil {
			checkIn = attendance.CheckInTime.In(loc).Format("15:04:05")
		} else if attendance.AttendanceDate != nil &&
			attendanceDate.Weekday() == time.Sunday {
			checkIn = "Libur"
		}

		if attendance.CheckOutTime != nil {
			checkOut = attendance.CheckOutTime.In(loc).Format("15:04:05")
		} else if attendance.AttendanceDate != nil &&
			attendanceDate.Weekday() == time.Sunday {
			checkOut = "Libur"
		}

		scheduledStart := "-"
		if attendance.ScheduledStartTime != nil {
			scheduledStart = *attendance.ScheduledStartTime
		}

		scheduledEnd := "-"
		if attendance.ScheduledEndTime != nil {
			scheduledEnd = *attendance.ScheduledEndTime
		}

		keteranganIn := "-"
		if attendance.KeteranganIn != nil &&
			strings.TrimSpace(*attendance.KeteranganIn) != "" {
			keteranganIn = *attendance.KeteranganIn
		}

		keteranganOut := "-"
		if attendance.KeteranganOut != nil &&
			strings.TrimSpace(*attendance.KeteranganOut) != "" {
			keteranganOut = *attendance.KeteranganOut
		}

		attendanceStatus := "-"
		if attendance.StatusIn != nil {
			switch *attendance.StatusIn {
			case 1:
				if attendance.IsLate != nil && *attendance.IsLate {
					attendanceStatus = "Terlambat"
				} else {
					attendanceStatus = "Tepat Waktu"
				}
			case 2:
				attendanceStatus = "Tidak Hadir"
			}
		}

		values := []string{
			strconv.Itoa(i + 1),
			dateValue,
			dayName,
			attendance.UserName,
			scheduledStart,
			scheduledEnd,
			checkIn,
			keteranganIn,
			checkOut,
			keteranganOut,
			attendanceStatus,
		}

		// Hitung tinggi baris berdasarkan teks terpanjang.
		maxLines := 1
		cellLines := make([][]string, len(values))

		for col, value := range values {
			cellLines[col] = pdf.SplitText(value, widths[col]-2)

			if len(cellLines[col]) > maxLines {
				maxLines = len(cellLines[col])
			}
		}

		rowHeight := float64(maxLines)*lineHeight + 2

		// Periksa apakah baris masih muat di halaman.
		_, currentY := pdf.GetXY()

		if currentY+rowHeight > pageHeight-8 {
			pdf.AddPage()
			drawTableHeader()
		}

		startX, startY := pdf.GetXY()

		// Gambar setiap sel.
		for col, lines := range cellLines {
			x := startX
			for j := 0; j < col; j++ {
				x += widths[j]
			}

			pdf.Rect(x, startY, widths[col], rowHeight, "D")

			align := "L"
			if col == 0 || col == 1 || col == 2 {
				align = "C"
			}

			if col == 10 && attendance.StatusIn != nil {
				switch *attendance.StatusIn {
				case 1:
					if attendance.IsLate != nil && *attendance.IsLate {
						pdf.SetTextColor(249, 115, 0) // Orange
					} else {
						pdf.SetTextColor(0, 128, 0) // Hijau
					}
				case 2:
					pdf.SetTextColor(255, 0, 0) // Merah
				}
			}

			pdf.SetXY(x+1, startY+1)
			pdf.MultiCell(
				widths[col]-2,
				lineHeight,
				strings.Join(lines, "\n"),
				"",
				align,
				false,
			)
			pdf.SetTextColor(0, 0, 0)
		}

		pdf.SetXY(startX, startY+rowHeight)
	}

	// Generate PDF ke memory.
	var buffer bytes.Buffer

	if err := pdf.Output(&buffer); err != nil {
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to generate PDF file",
		)
		return
	}

	filename := "laporan_absensi_" +
		dateStart.Format("20060102") + "_" +
		dateEnd.Format("20060102") + ".pdf"

	c.Header(
		"Content-Disposition",
		`attachment; filename="`+filename+`"`,
	)
	c.Header("Content-Type", "application/pdf")
	c.Header("Cache-Control", "no-store")

	c.Data(
		http.StatusOK,
		"application/pdf",
		buffer.Bytes(),
	)

	_ = pageWidth
}

// func (h *AttendanceHandler) ExportExcel(c *gin.Context) {
// 	userID, ok := middleware.GetUserID(c)
// 	if !ok || userID <= 0 {
// 		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
// 		return
// 	}

// 	// Rentang tanggal wajib diisi.
// 	dateStartParam := strings.TrimSpace(c.Query("date_start"))
// 	dateEndParam := strings.TrimSpace(c.Query("date_end"))

// 	if dateStartParam == "" || dateEndParam == "" {
// 		response.Error(
// 			c,
// 			http.StatusBadRequest,
// 			"date_start and date_end are required",
// 		)
// 		return
// 	}

// 	loc, err := time.LoadLocation("Asia/Jakarta")
// 	if err != nil {
// 		loc = time.FixedZone("WIB", 7*60*60)
// 	}

// 	dateStart, err := time.ParseInLocation(
// 		"2006-01-02",
// 		dateStartParam,
// 		loc,
// 	)
// 	if err != nil {
// 		response.Error(
// 			c,
// 			http.StatusBadRequest,
// 			"invalid date_start format, use YYYY-MM-DD",
// 		)
// 		return
// 	}

// 	dateEnd, err := time.ParseInLocation(
// 		"2006-01-02",
// 		dateEndParam,
// 		loc,
// 	)
// 	if err != nil {
// 		response.Error(
// 			c,
// 			http.StatusBadRequest,
// 			"invalid date_end format, use YYYY-MM-DD",
// 		)
// 		return
// 	}

// 	if dateStart.After(dateEnd) {
// 		response.Error(
// 			c,
// 			http.StatusBadRequest,
// 			"date_start must be less than or equal to date_end",
// 		)
// 		return
// 	}

// 	// User ID opsional untuk Admin.
// 	var selectedUserID int64

// 	userIDParam := strings.TrimSpace(c.Query("user_id"))
// 	if userIDParam != "" {
// 		selectedUserID, err = strconv.ParseInt(userIDParam, 10, 64)
// 		if err != nil || selectedUserID <= 0 {
// 			response.Error(
// 				c,
// 				http.StatusBadRequest,
// 				"invalid user_id",
// 			)
// 			return
// 		}
// 	}

// 	attendances, err := h.attendanceService.FindAllForExport(
// 		c.Request.Context(),
// 		userID,
// 		selectedUserID,
// 		dateStart,
// 		dateEnd,
// 	)

// 	if err != nil {
// 		if errors.Is(err, service.ErrAttendanceUserNotFound) {
// 			response.Error(
// 				c,
// 				http.StatusNotFound,
// 				err.Error(),
// 			)
// 			return
// 		}

// 		c.Error(err)
// 		response.Error(
// 			c,
// 			http.StatusInternalServerError,
// 			"failed to retrieve attendance export data",
// 		)
// 		return
// 	}

// 	// Membuat workbook Excel.
// 	file := excelize.NewFile()
// 	defer func() {
// 		_ = file.Close()
// 	}()

// 	sheetName := "Laporan Absensi"

// 	if err := file.SetSheetName("Sheet1", sheetName); err != nil {
// 		response.Error(
// 			c,
// 			http.StatusInternalServerError,
// 			"failed to prepare Excel sheet",
// 		)
// 		return
// 	}

// 	headers := []string{
// 		"No",
// 		"Tanggal",
// 		"Hari",
// 		"Nama Pegawai",
// 		"Jadwal Masuk",
// 		"Jadwal Pulang",
// 		"Jam Masuk",
// 		"Keterangan Masuk",
// 		"Jam Pulang",
// 		"Keterangan Pulang",
// 	}

// 	for i, header := range headers {
// 		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
// 		if err := file.SetCellValue(sheetName, cell, header); err != nil {
// 			response.Error(
// 				c,
// 				http.StatusInternalServerError,
// 				"failed to write Excel header",
// 			)
// 			return
// 		}
// 	}

// 	// Style header.
// 	headerStyle, err := file.NewStyle(&excelize.Style{
// 		Font: &excelize.Font{
// 			Bold:  true,
// 			Color: "FFFFFF",
// 		},
// 		Fill: excelize.Fill{
// 			Type:    "pattern",
// 			Color:   []string{"4472C4"},
// 			Pattern: 1,
// 		},
// 		Alignment: &excelize.Alignment{
// 			Horizontal: "center",
// 			Vertical:   "center",
// 		},
// 		Border: []excelize.Border{
// 			{
// 				Type:  "bottom",
// 				Color: "000000",
// 				Style: 1,
// 			},
// 		},
// 	})
// 	if err != nil {
// 		response.Error(
// 			c,
// 			http.StatusInternalServerError,
// 			"failed to create Excel style",
// 		)
// 		return
// 	}

// 	if err := file.SetCellStyle(
// 		sheetName,
// 		"A1",
// 		"J1",
// 		headerStyle,
// 	); err != nil {
// 		response.Error(
// 			c,
// 			http.StatusInternalServerError,
// 			"failed to apply Excel style",
// 		)
// 		return
// 	}

// 	// Style isi tabel.
// 	bodyStyle, err := file.NewStyle(&excelize.Style{
// 		Alignment: &excelize.Alignment{
// 			Vertical: "center",
// 		},
// 		Border: []excelize.Border{
// 			{Type: "bottom", Color: "D9E1F2", Style: 1},
// 		},
// 	})
// 	if err != nil {
// 		response.Error(
// 			c,
// 			http.StatusInternalServerError,
// 			"failed to create Excel body style",
// 		)
// 		return
// 	}

// 	for i, attendance := range attendances {
// 		row := i + 2

// 		attendanceDate := time.Time{}
// 		dayName := "-"
// 		dateValue := "-"

// 		if attendance.AttendanceDate != nil {
// 			attendanceDate = attendance.AttendanceDate.In(loc)
// 			dateValue = attendanceDate.Format("02-01-2006")
// 			dayName = attendanceDayName(attendanceDate)
// 		}

// 		checkIn := "-"
// 		checkOut := "-"

// 		if attendance.CheckInTime != nil {
// 			checkIn = attendance.CheckInTime.In(loc).Format("15:04:05")
// 		} else if attendance.AttendanceDate != nil &&
// 			attendanceDate.Weekday() == time.Sunday {
// 			checkIn = "Libur"
// 		}

// 		if attendance.CheckOutTime != nil {
// 			checkOut = attendance.CheckOutTime.In(loc).Format("15:04:05")
// 		} else if attendance.AttendanceDate != nil &&
// 			attendanceDate.Weekday() == time.Sunday {
// 			checkOut = "Libur"
// 		}

// 		scheduledStart := "-"
// 		if attendance.ScheduledStartTime != nil {
// 			scheduledStart = *attendance.ScheduledStartTime
// 		}

// 		scheduledEnd := "-"
// 		if attendance.ScheduledEndTime != nil {
// 			scheduledEnd = *attendance.ScheduledEndTime
// 		}

// 		keteranganIn := "-"
// 		if attendance.KeteranganIn != nil &&
// 			strings.TrimSpace(*attendance.KeteranganIn) != "" {
// 			keteranganIn = *attendance.KeteranganIn
// 		}

// 		keteranganOut := "-"
// 		if attendance.KeteranganOut != nil &&
// 			strings.TrimSpace(*attendance.KeteranganOut) != "" {
// 			keteranganOut = *attendance.KeteranganOut
// 		}

// 		values := []interface{}{
// 			i + 1,
// 			dateValue,
// 			dayName,
// 			attendance.UserName,
// 			scheduledStart,
// 			scheduledEnd,
// 			checkIn,
// 			keteranganIn,
// 			checkOut,
// 			keteranganOut,
// 		}

// 		for col, value := range values {
// 			cell, _ := excelize.CoordinatesToCellName(col+1, row)

// 			if err := file.SetCellValue(sheetName, cell, value); err != nil {
// 				response.Error(
// 					c,
// 					http.StatusInternalServerError,
// 					"failed to write Excel data",
// 				)
// 				return
// 			}
// 		}
// 	}

// 	if len(attendances) > 0 {
// 		if err := file.SetCellStyle(
// 			sheetName,
// 			"A2",
// 			"J"+strconv.Itoa(len(attendances)+1),
// 			bodyStyle,
// 		); err != nil {
// 			response.Error(
// 				c,
// 				http.StatusInternalServerError,
// 				"failed to apply Excel body style",
// 			)
// 			return
// 		}
// 	}

// 	// Lebar kolom.
// 	columnWidths := map[string]float64{
// 		"A": 8,
// 		"B": 15,
// 		"C": 15,
// 		"D": 28,
// 		"E": 16,
// 		"F": 16,
// 		"G": 16,
// 		"H": 28,
// 		"I": 16,
// 		"J": 28,
// 	}

// 	for column, width := range columnWidths {
// 		if err := file.SetColWidth(sheetName, column, column, width); err != nil {
// 			response.Error(
// 				c,
// 				http.StatusInternalServerError,
// 				"failed to set Excel column width",
// 			)
// 			return
// 		}
// 	}

// 	_ = file.SetRowHeight(sheetName, 1, 25)
// 	_ = file.SetPanes(sheetName, &excelize.Panes{
// 		Freeze:      true,
// 		Split:       false,
// 		XSplit:      0,
// 		YSplit:      1,
// 		TopLeftCell: "A2",
// 		ActivePane:  "bottomLeft",
// 	})

// 	buffer, err := file.WriteToBuffer()
// 	if err != nil {
// 		response.Error(
// 			c,
// 			http.StatusInternalServerError,
// 			"failed to generate Excel file",
// 		)
// 		return
// 	}

// 	filename := "laporan_absensi_" +
// 		dateStart.Format("20060102") + "_" +
// 		dateEnd.Format("20060102") + ".xlsx"

// 	c.Header(
// 		"Content-Disposition",
// 		`attachment; filename="`+filename+`"`,
// 	)
// 	c.Header(
// 		"Content-Type",
// 		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
// 	)
// 	c.Header("Cache-Control", "no-store")

// 	c.Data(
// 		http.StatusOK,
// 		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
// 		buffer.Bytes(),
// 	)
// }

// // ExportPDF godoc
// // GET /api/attendances/export/pdf
// func (h *AttendanceHandler) ExportPDF(c *gin.Context) {
// 	userID, ok := middleware.GetUserID(c)
// 	if !ok || userID <= 0 {
// 		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
// 		return
// 	}

// 	// Rentang tanggal wajib diisi.
// 	dateStartParam := strings.TrimSpace(c.Query("date_start"))
// 	dateEndParam := strings.TrimSpace(c.Query("date_end"))

// 	if dateStartParam == "" || dateEndParam == "" {
// 		response.Error(
// 			c,
// 			http.StatusBadRequest,
// 			"date_start and date_end are required",
// 		)
// 		return
// 	}

// 	loc, err := time.LoadLocation("Asia/Jakarta")
// 	if err != nil {
// 		loc = time.FixedZone("WIB", 7*60*60)
// 	}

// 	dateStart, err := time.ParseInLocation(
// 		"2006-01-02",
// 		dateStartParam,
// 		loc,
// 	)
// 	if err != nil {
// 		response.Error(
// 			c,
// 			http.StatusBadRequest,
// 			"invalid date_start format, use YYYY-MM-DD",
// 		)
// 		return
// 	}

// 	dateEnd, err := time.ParseInLocation(
// 		"2006-01-02",
// 		dateEndParam,
// 		loc,
// 	)
// 	if err != nil {
// 		response.Error(
// 			c,
// 			http.StatusBadRequest,
// 			"invalid date_end format, use YYYY-MM-DD",
// 		)
// 		return
// 	}

// 	if dateStart.After(dateEnd) {
// 		response.Error(
// 			c,
// 			http.StatusBadRequest,
// 			"date_start must be less than or equal to date_end",
// 		)
// 		return
// 	}

// 	// User ID opsional untuk Admin.
// 	var selectedUserID int64

// 	userIDParam := strings.TrimSpace(c.Query("user_id"))
// 	if userIDParam != "" {
// 		selectedUserID, err = strconv.ParseInt(userIDParam, 10, 64)
// 		if err != nil || selectedUserID <= 0 {
// 			response.Error(
// 				c,
// 				http.StatusBadRequest,
// 				"invalid user_id",
// 			)
// 			return
// 		}
// 	}

// 	// Ambil data absensi menggunakan service yang sama dengan Excel.
// 	attendances, err := h.attendanceService.FindAllForExport(
// 		c.Request.Context(),
// 		userID,
// 		selectedUserID,
// 		dateStart,
// 		dateEnd,
// 	)

// 	if err != nil {
// 		if errors.Is(err, service.ErrAttendanceUserNotFound) {
// 			response.Error(
// 				c,
// 				http.StatusNotFound,
// 				err.Error(),
// 			)
// 			return
// 		}

// 		c.Error(err)
// 		response.Error(
// 			c,
// 			http.StatusInternalServerError,
// 			"failed to retrieve attendance export data",
// 		)
// 		return
// 	}

// 	// Membuat PDF A4 landscape.
// 	pdf := gofpdf.New("L", "mm", "A4", "")
// 	pdf.SetMargins(8, 8, 8)
// 	pdf.SetAutoPageBreak(true, 8)
// 	pdf.SetTitle("Laporan Absensi", false)

// 	pdf.AddPage()

// 	pageWidth, pageHeight := pdf.GetPageSize()

// 	// Judul laporan.
// 	pdf.SetFont("Arial", "B", 14)
// 	pdf.CellFormat(
// 		0,
// 		8,
// 		"LAPORAN ABSENSI",
// 		"",
// 		1,
// 		"C",
// 		false,
// 		0,
// 		"",
// 	)

// 	pdf.SetFont("Arial", "", 9)
// 	pdf.CellFormat(
// 		0,
// 		6,
// 		"Periode: "+dateStart.Format("02-01-2006")+
// 			" s/d "+dateEnd.Format("02-01-2006"),
// 		"",
// 		1,
// 		"C",
// 		false,
// 		0,
// 		"",
// 	)

// 	pdf.Ln(4)

// 	// Lebar kolom total disesuaikan dengan halaman A4 landscape.
// 	headers := []string{
// 		"No",
// 		"Tanggal",
// 		"Hari",
// 		"Nama Pegawai",
// 		"Jadwal Masuk",
// 		"Jadwal Pulang",
// 		"Jam Masuk",
// 		"Keterangan Masuk",
// 		"Jam Pulang",
// 		"Keterangan Pulang",
// 	}

// 	widths := []float64{
// 		8, 20, 16, 40, 20,
// 		20, 20, 52, 20, 65,
// 	}

// 	// Menggambar header tabel.
// 	drawTableHeader := func() {
// 		pdf.SetFont("Arial", "B", 6.5)
// 		pdf.SetFillColor(68, 114, 196)
// 		pdf.SetTextColor(255, 255, 255)
// 		pdf.SetDrawColor(0, 0, 0)

// 		for i, header := range headers {
// 			pdf.CellFormat(
// 				widths[i],
// 				8,
// 				header,
// 				"1",
// 				0,
// 				"C",
// 				true,
// 				0,
// 				"",
// 			)
// 		}

// 		pdf.Ln(-1)

// 		pdf.SetTextColor(0, 0, 0)
// 		pdf.SetFont("Arial", "", 6.5)
// 	}

// 	drawTableHeader()

// 	lineHeight := 3.2

// 	// Menggambar data absensi.
// 	for i, attendance := range attendances {
// 		attendanceDate := time.Time{}
// 		dayName := "-"
// 		dateValue := "-"

// 		if attendance.AttendanceDate != nil {
// 			attendanceDate = attendance.AttendanceDate.In(loc)
// 			dateValue = attendanceDate.Format("02-01-2006")
// 			dayName = attendanceDayName(attendanceDate)
// 		}

// 		checkIn := "-"
// 		checkOut := "-"

// 		if attendance.CheckInTime != nil {
// 			checkIn = attendance.CheckInTime.In(loc).Format("15:04:05")
// 		} else if attendance.AttendanceDate != nil &&
// 			attendanceDate.Weekday() == time.Sunday {
// 			checkIn = "Libur"
// 		}

// 		if attendance.CheckOutTime != nil {
// 			checkOut = attendance.CheckOutTime.In(loc).Format("15:04:05")
// 		} else if attendance.AttendanceDate != nil &&
// 			attendanceDate.Weekday() == time.Sunday {
// 			checkOut = "Libur"
// 		}

// 		scheduledStart := "-"
// 		if attendance.ScheduledStartTime != nil {
// 			scheduledStart = *attendance.ScheduledStartTime
// 		}

// 		scheduledEnd := "-"
// 		if attendance.ScheduledEndTime != nil {
// 			scheduledEnd = *attendance.ScheduledEndTime
// 		}

// 		keteranganIn := "-"
// 		if attendance.KeteranganIn != nil &&
// 			strings.TrimSpace(*attendance.KeteranganIn) != "" {
// 			keteranganIn = *attendance.KeteranganIn
// 		}

// 		keteranganOut := "-"
// 		if attendance.KeteranganOut != nil &&
// 			strings.TrimSpace(*attendance.KeteranganOut) != "" {
// 			keteranganOut = *attendance.KeteranganOut
// 		}

// 		values := []string{
// 			strconv.Itoa(i + 1),
// 			dateValue,
// 			dayName,
// 			attendance.UserName,
// 			scheduledStart,
// 			scheduledEnd,
// 			checkIn,
// 			keteranganIn,
// 			checkOut,
// 			keteranganOut,
// 		}

// 		// Hitung tinggi baris berdasarkan teks terpanjang.
// 		maxLines := 1
// 		cellLines := make([][]string, len(values))

// 		for col, value := range values {
// 			cellLines[col] = pdf.SplitText(value, widths[col]-2)

// 			if len(cellLines[col]) > maxLines {
// 				maxLines = len(cellLines[col])
// 			}
// 		}

// 		rowHeight := float64(maxLines)*lineHeight + 2

// 		// Periksa apakah baris masih muat di halaman.
// 		_, currentY := pdf.GetXY()

// 		if currentY+rowHeight > pageHeight-8 {
// 			pdf.AddPage()
// 			drawTableHeader()
// 		}

// 		startX, startY := pdf.GetXY()

// 		// Gambar setiap sel.
// 		for col, lines := range cellLines {
// 			x := startX
// 			for j := 0; j < col; j++ {
// 				x += widths[j]
// 			}

// 			pdf.Rect(x, startY, widths[col], rowHeight, "D")

// 			align := "L"
// 			if col == 0 || col == 1 || col == 2 {
// 				align = "C"
// 			}

// 			pdf.SetXY(x+1, startY+1)
// 			pdf.MultiCell(
// 				widths[col]-2,
// 				lineHeight,
// 				strings.Join(lines, "\n"),
// 				"",
// 				align,
// 				false,
// 			)
// 		}

// 		pdf.SetXY(startX, startY+rowHeight)
// 	}

// 	// Generate PDF ke memory.
// 	var buffer bytes.Buffer

// 	if err := pdf.Output(&buffer); err != nil {
// 		c.Error(err)
// 		response.Error(
// 			c,
// 			http.StatusInternalServerError,
// 			"failed to generate PDF file",
// 		)
// 		return
// 	}

// 	filename := "laporan_absensi_" +
// 		dateStart.Format("20060102") + "_" +
// 		dateEnd.Format("20060102") + ".pdf"

// 	c.Header(
// 		"Content-Disposition",
// 		`attachment; filename="`+filename+`"`,
// 	)
// 	c.Header("Content-Type", "application/pdf")
// 	c.Header("Cache-Control", "no-store")

// 	c.Data(
// 		http.StatusOK,
// 		"application/pdf",
// 		buffer.Bytes(),
// 	)

// 	_ = pageWidth
// }
