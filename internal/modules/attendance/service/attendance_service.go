package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"be-presensi/internal/modules/attendance/dto"
	attendanceEntity "be-presensi/internal/modules/attendance/entity"
	attendanceRepository "be-presensi/internal/modules/attendance/repository"
	dailyActivityRepository "be-presensi/internal/modules/daily_activity/repository"
	notificationService "be-presensi/internal/modules/notification/service"
	roleRepository "be-presensi/internal/modules/role/repository"
	schoolLocationRepository "be-presensi/internal/modules/school_location/repository"
	userRepository "be-presensi/internal/modules/user/repository"
	workScheduleRepository "be-presensi/internal/modules/work_schedule/repository"

	attendanceLogRepository "be-presensi/internal/modules/attendance/repository"

	"gorm.io/gorm"
)

var (
	ErrAttendanceUserNotFound      = errors.New("user not found")
	ErrAttendanceRoleNotFound      = errors.New("user role not found")
	ErrAttendanceScheduleRequired  = errors.New("work schedule is required")
	ErrAttendanceAlreadyExists     = errors.New("attendance already exists for this date")
	ErrAttendanceNotFound          = errors.New("attendance not found")
	ErrAttendanceAlreadyCheckedOut = errors.New("attendance has already been checked out")
	ErrAttendanceScheduleNotEnded  = errors.New("work schedule has not ended")
	ErrDailyActivityRequired       = errors.New("daily activity is required before check-out")
	ErrDailyActivityLocked         = errors.New("daily activity is already locked")
	ErrSchoolLocationUnavailable   = errors.New("no active school location is available")
	ErrInvalidCoordinates          = errors.New("invalid GPS coordinates")
	ErrDailyActivityNotSubmitted   = errors.New("daily activity must be submitted before check-out")
	ErrAttendancePhotoNotFound     = errors.New("attendance photo not found")
	ErrInvalidAttendanceStatus     = errors.New("attendance status must be 1 or 2")
	ErrAttendanceAdminOnly         = errors.New("only admin can update attendance status")
	ErrAttendanceStatusRequired    = errors.New("at least one attendance status must be provided")
)

type AttendanceService struct {
	db                  *gorm.DB
	attendanceRepo      attendanceRepository.AttendanceRepository
	dailyActivityRepo   dailyActivityRepository.DailyActivityRepository
	userRepo            userRepository.UserRepository
	roleRepo            roleRepository.RoleRepository
	workScheduleRepo    workScheduleRepository.WorkScheduleRepository
	schoolLocationRepo  schoolLocationRepository.SchoolLocationRepository
	notificationService notificationService.NotificationService
	attendanceLogRepo   attendanceLogRepository.AttendanceLogRepository
}

func NewAttendanceService(
	db *gorm.DB,
	attendanceRepo attendanceRepository.AttendanceRepository,
	dailyActivityRepo dailyActivityRepository.DailyActivityRepository,
	userRepo userRepository.UserRepository,
	roleRepo roleRepository.RoleRepository,
	workScheduleRepo workScheduleRepository.WorkScheduleRepository,
	schoolLocationRepo schoolLocationRepository.SchoolLocationRepository,
	notificationService notificationService.NotificationService,
	attendanceLogRepo attendanceLogRepository.AttendanceLogRepository,
) *AttendanceService {
	return &AttendanceService{
		db:                  db,
		attendanceRepo:      attendanceRepo,
		dailyActivityRepo:   dailyActivityRepo,
		userRepo:            userRepo,
		roleRepo:            roleRepo,
		workScheduleRepo:    workScheduleRepo,
		schoolLocationRepo:  schoolLocationRepo,
		notificationService: notificationService,
		attendanceLogRepo:   attendanceLogRepo,
	}
}

