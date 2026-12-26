package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	attendanceRepository "be-presensi/internal/modules/attendance/repository"
	"be-presensi/internal/modules/daily_activity/dto"
	"be-presensi/internal/modules/daily_activity/entity"
	dailyActivityRepository "be-presensi/internal/modules/daily_activity/repository"

	userRepository "be-presensi/internal/modules/user/repository"

	"gorm.io/gorm"
)

var (
	ErrAttendanceNotFound        = errors.New("attendance not found")
	ErrAttendanceAlreadyChecked  = errors.New("attendance has already been checked out")
	ErrActivityAlreadyExists     = errors.New("daily activity already exists")
	ErrActivityNotFound          = errors.New("daily activity not found")
	ErrActivityLocked            = errors.New("daily activity is already locked")
	ErrDescriptionRequired       = errors.New("description is required")
	ErrCheckInRequired           = errors.New("please check in before creating daily activity")
	ErrDailyActivityUserNotFound = errors.New("daily activity user not found")
)

type DailyActivityService struct {
	db             *gorm.DB
	attendanceRepo attendanceRepository.AttendanceRepository
	activityRepo   dailyActivityRepository.DailyActivityRepository
	userRepo       userRepository.UserRepository
}

func NewDailyActivityService(
	db *gorm.DB,
	attendanceRepo attendanceRepository.AttendanceRepository,
	activityRepo dailyActivityRepository.DailyActivityRepository,
	userRepo userRepository.UserRepository,
) *DailyActivityService {
	return &DailyActivityService{
		db:             db,
		attendanceRepo: attendanceRepo,
		activityRepo:   activityRepo,
		userRepo:       userRepo,
	}
}

func (s *DailyActivityService) Create(
	ctx context.Context,
	userID int64,
	attendanceID int64,
	req dto.CreateDailyActivityRequest,
) (*entity.DailyActivity, error) {
	description := strings.TrimSpace(req.Description)
	if description == "" {
		return nil, ErrDescriptionRequired
	}

	var result *entity.DailyActivity

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txAttendanceRepo := s.attendanceRepo.WithTx(tx)
		txActivityRepo := s.activityRepo.WithTx(tx)

		attendance, err := txAttendanceRepo.FindByIDForUpdate(
			ctx,
			attendanceID,
		)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAttendanceNotFound
			}
			return err
		}

		if attendance.UserID != userID {
			return ErrAttendanceNotFound
		}
		if attendance.CheckOutTime != nil {
			return ErrAttendanceAlreadyChecked
		}

		existing, err := txActivityRepo.FindByAttendanceID(
			ctx,
			attendanceID,
			userID,
		)
		if err == nil && existing != nil {
			return ErrActivityAlreadyExists
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		now := time.Now()
		createdBy := userID

		activity := &entity.DailyActivity{
			AttendanceID: attendance.ID,
			UserID:       userID,
			ActivityDate: attendance.AttendanceDate,
			Description:  description,
			IsLocked:     false,
			CreatedBy:    &createdBy,
			CreatedAt:    now,
			IsDeleted:    false,
		}

		if err := txActivityRepo.Create(ctx, activity); err != nil {
			return err
		}

		result = activity
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (s *DailyActivityService) GetByAttendance(
	ctx context.Context,
	userID int64,
	attendanceID int64,
) (*entity.DailyActivity, error) {
	attendance, err := s.attendanceRepo.FindByID(ctx, attendanceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAttendanceNotFound
		}
		return nil, err
	}

	if attendance.UserID != userID {
		return nil, ErrAttendanceNotFound
	}

	activity, err := s.activityRepo.FindByAttendanceID(
		ctx,
		attendanceID,
		userID,
	)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrActivityNotFound
		}
		return nil, err
	}

	return activity, nil
}

func (s *DailyActivityService) Update(
	ctx context.Context,
	userID int64,
	attendanceID int64,
	req dto.UpdateDailyActivityRequest,
) (*entity.DailyActivity, error) {
	description := strings.TrimSpace(req.Description)
	if description == "" {
		return nil, ErrDescriptionRequired
	}

	var result *entity.DailyActivity

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txAttendanceRepo := s.attendanceRepo.WithTx(tx)
		txActivityRepo := s.activityRepo.WithTx(tx)

		attendance, err := txAttendanceRepo.FindByIDForUpdate(
			ctx,
			attendanceID,
		)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAttendanceNotFound
			}
			return err
		}

		if attendance.UserID != userID {
			return ErrAttendanceNotFound
		}

		activity, err := txActivityRepo.FindByAttendanceIDForUpdate(
			ctx,
			attendanceID,
			userID,
		)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrActivityNotFound
			}
			return err
		}

		if activity.IsLocked || attendance.CheckOutTime != nil {
			return ErrActivityLocked
		}

		now := time.Now()
		updatedBy := userID

		activity.Description = description
		activity.UpdatedBy = &updatedBy
		activity.UpdatedAt = &now

		if err := txActivityRepo.Update(ctx, activity); err != nil {
			return err
		}

		result = activity
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (s *DailyActivityService) GetByDate(
	ctx context.Context,
	userID int64,
	activityDate time.Time,
) (*entity.DailyActivity, error) {
	activity, err := s.activityRepo.FindByUserAndDate(
		ctx,
		userID,
		activityDate,
	)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrActivityNotFound
		}
		return nil, err
	}

	return activity, nil
}

