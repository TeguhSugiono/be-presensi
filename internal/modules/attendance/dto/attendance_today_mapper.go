package dto

import (
	"strconv"
	"time"

	attendanceEntity "be-presensi/internal/modules/attendance/entity"
)

func ToAttendanceTodayResponse(
	attendance *attendanceEntity.Attendance,
	appBaseURL string,
) *AttendanceTodayResponse {
	if attendance == nil {
		return nil
	}

	attendanceID := attendance.ID
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	date := attendance.AttendanceDate.In(loc)
	attendanceDate := date.Format("2006-01-02")

	response := &AttendanceTodayResponse{
		ID:             &attendanceID,
		AttendanceDate: &attendanceDate,
		DayName:        indonesianDayName(date),
		KeteranganIn:   attendance.KeteranganIn,
		KeteranganOut:  attendance.KeteranganOut,
	}

	if attendance.CheckInTime != nil {
		checkInTime := attendance.CheckInTime.In(loc).Format("2006-01-02 15:04:05")
		response.CheckInTime = &checkInTime
	} else if date.Weekday() == time.Sunday {
		checkInTime := "Libur"
		response.CheckInTime = &checkInTime
	}

	if attendance.CheckInPhoto != nil && *attendance.CheckInPhoto != "" {
		photoURLIn := appBaseURL +
			"/api/attendances/" +
			strconv.FormatInt(attendance.ID, 10) +
			"/check-in-photo"

		response.PhotoURLIn = &photoURLIn
	}

	response.LatitudeIn = attendance.CheckInLat
	response.LongitudeIn = attendance.CheckInLng
	response.IsOutOfAreaIn = &attendance.IsOutOfAreaIn

	if attendance.CheckOutTime != nil {
		checkOutTime := attendance.CheckOutTime.In(loc).Format("2006-01-02 15:04:05")
		response.CheckOutTime = &checkOutTime

		if attendance.CheckOutPhoto != nil && *attendance.CheckOutPhoto != "" {
			photoURLOut := appBaseURL +
				"/api/attendances/" +
				strconv.FormatInt(attendance.ID, 10) +
				"/check-out-photo"

			response.PhotoURLOut = &photoURLOut
		}

		response.LatitudeOut = attendance.CheckOutLat
		response.LongitudeOut = attendance.CheckOutLng
	} else if date.Weekday() == time.Sunday {
		checkOutTime := "Libur"
		response.CheckOutTime = &checkOutTime
	}

	return response
}