func (s *AttendanceService) FindAllPaginated(
	ctx context.Context,
	userID int64,
	search string,
	//date *time.Time,
	dateStart *time.Time,
	dateEnd *time.Time,
	page int,
	perPage int,
) ([]*attendanceRepository.AttendanceListItem, int64, error) {
	if userID <= 0 {
		return nil, 0, ErrAttendanceUserNotFound
	}

	if page < 1 {
		page = 1
	}

	if perPage < 1 {
		perPage = 10
	}

	if perPage > 100 {
		perPage = 100
	}

	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return nil, 0, err
	}

	if user == nil || !user.IsActive || user.IsDeleted {
		return nil, 0, ErrAttendanceUserNotFound
	}

	role, err := s.roleRepo.FindByID(ctx, user.RoleID)
	if err != nil {
		return nil, 0, err
	}

	if role == nil || role.IsDeleted {
		return nil, 0, ErrAttendanceUserNotFound
	}

	isAdmin := strings.EqualFold(strings.TrimSpace(role.Name), "Admin")
	offset := (page - 1) * perPage

	return s.attendanceRepo.FindAllPaginated(
		ctx,
		userID,
		isAdmin,
		strings.TrimSpace(search),
		// date,
		dateStart,
		dateEnd,
		perPage,
		offset,
	)
}

func (s *AttendanceService) FindAllForExport(
	ctx context.Context,
	userID int64,
	selectedUserID int64,
	dateStart time.Time,
	dateEnd time.Time,
) ([]*attendanceRepository.AttendanceListItem, error) {
	if userID <= 0 {
		return nil, ErrAttendanceUserNotFound
	}

	if dateStart.IsZero() || dateEnd.IsZero() || dateStart.After(dateEnd) {
		return nil, errors.New("invalid attendance export date range")
	}

	// Validasi user yang sedang login.
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		return nil, err
	}

	if user == nil || !user.IsActive || user.IsDeleted {
		return nil, ErrAttendanceUserNotFound
	}

	role, err := s.roleRepo.FindByID(ctx, user.RoleID)
	if err != nil {
		return nil, err
	}

	if role == nil || role.IsDeleted {
		return nil, ErrAttendanceUserNotFound
	}

	isAdmin := strings.EqualFold(
		strings.TrimSpace(role.Name),
		"Admin",
	)

	// Jika Admin memilih user tertentu, validasi user tersebut.
	if isAdmin && selectedUserID > 0 {
		selectedUser, err := s.userRepo.FindByID(selectedUserID)
		if err != nil {
			return nil, err
		}

		if selectedUser == nil ||
			!selectedUser.IsActive ||
			selectedUser.IsDeleted {
			return nil, ErrAttendanceUserNotFound
		}

		selectedRole, err := s.roleRepo.FindByID(
			ctx,
			selectedUser.RoleID,
		)
		if err != nil {
			return nil, err
		}

		if selectedRole == nil ||
			selectedRole.IsDeleted ||
			(!strings.EqualFold(strings.TrimSpace(selectedRole.Name), "Guru") &&
				!strings.EqualFold(strings.TrimSpace(selectedRole.Name), "Karyawan")) {
			return nil, ErrAttendanceUserNotFound
		}
	}

	// Repository akan menentukan target user:
	// Admin tanpa pilihan = semua Guru dan Karyawan.
	// Admin dengan pilihan = user terpilih.
	// Non-admin = user dari JWT.
	return s.attendanceRepo.FindAllForExport(
		ctx,
		userID,
		isAdmin,
		selectedUserID,
		dateStart,
		dateEnd,
	)
}

func (s *AttendanceService) GetAttendancePhoto(
	ctx context.Context,
	attendanceID int64,
	photoType string,
) (string, error) {
	if attendanceID <= 0 {
		return "", ErrAttendanceNotFound
	}

	if photoType != "check-in" && photoType != "check-out" {
		return "", ErrAttendancePhotoNotFound
	}

	// Load attendance.
	attendance, err := s.attendanceRepo.FindByID(ctx, attendanceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrAttendanceNotFound
		}
		return "", err
	}

	if attendance == nil || attendance.IsDeleted {
		return "", ErrAttendanceNotFound
	}

	// Return only the requested photo path.
	var photoPath string

	switch photoType {
	case "check-in":
		if attendance.CheckInPhoto != nil {
			photoPath = *attendance.CheckInPhoto
		}

	case "check-out":
		if attendance.CheckOutPhoto != nil {
			photoPath = *attendance.CheckOutPhoto
		}
	}

	if strings.TrimSpace(photoPath) == "" {
		return "", ErrAttendancePhotoNotFound
	}

	return photoPath, nil
}