const (
	DailyActivityStatusDraft     int16 = 1
	DailyActivityStatusSubmitted int16 = 2
	DailyActivityStatusApproved  int16 = 3
	DailyActivityStatusRevision  int16 = 4
)

func (s *DailyActivityService) Upsert(
	ctx context.Context,
	userID int64,
	req dto.UpsertDailyActivityRequest,
) (*entity.DailyActivity, error) {
	action := strings.TrimSpace(req.Action)
	description := strings.TrimSpace(req.Description)

	if action != "draft" && action != "submit" {
		return nil, errors.New("invalid daily activity action")
	}

	if action == "submit" && description == "" {
		return nil, ErrDescriptionRequired
	}

	// Gunakan timezone Asia/Jakarta untuk menentukan tanggal aktivitas.
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return nil, err
	}

	var activityDate time.Time

	if strings.TrimSpace(req.ActivityDate) == "" {
		now := time.Now().In(loc)
		activityDate = time.Date(
			now.Year(), now.Month(), now.Day(),
			0, 0, 0, 0, loc,
		)
	} else {
		activityDate, err = time.ParseInLocation(
			"2006-01-02",
			strings.TrimSpace(req.ActivityDate),
			loc,
		)
		if err != nil {
			return nil, errors.New("invalid activity_date format, use YYYY-MM-DD")
		}
	}

	var result *entity.DailyActivity

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txAttendanceRepo := s.attendanceRepo.WithTx(tx)
		txActivityRepo := s.activityRepo.WithTx(tx)

		// Wajib sudah check-in pada tanggal aktivitas.
		attendance, err := txAttendanceRepo.FindByUserAndDate(
			ctx,
			userID,
			activityDate,
		)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrCheckInRequired
			}
			return err
		}

		if attendance == nil {
			return ErrCheckInRequired
		}

		// Cari Daily Activity berdasarkan user dan tanggal.
		activity, err := txActivityRepo.FindByUserAndDateForUpdate(
			ctx,
			userID,
			activityDate,
		)

		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Tidak boleh membuat Daily Activity baru setelah Check Out.
			if attendance.CheckOutTime != nil {
				return ErrAttendanceAlreadyChecked
			}

			now := time.Now()

			status := DailyActivityStatusDraft
			isLocked := false

			if action == "submit" {
				status = DailyActivityStatusSubmitted
				isLocked = true
			}

			activity = &entity.DailyActivity{
				AttendanceID: attendance.ID,
				UserID:       userID,
				ActivityDate: activityDate,
				Description:  description,
				Status:       status,
				IsLocked:     isLocked,
				CreatedBy:    &userID,
				CreatedAt:    now,
				UpdatedAt:    &now,
				UpdatedBy:    &userID,
				IsDeleted:    false,
			}

			if err := txActivityRepo.Create(ctx, activity); err != nil {
				return err
			}

			result = activity

		} else {
			if err != nil {
				return err
			}

			// Setelah Check Out, hanya Revision yang boleh diedit.
			if attendance.CheckOutTime != nil &&
				activity.Status != DailyActivityStatusRevision {
				return ErrAttendanceAlreadyChecked
			}

			// Draft dan Revision boleh diedit selama tidak terkunci.
			if (activity.Status != DailyActivityStatusDraft &&
				activity.Status != DailyActivityStatusRevision) ||
				activity.IsLocked {
				return ErrActivityLocked
			}

			now := time.Now()

			activity.Description = description
			activity.UpdatedBy = &userID
			activity.UpdatedAt = &now

			if action == "submit" {
				activity.Status = DailyActivityStatusSubmitted
				activity.IsLocked = true
			}

			if err := txActivityRepo.Update(ctx, activity); err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrActivityLocked
				}
				return err
			}

			result = activity
		}

		// Ambil nama user untuk response.
		var user struct {
			FullName string
		}

		if err := tx.Table("users").
			Select("full_name").
			Where("id = ?", userID).
			Take(&user).Error; err != nil {
			return err
		}

		result.UserName = user.FullName

		return nil
	})

	if err != nil {
		return nil, err
	}

	return result, nil
}

