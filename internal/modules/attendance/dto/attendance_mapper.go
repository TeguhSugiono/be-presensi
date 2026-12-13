package dto

import (
	"strconv"
	"strings"
	"time"

	"be-presensi/internal/modules/attendance/entity"
)

const (
	dateFormat     = "2006-01-02"
	dateTimeFormat = "2006-01-02 15:04:05"
	scheduleFormat = "15:04:05"
)

func ToAttendanceResponse(
	attendance *entity.Attendance,
	appBaseURL string,
) *AttendanceResponse {
	if attendance == nil {
		return nil
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	baseURL := strings.TrimRight(appBaseURL, "/")

	attendanceDate := attendance.AttendanceDate.In(loc)
	dayName := indonesianDayName(attendanceDate)

	var checkInTime *string
	if attendance.CheckInTime != nil {
		value := attendance.CheckInTime.In(loc).Format(dateTimeFormat)
		checkInTime = &value
	} else if attendanceDate.Weekday() == time.Sunday {
		value := "Libur"
		checkInTime = &value
	}

	var checkInPhotoURL *string
	if attendance.CheckInPhoto != nil && *attendance.CheckInPhoto != "" {
		value := baseURL +
			"/api/attendances/" +
			strconv.FormatInt(attendance.ID, 10) +
			"/check-in-photo"
		checkInPhotoURL = &value
	}

	var checkOutPhotoURL *string
	if attendance.CheckOutPhoto != nil && *attendance.CheckOutPhoto != "" {
		value := baseURL +
			"/api/attendances/" +
			strconv.FormatInt(attendance.ID, 10) +
			"/check-out-photo"
		checkOutPhotoURL = &value
	}

	response := &AttendanceResponse{
		ID:             attendance.ID,
		UserID:         attendance.UserID,
		AttendanceDate: attendanceDate.Format(dateFormat),
		DayName:        dayName,
		CheckInTime:    checkInTime,
		CheckInPhoto:   checkInPhotoURL,
		CheckInLat:     attendance.CheckInLat,
		CheckInLng:     attendance.CheckInLng,
		IsOutOfAreaIn:  attendance.IsOutOfAreaIn,
		KeteranganIn:   attendance.KeteranganIn,
		IsLate:         attendance.IsLate,
		CheckOutPhoto:  checkOutPhotoURL,
		CheckOutLat:    attendance.CheckOutLat,
		CheckOutLng:    attendance.CheckOutLng,
		KeteranganOut:  attendance.KeteranganOut,
		IsOutOfArea:    attendance.IsOutOfArea,
		CreatedAt:      attendance.CreatedAt.In(loc).Format(dateTimeFormat),
	}

	if attendance.ScheduledStartTime != nil {
		value := formatScheduleTime(*attendance.ScheduledStartTime)
		response.ScheduledStartTime = &value
	}

	if attendance.ScheduledEndTime != nil {
		value := formatScheduleTime(*attendance.ScheduledEndTime)
		response.ScheduledEndTime = &value
	}

	if attendance.CheckOutTime != nil {
		value := attendance.CheckOutTime.In(loc).Format(dateTimeFormat)
		response.CheckOutTime = &value
	} else if attendanceDate.Weekday() == time.Sunday {
		value := "Libur"
		response.CheckOutTime = &value
	}

	if attendance.UpdatedAt != nil {
		value := attendance.UpdatedAt.In(loc).Format(dateTimeFormat)
		response.UpdatedAt = &value
	}

	return response
}

func formatScheduleTime(value string) string {
	parsed, err := time.Parse("15:04:05", value)
	if err == nil {
		return parsed.Format(scheduleFormat)
	}

	parsed, err = time.Parse("15:04", value)
	if err == nil {
		return parsed.Format(scheduleFormat)
	}

	return value
}

func indonesianDayName(value time.Time) string {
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