// CheckIn records attendance using the authenticated user's ID.
// userID must come from JWT middleware, not from the request body.
func (s *AttendanceService) CheckIn(
	ctx context.Context,
	userID int64,
	req dto.CheckInAttendanceRequest,
) (*attendanceEntity.Attendance, error) {
	serverTime := time.Now()

	clientTime, err := validateClientAttendanceTime(
		req.CheckInDate,
		req.CheckInTime,
		serverTime,
	)
	if err != nil {
		return nil, err
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return nil, err
	}
	clientTime = clientTime.In(loc)
	attendanceDate := time.Date(
		clientTime.Year(),
		clientTime.Month(),
		clientTime.Day(),
		0, 0, 0, 0,
		loc,
	)

	if strings.TrimSpace(req.CheckInPhoto) == "" {
		return nil, errors.New("check-in photo is required")
	}

	if err := validateCoordinates(req.CheckInLat, req.CheckInLng); err != nil {
		return nil, err
	}

	outOfArea, err := s.isOutsideActiveSchoolLocations(
		ctx,
		req.CheckInLat,
		req.CheckInLng,
	)
	if err != nil {
		return nil, err
	}

	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceUserNotFound
		}
		return nil, err
	}
	if user == nil || !user.IsActive || user.IsDeleted {
		return nil, ErrAttendanceUserNotFound
	}

	role, err := s.roleRepo.FindByID(ctx, user.RoleID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceRoleNotFound
		}
		return nil, err
	}
	if role == nil || role.IsDeleted {
		return nil, ErrAttendanceRoleNotFound
	}

	var scheduleStart *string
	var scheduleEnd *string
	isLate := false

	if !role.IsTeacher {
		if user.WorkScheduleID == nil {
			return nil, ErrAttendanceScheduleRequired
		}

		schedule, err := s.workScheduleRepo.FindByID(ctx, *user.WorkScheduleID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, ErrAttendanceScheduleRequired
			}
			return nil, err
		}
		if schedule == nil || schedule.IsDeleted || schedule.IsFlexible {
			return nil, ErrAttendanceScheduleRequired
		}
		if schedule.StartTime == nil || schedule.EndTime == nil {
			return nil, ErrAttendanceScheduleRequired
		}

		startTime, err := parseScheduleTime(*schedule.StartTime)
		if err != nil {
			return nil, err
		}

		scheduleStart = schedule.StartTime
		scheduleEnd = schedule.EndTime

		checkInClock := clientTime.Hour()*3600 +
			clientTime.Minute()*60 +
			clientTime.Second()

		isLate = checkInClock > startTime
	}

	existing, err := s.attendanceRepo.FindByUserAndDate(
		ctx,
		userID,
		attendanceDate,
	)
	if err == nil && existing != nil {
		return nil, ErrAttendanceAlreadyExists
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	createdAt := time.Now()
	createdBy := userID

	attendance := &attendanceEntity.Attendance{
		UserID:             userID,
		AttendanceDate:     attendanceDate,
		ScheduledStartTime: scheduleStart,
		ScheduledEndTime:   scheduleEnd,
		CheckInTime:        &clientTime,
		CheckInPhoto:       &req.CheckInPhoto,
		CheckInLat:         &req.CheckInLat,
		CheckInLng:         &req.CheckInLng,
		IsLate:             isLate,

		// Status check-out tetap false karena belum check-out.
		IsOutOfArea: false,

		// Status khusus check-in.
		IsOutOfAreaIn: outOfArea,

		CreatedBy: &createdBy,

		CreatedAt:    createdAt,
		IsDeleted:    false,
		KeteranganIn: req.KeteranganIn,
	}

	// if err := s.attendanceRepo.Create(ctx, attendance); err != nil {
	// 	// The database's unique (user_id, attendance_date) constraint
	// 	// remains the final protection against concurrent check-ins.
	// 	return nil, err
	// }

	// return attendance, nil

	if err := s.attendanceRepo.Create(ctx, attendance); err != nil {
		// The database's unique (user_id, attendance_date) constraint
		// remains the final protection against concurrent check-ins.
		return nil, err
	}

	// Kirim notifikasi WhatsApp jika check-in dilakukan di luar area.
	if outOfArea {

		keterangan := ""
		if req.KeteranganIn != nil {
			keterangan = strings.TrimSpace(*req.KeteranganIn)
		}

		message := fmt.Sprintf(
			"⚠️ NOTIFIKASI CHECK-IN DI LUAR AREA SEKOLAH\n\n"+
				"Nama: %s\n"+
				"Tanggal: %s\n"+
				"Waktu Check-in: %s\n"+
				"Lokasi: https://www.google.com/maps?q=%f,%f\n"+
				"Keterangan: %s\n\n"+
				"Notifikasi otomatis dari Sistem Presensi.",

			user.FullName,
			attendanceDate.Format("02-01-2006"),
			clientTime.Format("15:04:05"),
			req.CheckInLat,
			req.CheckInLng,
			keterangan,
		)

		if err := s.notificationService.SendWhatsAppToAdmins(
			ctx,
			attendance.ID,
			userID,
			message,
		); err != nil {
			// Kegagalan notifikasi tidak membatalkan check-in.
		}
	}

	return attendance, nil
}