func (s *DailyActivityService) UpsertOld1(
	ctx context.Context,
	userID int64,
	req dto.UpsertDailyActivityRequest,
) (*entity.DailyActivity, error) {
	action := strings.TrimSpace(req.Action)
	description := strings.TrimSpace(req.Description)

	if action != "draft" && action != "submit" {
		return nil, errors.New("invalid daily activity action")
	}

	if action == "submit" && description == "" {
		return nil, ErrDescriptionRequired
	}

	// Gunakan timezone Asia/Jakarta untuk menentukan tanggal aktivitas.
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return nil, err
	}

	var activityDate time.Time

	if strings.TrimSpace(req.ActivityDate) == "" {
		now := time.Now().In(loc)
		activityDate = time.Date(
			now.Year(), now.Month(), now.Day(),
			0, 0, 0, 0, loc,
		)
	} else {
		activityDate, err = time.ParseInLocation(
			"2006-01-02",
			strings.TrimSpace(req.ActivityDate),
			loc,
		)
		if err != nil {
			return nil, errors.New("invalid activity_date format, use YYYY-MM-DD")
		}
	}

	var result *entity.DailyActivity

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txAttendanceRepo := s.attendanceRepo.WithTx(tx)
		txActivityRepo := s.activityRepo.WithTx(tx)

		// Wajib sudah check-in pada tanggal aktivitas.
		attendance, err := txAttendanceRepo.FindByUserAndDate(
			ctx,
			userID,
			activityDate,
		)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrCheckInRequired
			}
			return err
		}

		if attendance == nil {
			return ErrCheckInRequired
		}

		// Daily Activity tidak dapat diubah setelah checkout.
		if attendance.CheckOutTime != nil {
			return ErrAttendanceAlreadyChecked
		}

		// Cari Daily Activity berdasarkan user dan tanggal.
		activity, err := txActivityRepo.FindByUserAndDateForUpdate(
			ctx,
			userID,
			activityDate,
		)

		if errors.Is(err, gorm.ErrRecordNotFound) {
			now := time.Now()

			status := DailyActivityStatusDraft
			isLocked := false

			if action == "submit" {
				status = DailyActivityStatusSubmitted
				isLocked = true
			}

			activity = &entity.DailyActivity{
				AttendanceID: attendance.ID,
				UserID:       userID,
				ActivityDate: activityDate,
				Description:  description,
				Status:       status,
				IsLocked:     isLocked,
				CreatedBy:    &userID,
				CreatedAt:    now,
				UpdatedAt:    &now,
				UpdatedBy:    &userID,
				IsDeleted:    false,
			}

			if err := txActivityRepo.Create(ctx, activity); err != nil {
				return err
			}

			result = activity
			return nil
		}

		if err != nil {
			return err
		}

		// Hanya Draft yang boleh diedit.
		// Draft dan Revision boleh diedit selama tidak terkunci.
		if (activity.Status != DailyActivityStatusDraft &&
			activity.Status != DailyActivityStatusRevision) ||
			activity.IsLocked {
			return ErrActivityLocked
		}

		now := time.Now()

		activity.Description = description
		activity.UpdatedBy = &userID
		activity.UpdatedAt = &now

		if action == "submit" {
			activity.Status = DailyActivityStatusSubmitted
			activity.IsLocked = true
		}

		if err := txActivityRepo.Update(ctx, activity); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrActivityLocked
			}
			return err
		}

		result = activity
		return nil
	})

	if err != nil {
		return nil, err
	}

	return result, nil
}

func (s *DailyActivityService) UpsertOld(
	ctx context.Context,
	userID int64,
	attendanceID int64,
	req dto.UpsertDailyActivityRequest,
) (*entity.DailyActivity, error) {
	action := strings.TrimSpace(req.Action)
	description := strings.TrimSpace(req.Description)

	if action != "draft" && action != "submit" {
		return nil, errors.New("invalid daily activity action")
	}

	// Laporan yang dikirim harus memiliki deskripsi.
	if action == "submit" && description == "" {
		return nil, ErrDescriptionRequired
	}

	var result *entity.DailyActivity

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		attendanceRepo := s.attendanceRepo.WithTx(tx)
		activityRepo := s.activityRepo.WithTx(tx)

		attendance, err := attendanceRepo.FindByIDForUpdate(
			ctx,
			attendanceID,
		)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAttendanceNotFound
			}
			return err
		}

		if attendance.UserID != userID {
			return ErrAttendanceNotFound
		}

		if attendance.CheckOutTime != nil {
			return ErrAttendanceAlreadyChecked
		}

		activity, err := activityRepo.FindByAttendanceIDForUpdate(
			ctx,
			attendanceID,
			userID,
		)

		if errors.Is(err, gorm.ErrRecordNotFound) {
			now := time.Now()

			status := DailyActivityStatusDraft
			isLocked := false

			if action == "submit" {
				status = DailyActivityStatusSubmitted
				isLocked = true
			}

			activity = &entity.DailyActivity{
				AttendanceID: attendanceID,
				UserID:       userID,
				ActivityDate: attendance.AttendanceDate,
				Description:  description,
				Status:       status,
				IsLocked:     isLocked,
				CreatedBy:    &userID,
				CreatedAt:    now,
				IsDeleted:    false,
			}

			if err := activityRepo.Create(ctx, activity); err != nil {
				return err
			}

			result = activity
			return nil
		}

		if err != nil {
			return err
		}

		// Laporan yang sudah disubmit atau approved tidak dapat
		// diedit maupun disubmit ulang oleh guru.
		if activity.Status != DailyActivityStatusDraft ||
			activity.IsLocked {
			return ErrActivityLocked
		}

		now := time.Now()

		activity.Description = description
		activity.UpdatedBy = &userID
		activity.UpdatedAt = &now

		if action == "submit" {
			activity.Status = DailyActivityStatusSubmitted
			activity.IsLocked = true
		}

		if err := activityRepo.Update(ctx, activity); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrActivityLocked
			}

			return err
		}

		result = activity
		return nil
	})

	if err != nil {
		return nil, err
	}

	return result, nil
}

func (s *DailyActivityService) FindAllPaginated(
	search string,
	page int,
	perPage int,
) ([]*entity.DailyActivity, int64, error) {
	if page < 1 {
		page = 1
	}

	if perPage < 1 {
		perPage = 10
	}

	if perPage > 100 {
		perPage = 100
	}

	offset := (page - 1) * perPage

	return s.activityRepo.FindAllPaginated(
		context.Background(),
		strings.TrimSpace(search),
		perPage,
		offset,
	)
}
func (s *DailyActivityService) FindAllForExport(
	ctx context.Context,
	requesterID int64,
	selectedUserID int64,
	status *int16,
	dateStart *time.Time,
	dateEnd *time.Time,
) ([]*entity.DailyActivity, error) {
	if requesterID <= 0 {
		return nil, ErrDailyActivityUserNotFound
	}

	// Validasi user yang sedang login.
	requester, err := s.userRepo.FindByIDWithRole(requesterID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDailyActivityUserNotFound
		}
		return nil, err
	}

	if requester == nil || requester.Role == nil {
		return nil, ErrDailyActivityUserNotFound
	}

	isAdmin := strings.EqualFold(
		strings.TrimSpace(*requester.Role),
		"Admin",
	)

	// Default: user hanya dapat melihat data sendiri.
	targetUserID := requesterID

	if isAdmin {
		if selectedUserID > 0 {
			target, err := s.userRepo.FindByIDWithRole(selectedUserID)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, ErrDailyActivityUserNotFound
				}
				return nil, err
			}

			if target == nil || target.Role == nil {
				return nil, ErrDailyActivityUserNotFound
			}

			targetRole := strings.TrimSpace(*target.Role)

			if !strings.EqualFold(targetRole, "Guru") &&
				!strings.EqualFold(targetRole, "Karyawan") {
				return nil, ErrDailyActivityUserNotFound
			}

			targetUserID = selectedUserID
		}
	} else {
		// Non-admin hanya boleh mengekspor data miliknya sendiri.
		requesterRole := strings.TrimSpace(*requester.Role)

		if !strings.EqualFold(requesterRole, "Guru") &&
			!strings.EqualFold(requesterRole, "Karyawan") {
			return nil, ErrDailyActivityUserNotFound
		}
	}

	fmt.Printf(
		"[DAILY ACTIVITY EXPORT] requesterID=%d role=%s isAdmin=%v selectedUserID=%d targetUserID=%d\n",
		requesterID,
		*requester.Role,
		isAdmin,
		selectedUserID,
		targetUserID,
	)

	return s.activityRepo.FindAllForExport(
		ctx,
		targetUserID,
		isAdmin,
		selectedUserID,
		status,
		dateStart,
		dateEnd,
	)
}