// CheckOut updates attendance and locks the daily activity in one transaction.
func (s *AttendanceService) CheckOut(
	ctx context.Context,
	userID int64,
	req *dto.CheckOutAttendanceRequest,
) (*attendanceEntity.Attendance, error) {
	serverTime := time.Now()

	clientTime, err := validateClientAttendanceTime(
		req.CheckOutDate,
		req.CheckOutTime,
		serverTime,
	)
	if err != nil {
		return nil, err
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return nil, err
	}

	serverTime = serverTime.In(loc)
	clientTime = clientTime.In(loc)

	attendanceDate := time.Date(
		serverTime.Year(),
		serverTime.Month(),
		serverTime.Day(),
		0, 0, 0, 0,
		loc,
	)

	if strings.TrimSpace(req.CheckOutPhoto) == "" {
		return nil, errors.New("check-out photo is required")
	}
	if req.CheckOutLat == nil || req.CheckOutLng == nil {
		return nil, ErrInvalidCoordinates
	}
	if err := validateCoordinates(*req.CheckOutLat, *req.CheckOutLng); err != nil {
		return nil, err
	}

	// Resolve the user's role before entering the transaction.
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceUserNotFound
		}
		return nil, err
	}
	if user == nil || !user.IsActive || user.IsDeleted {
		return nil, ErrAttendanceUserNotFound
	}

	role, err := s.roleRepo.FindByID(ctx, user.RoleID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceRoleNotFound
		}
		return nil, err
	}
	if role == nil || role.IsDeleted {
		return nil, ErrAttendanceRoleNotFound
	}

	var updatedAttendance *attendanceEntity.Attendance

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txAttendanceRepo := s.attendanceRepo.WithTx(tx)
		txDailyActivityRepo := s.dailyActivityRepo.WithTx(tx)

		attendance, err := txAttendanceRepo.FindByUserAndDateForUpdate(
			ctx,
			userID,
			attendanceDate,
		)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAttendanceNotFound
			}
			return err
		}

		// Never allow one user to check out another user's attendance.
		if attendance.UserID != userID {
			return ErrAttendanceNotFound
		}
		if attendance.CheckOutTime != nil {
			return ErrAttendanceAlreadyCheckedOut
		}

		if !role.IsTeacher {
			if attendance.ScheduledEndTime == nil {
				return ErrAttendanceScheduleRequired
			}

			endTime, err := parseScheduleTime(*attendance.ScheduledEndTime)
			if err != nil {
				return err
			}

			checkOutClock := clientTime.Hour()*3600 +
				clientTime.Minute()*60 +
				clientTime.Second()

			if checkOutClock < endTime {
				return ErrAttendanceScheduleNotEnded
			}
		}

		activity, err := txDailyActivityRepo.FindByUserAndDateForUpdate(
			ctx,
			userID,
			attendance.AttendanceDate,
		)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrDailyActivityRequired
			}
			return err
		}
		if activity == nil {
			return ErrDailyActivityRequired
		}
		if strings.TrimSpace(activity.Description) == "" ||
			(activity.Status != 2 && activity.Status != 3) {
			return ErrDailyActivityNotSubmitted
		}

		outOfArea, err := s.isOutsideActiveSchoolLocations(
			ctx,
			*req.CheckOutLat,
			*req.CheckOutLng,
		)
		if err != nil {
			return err
		}

		checkOutPhoto := req.CheckOutPhoto
		checkOutLat := *req.CheckOutLat
		checkOutLng := *req.CheckOutLng
		updatedBy := userID
		updatedAt := time.Now()

		attendance.CheckOutTime = &clientTime
		attendance.CheckOutPhoto = &checkOutPhoto
		attendance.CheckOutLat = &checkOutLat
		attendance.CheckOutLng = &checkOutLng
		attendance.IsOutOfArea = outOfArea
		attendance.UpdatedBy = &updatedBy
		attendance.UpdatedAt = &updatedAt
		attendance.KeteranganOut = req.KeteranganOut

		if err := txAttendanceRepo.Update(ctx, attendance); err != nil {
			return err
		}

		updatedAttendance = attendance
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Any WhatsApp notification for out-of-area check-outs should be sent
	// after the transaction commits, through a notifier integration.
	// Send WhatsApp notification after transaction successfully commits.
	if updatedAttendance.IsOutOfArea {

		keterangan := ""
		if updatedAttendance.KeteranganOut != nil {
			keterangan = strings.TrimSpace(*updatedAttendance.KeteranganOut)
		}

		message := fmt.Sprintf(
			"⚠️ NOTIFIKASI CHECKOUT DI LUAR AREA SEKOLAH\n\n"+
				"Nama: %s\n"+
				"Tanggal: %s\n"+
				"Waktu Checkout: %s\n"+
				"Lokasi: https://www.google.com/maps?q=%f,%f\n"+
				"Keterangan: %s\n\n"+
				"Notifikasi otomatis dari Sistem Presensi.",
			user.FullName,
			attendanceDate.Format("02-01-2006"),
			clientTime.Format("15:04:05"),
			*updatedAttendance.CheckOutLat,
			*updatedAttendance.CheckOutLng,
			keterangan,
		)

		if err := s.notificationService.SendWhatsAppToAdmins(
			ctx,
			updatedAttendance.ID,
			userID,
			message,
		); err != nil {
			// Notification failure must not affect successful checkout.
		}

	}

	return updatedAttendance, nil
}

func parseScheduleTime(value string) (int, error) {
	value = strings.TrimSpace(value)

	for _, layout := range []string{"15:04:05", "15:04"} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed.Hour()*3600 +
				parsed.Minute()*60 +
				parsed.Second(), nil
		}
	}

	return 0, fmt.Errorf("invalid work schedule time format: %q", value)
}

func validateCoordinates(latitude, longitude float64) error {
	if math.IsNaN(latitude) || math.IsInf(latitude, 0) ||
		math.IsNaN(longitude) || math.IsInf(longitude, 0) ||
		latitude < -90 || latitude > 90 ||
		longitude < -180 || longitude > 180 {
		return ErrInvalidCoordinates
	}
	return nil
}

func (s *AttendanceService) isOutsideActiveSchoolLocations(
	ctx context.Context,
	latitude float64,
	longitude float64,
) (bool, error) {
	locations, err := s.schoolLocationRepo.FindAll(ctx)
	if err != nil {
		return false, err
	}

	hasActiveLocation := false

	for _, location := range locations {
		if location.IsDeleted || !location.IsActive {
			continue
		}

		hasActiveLocation = true

		distance := distanceMeters(
			latitude,
			longitude,
			location.Latitude,
			location.Longitude,
		)

		if distance <= float64(location.RadiusMeters) {
			return false, nil
		}
	}

	if !hasActiveLocation {
		return false, ErrSchoolLocationUnavailable
	}

	return true, nil
}

func distanceMeters(
	lat1, lon1, lat2, lon2 float64,
) float64 {
	const earthRadiusMeters = 6371000.0

	toRadians := func(degrees float64) float64 {
		return degrees * math.Pi / 180
	}

	phi1 := toRadians(lat1)
	phi2 := toRadians(lat2)
	deltaPhi := toRadians(lat2 - lat1)
	deltaLambda := toRadians(lon2 - lon1)

	a := math.Sin(deltaPhi/2)*math.Sin(deltaPhi/2) +
		math.Cos(phi1)*math.Cos(phi2)*
			math.Sin(deltaLambda/2)*math.Sin(deltaLambda/2)

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return earthRadiusMeters * c
}

func (s *AttendanceService) GetAttendanceDetail(
	ctx context.Context,
	userID int64,
	attendanceID int64,
) (*attendanceEntity.Attendance, error) {
	if userID <= 0 || attendanceID <= 0 {
		return nil, ErrAttendanceNotFound
	}

	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceUserNotFound
		}
		return nil, err
	}

	if user == nil || !user.IsActive || user.IsDeleted {
		return nil, ErrAttendanceUserNotFound
	}

	attendance, err := s.attendanceRepo.FindByID(ctx, attendanceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceNotFound
		}
		return nil, err
	}

	if attendance == nil || attendance.IsDeleted {
		return nil, ErrAttendanceNotFound
	}

	role, err := s.roleRepo.FindByID(ctx, user.RoleID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceRoleNotFound
		}
		return nil, err
	}

	if role == nil || role.IsDeleted {
		return nil, ErrAttendanceRoleNotFound
	}

	isAdmin := strings.EqualFold(
		strings.TrimSpace(role.Name),
		"Admin",
	)

	if attendance.UserID != userID && !isAdmin {
		return nil, ErrAttendanceNotFound
	}

	return attendance, nil
}
func (s *AttendanceService) GetTodayAttendance(
	ctx context.Context,
	userID int64,
) (*attendanceEntity.Attendance, error) {
	if userID <= 0 {
		return nil, ErrAttendanceUserNotFound
	}

	// Validate authenticated user.
	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceUserNotFound
		}
		return nil, err
	}

	if user == nil || !user.IsActive || user.IsDeleted {
		return nil, ErrAttendanceUserNotFound
	}

	// Get today's date using Asia/Jakarta timezone.
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return nil, err
	}

	now := time.Now().In(loc)

	attendanceDate := time.Date(
		now.Year(),
		now.Month(),
		now.Day(),
		0, 0, 0, 0,
		loc,
	)

	// Find attendance belonging to the authenticated user.
	attendance, err := s.attendanceRepo.FindByUserAndDate(
		ctx,
		userID,
		attendanceDate,
	)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceNotFound
		}
		return nil, err
	}

	if attendance == nil || attendance.IsDeleted {
		return nil, ErrAttendanceNotFound
	}

	return attendance, nil
}

func (s *AttendanceService) GetSummary(
	ctx context.Context,
	date time.Time,
) (*dto.AttendanceSummaryResponse, error) {
	summary, err := s.attendanceRepo.GetSummary(ctx, date)
	if err != nil {
		return nil, err
	}

	return &dto.AttendanceSummaryResponse{
		Date:        date.Format("2006-01-02"),
		TotalUsers:  summary.TotalUsers,
		ClockIn:     summary.ClockIn,
		ClockOut:    summary.ClockOut,
		NotAttended: summary.NotAttended,
	}, nil
}

func (s *AttendanceService) GetSummaryRange(
	ctx context.Context,
	userID int64,
	dateStart time.Time,
	dateEnd time.Time,
) (*dto.AttendanceSummaryRangeResponse, error) {
	if userID <= 0 {
		return nil, ErrAttendanceUserNotFound
	}

	user, err := s.userRepo.FindByID(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceUserNotFound
		}
		return nil, err
	}

	if user == nil || !user.IsActive || user.IsDeleted {
		return nil, ErrAttendanceUserNotFound
	}

	role, err := s.roleRepo.FindByID(ctx, user.RoleID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceRoleNotFound
		}
		return nil, err
	}

	if role == nil || role.IsDeleted {
		return nil, ErrAttendanceRoleNotFound
	}

	isAdmin := strings.EqualFold(
		strings.TrimSpace(role.Name),
		"Admin",
	)

	summary, err := s.attendanceRepo.GetSummaryRange(
		ctx,
		dateStart,
		dateEnd,
		userID,
		isAdmin,
	)
	if err != nil {
		return nil, err
	}

	return &dto.AttendanceSummaryRangeResponse{
		DateStart:   dateStart.Format("2006-01-02"),
		DateEnd:     dateEnd.Format("2006-01-02"),
		TotalUsers:  summary.TotalUsers,
		ClockIn:     summary.ClockIn,
		ClockOut:    summary.ClockOut,
		NotAttended: summary.NotAttended,
	}, nil
}

// AdminUpdateAttendance changes check-in and/or check-out status and records
// each actual status change in attendance_logs within the same transaction.
// AdminUpdateAttendance changes check-in and/or check-out status and records
// each actual status change in attendance_logs within the same transaction.

func (s *AttendanceService) AdminUpdateAttendance(
	ctx context.Context,
	adminID int64,
	req dto.AdminUpdateAttendanceRequest,
) (*attendanceEntity.Attendance, error) {
	if adminID <= 0 {
		return nil, ErrAttendanceUserNotFound
	}
	if req.UserID <= 0 {
		return nil, ErrAttendanceUserNotFound
	}
	if req.StatusIn == nil && req.StatusOut == nil {
		return nil, ErrAttendanceStatusRequired
	}
	if req.StatusIn != nil && *req.StatusIn != 1 && *req.StatusIn != 2 {
		return nil, ErrInvalidAttendanceStatus
	}
	if req.StatusOut != nil && *req.StatusOut != 1 && *req.StatusOut != 2 {
		return nil, ErrInvalidAttendanceStatus
	}

	description := strings.TrimSpace(req.Description)
	if description == "" {
		return nil, errors.New("attendance change description is required")
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return nil, err
	}

	attendanceDate := time.Now().In(loc)
	dateParam := strings.TrimSpace(req.AttendanceDate)

	if dateParam != "" {
		attendanceDate, err = time.ParseInLocation(
			"2006-01-02",
			dateParam,
			loc,
		)
		if err != nil {
			return nil, errors.New(
				"attendance_date must use YYYY-MM-DD format",
			)
		}
	}

	attendanceDate = time.Date(
		attendanceDate.Year(),
		attendanceDate.Month(),
		attendanceDate.Day(),
		0, 0, 0, 0,
		loc,
	)

	// Only Admin may change another user's attendance status.
	admin, err := s.userRepo.FindByID(adminID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceUserNotFound
		}
		return nil, err
	}
	if admin == nil || !admin.IsActive || admin.IsDeleted {
		return nil, ErrAttendanceUserNotFound
	}

	adminRole, err := s.roleRepo.FindByID(ctx, admin.RoleID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceRoleNotFound
		}
		return nil, err
	}
	if adminRole == nil || adminRole.IsDeleted {
		return nil, ErrAttendanceRoleNotFound
	}
	if !strings.EqualFold(strings.TrimSpace(adminRole.Name), "Admin") {
		return nil, ErrAttendanceAdminOnly
	}

	targetUser, err := s.userRepo.FindByID(req.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceUserNotFound
		}
		return nil, err
	}
	if targetUser == nil || !targetUser.IsActive || targetUser.IsDeleted {
		return nil, ErrAttendanceUserNotFound
	}

	var result *attendanceEntity.Attendance

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txAttendanceRepo := s.attendanceRepo.WithTx(tx)
		txAttendanceLogRepo := s.attendanceLogRepo.WithTx(tx)

		attendance, findErr := txAttendanceRepo.FindByUserAndDateForUpdate(
			ctx,
			req.UserID,
			attendanceDate,
		)

		isNew := false
		if findErr != nil {
			if !errors.Is(findErr, gorm.ErrRecordNotFound) {
				return findErr
			}

			isNew = true
			createdBy := adminID
			now := time.Now()
			attendance = &attendanceEntity.Attendance{
				UserID:         req.UserID,
				AttendanceDate: attendanceDate,
				CreatedBy:      &createdBy,
				CreatedAt:      now,
				IsDeleted:      false,
			}
		}

		// Keep logs in memory until the attendance row has an ID.
		pendingLogs := make([]*attendanceEntity.AttendanceLog, 0, 2)

		// CHECK-IN
		if req.StatusIn != nil {
			oldSnapshot := map[string]interface{}{
				"status_in":         attendance.StatusIn,
				"check_in_time":     attendance.CheckInTime,
				"check_in_photo":    attendance.CheckInPhoto,
				"check_in_lat":      attendance.CheckInLat,
				"check_in_lng":      attendance.CheckInLng,
				"keterangan_in":     attendance.KeteranganIn,
				"is_out_of_area_in": attendance.IsOutOfAreaIn,
				"is_late":           attendance.IsLate,
			}

			oldStatus := attendance.StatusIn
			statusChanged := oldStatus == nil || *oldStatus != *req.StatusIn

			if statusChanged {
				status := *req.StatusIn
				attendance.StatusIn = &status

				if status == 1 {
					checkInTime := time.Date(
						attendanceDate.Year(),
						attendanceDate.Month(),
						attendanceDate.Day(),
						6, 30, 0, 0,
						loc,
					)
					attendance.CheckInTime = &checkInTime
				}

				if status == 2 {
					attendance.CheckInTime = nil
					attendance.CheckInPhoto = nil
					attendance.CheckInLat = nil
					attendance.CheckInLng = nil
					attendance.KeteranganIn = nil
					attendance.IsOutOfAreaIn = false
					attendance.IsLate = false
				}

				newSnapshot := map[string]interface{}{
					"status_in":         attendance.StatusIn,
					"check_in_time":     attendance.CheckInTime,
					"check_in_photo":    attendance.CheckInPhoto,
					"check_in_lat":      attendance.CheckInLat,
					"check_in_lng":      attendance.CheckInLng,
					"keterangan_in":     attendance.KeteranganIn,
					"is_out_of_area_in": attendance.IsOutOfAreaIn,
					"is_late":           attendance.IsLate,
				}

				oldJSON, marshalErr := json.Marshal(oldSnapshot)
				if marshalErr != nil {
					return marshalErr
				}

				newJSON, marshalErr := json.Marshal(newSnapshot)
				if marshalErr != nil {
					return marshalErr
				}

				now := time.Now()
				pendingLogs = append(pendingLogs, &attendanceEntity.AttendanceLog{
					UserID:         req.UserID,
					AttendanceDate: attendanceDate,
					AttendanceType: "check-in",
					OldData:        oldJSON,
					NewData:        newJSON,
					Description:    &description,
					ChangedBy:      adminID,
					ChangedAt:      now,
				})
			}
		}

		// CHECK-OUT
		if req.StatusOut != nil {
			oldSnapshot := map[string]interface{}{
				"status_out":      attendance.StatusOut,
				"check_out_time":  attendance.CheckOutTime,
				"check_out_photo": attendance.CheckOutPhoto,
				"check_out_lat":   attendance.CheckOutLat,
				"check_out_lng":   attendance.CheckOutLng,
				"keterangan_out":  attendance.KeteranganOut,
				"is_out_of_area":  attendance.IsOutOfArea,
			}

			oldStatus := attendance.StatusOut
			statusChanged := oldStatus == nil || *oldStatus != *req.StatusOut

			if statusChanged {
				status := *req.StatusOut
				attendance.StatusOut = &status

				if status == 1 {
					checkOutTime := time.Date(
						attendanceDate.Year(),
						attendanceDate.Month(),
						attendanceDate.Day(),
						13, 0, 0, 0,
						loc,
					)
					attendance.CheckOutTime = &checkOutTime
				}

				if status == 2 {
					attendance.CheckOutTime = nil
					attendance.CheckOutPhoto = nil
					attendance.CheckOutLat = nil
					attendance.CheckOutLng = nil
					attendance.KeteranganOut = nil
					attendance.IsOutOfArea = false
				}

				newSnapshot := map[string]interface{}{
					"status_out":      attendance.StatusOut,
					"check_out_time":  attendance.CheckOutTime,
					"check_out_photo": attendance.CheckOutPhoto,
					"check_out_lat":   attendance.CheckOutLat,
					"check_out_lng":   attendance.CheckOutLng,
					"keterangan_out":  attendance.KeteranganOut,
					"is_out_of_area":  attendance.IsOutOfArea,
				}

				oldJSON, marshalErr := json.Marshal(oldSnapshot)
				if marshalErr != nil {
					return marshalErr
				}

				newJSON, marshalErr := json.Marshal(newSnapshot)
				if marshalErr != nil {
					return marshalErr
				}

				now := time.Now()
				pendingLogs = append(pendingLogs, &attendanceEntity.AttendanceLog{
					UserID:         req.UserID,
					AttendanceDate: attendanceDate,
					AttendanceType: "check-out",
					OldData:        oldJSON,
					NewData:        newJSON,
					Description:    &description,
					ChangedBy:      adminID,
					ChangedAt:      now,
				})
			}
		}

		// Persist attendance first so both new and existing records have an ID.
		if isNew {
			if len(pendingLogs) == 0 {
				return errors.New("no attendance status change detected")
			}

			if err := txAttendanceRepo.Create(ctx, attendance); err != nil {
				return err
			}
		} else if len(pendingLogs) > 0 {
			updatedBy := adminID
			updatedAt := time.Now()
			attendance.UpdatedBy = &updatedBy
			attendance.UpdatedAt = &updatedAt

			if err := txAttendanceRepo.Update(ctx, attendance); err != nil {
				return err
			}
		}

		attendanceID := attendance.ID
		for _, log := range pendingLogs {
			log.AttendanceID = &attendanceID

			if err := txAttendanceLogRepo.Create(ctx, log); err != nil {
				return err
			}
		}

		result = attendance
		return nil
	})

	if err != nil {
		return nil, err
	}

	return result, nil
}
