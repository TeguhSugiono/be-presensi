package handler

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"be-presensi/internal/modules/auth/middleware"
	"be-presensi/internal/modules/daily_activity/dto"
	"be-presensi/internal/modules/daily_activity/service"
	"be-presensi/internal/response"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
	"github.com/xuri/excelize/v2"
	htmlparser "golang.org/x/net/html"
	"gorm.io/gorm"
)

type DailyActivityHandler struct {
	service *service.DailyActivityService
}

func NewDailyActivityHandler(
	dailyActivityService *service.DailyActivityService,
) *DailyActivityHandler {
	return &DailyActivityHandler{
		service: dailyActivityService,
	}
}

func (h *DailyActivityHandler) Create(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	attendanceID, ok := parseAttendanceID(c)
	if !ok {
		response.Error(c, http.StatusBadRequest, "invalid attendance id")
		return
	}

	var req dto.CreateDailyActivityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid daily activity request")
		return
	}

	activity, err := h.service.Create(
		c.Request.Context(),
		userID,
		attendanceID,
		req,
	)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusCreated,
		"daily activity created successfully",
		dto.ToDailyActivityResponse(activity),
	)
}

func (h *DailyActivityHandler) GetByAttendance(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	attendanceID, ok := parseAttendanceID(c)
	if !ok {
		response.Error(c, http.StatusBadRequest, "invalid attendance id")
		return
	}

	activity, err := h.service.GetByAttendance(
		c.Request.Context(),
		userID,
		attendanceID,
	)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"daily activity retrieved successfully",
		dto.ToDailyActivityResponse(activity),
	)
}

func (h *DailyActivityHandler) GetByDate(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(
			c,
			http.StatusUnauthorized,
			"invalid authenticated user",
		)
		return
	}

	dateStr := strings.TrimSpace(
		c.Query("activity_date"),
	)

	if dateStr == "" {
		response.Error(
			c,
			http.StatusBadRequest,
			"activity_date is required",
		)
		return
	}

	activityDate, err := time.Parse(
		"2006-01-02",
		dateStr,
	)
	if err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid activity_date format, use YYYY-MM-DD",
		)
		return
	}

	activity, err := h.service.GetByDate(
		c.Request.Context(),
		userID,
		activityDate,
	)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"daily activity retrieved successfully",
		dto.ToDailyActivityResponse(activity),
	)
}

func (h *DailyActivityHandler) Update(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	attendanceID, ok := parseAttendanceID(c)
	if !ok {
		response.Error(c, http.StatusBadRequest, "invalid attendance id")
		return
	}

	var req dto.UpdateDailyActivityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid daily activity request")
		return
	}

	activity, err := h.service.Update(
		c.Request.Context(),
		userID,
		attendanceID,
		req,
	)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"daily activity updated successfully",
		dto.ToDailyActivityResponse(activity),
	)
}

func parseAttendanceID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("attendance_id"), 10, 64)
	return id, err == nil && id > 0
}

func (h *DailyActivityHandler) handleError(
	c *gin.Context,
	err error,
) {
	switch {
	case errors.Is(err, service.ErrAttendanceNotFound),
		errors.Is(err, service.ErrActivityNotFound):
		response.Error(c, http.StatusNotFound, err.Error())

	case errors.Is(err, service.ErrActivityAlreadyExists),
		errors.Is(err, service.ErrAttendanceAlreadyChecked),
		errors.Is(err, service.ErrActivityLocked):
		response.Error(c, http.StatusConflict, err.Error())

	case errors.Is(err, service.ErrDescriptionRequired):
		response.Error(c, http.StatusBadRequest, err.Error())

	case errors.Is(err, gorm.ErrRecordNotFound):
		//response.Error(c, http.StatusNotFound, "daily activity not found")

		response.Success(
			c,
			http.StatusOK,
			"daily activity not found",
			[]interface{}{},
		)

	case errors.Is(err, service.ErrCheckInRequired):
		response.Error(
			c,
			http.StatusBadRequest,
			"Silakan lakukan check-in terlebih dahulu sebelum membuat Daily Activity.",
		)

	default:
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to process daily activity",
		)
	}
}
func (h *DailyActivityHandler) Upsert(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(
			c,
			http.StatusUnauthorized,
			"invalid authenticated user",
		)
		return
	}

	var req dto.UpsertDailyActivityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			"invalid request body",
		)
		return
	}

	activity, err := h.service.Upsert(
		c.Request.Context(),
		userID,
		req,
	)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"daily activity saved successfully",
		dto.ToDailyActivityResponse(activity),
	)
}

func (h *DailyActivityHandler) FindAllPaginated(c *gin.Context) {
	search := strings.TrimSpace(c.Query("search"))

	page := 1
	perPage := 10

	if value := c.Query("page"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			response.Error(
				c,
				http.StatusBadRequest,
				"page must be a positive integer",
			)
			return
		}
		page = parsed
	}

	if value := c.Query("per_page"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			response.Error(
				c,
				http.StatusBadRequest,
				"per_page must be a positive integer",
			)
			return
		}
		perPage = parsed
	}

	if perPage > 100 {
		perPage = 100
	}

	activities, total, err := h.service.FindAllPaginated(
		search,
		page,
		perPage,
	)
	if err != nil {
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to get daily activities",
		)
		return
	}

	// Convert Entity to DTO
	data := make([]*dto.DailyActivityResponse, 0, len(activities))

	for i := range activities {
		data = append(
			data,
			dto.ToDailyActivityResponse(activities[i]),
		)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "daily activities retrieved successfully",
		"data":    data,
		"meta": gin.H{
			"total":    total,
			"page":     page,
			"per_page": perPage,
		},
	})
}

func parseExportStatus(c *gin.Context) (*int16, bool) {
	value := strings.TrimSpace(c.Query("status"))

	// Status kosong berarti semua status.
	if value == "" {
		return nil, true
	}

	parsed, err := strconv.ParseInt(value, 10, 16)
	if err != nil || parsed < 1 || parsed > 4 {
		response.Error(
			c,
			http.StatusBadRequest,
			"status must be between 1 and 4",
		)
		return nil, false
	}

	status := int16(parsed)
	return &status, true
}

func parseExportDate(c *gin.Context, paramName string) (*time.Time, bool) {
	value := strings.TrimSpace(c.Query(paramName))

	if value == "" {
		return nil, true
	}

	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		response.Error(
			c,
			http.StatusBadRequest,
			paramName+" must use YYYY-MM-DD format",
		)
		return nil, false
	}

	return &parsed, true
}

func parseExportUserScope(c *gin.Context) (int64, int64, bool) {
	requesterID, ok := middleware.GetUserID(c)
	if !ok || requesterID <= 0 {
		response.Error(
			c,
			http.StatusUnauthorized,
			"invalid authenticated user",
		)
		return 0, 0, false
	}

	var selectedUserID int64

	userIDParam := strings.TrimSpace(c.Query("user_id"))
	if userIDParam != "" {
		parsedUserID, err := strconv.ParseInt(userIDParam, 10, 64)
		if err != nil || parsedUserID <= 0 {
			response.Error(
				c,
				http.StatusBadRequest,
				"invalid user_id",
			)
			return 0, 0, false
		}

		selectedUserID = parsedUserID
	}

	return requesterID, selectedUserID, true
}

func stripHTMLContent(input string) string {
	doc, err := htmlparser.Parse(strings.NewReader(input))
	if err != nil {
		return strings.TrimSpace(input)
	}

	var builder strings.Builder

	var walk func(*htmlparser.Node)
	walk = func(node *htmlparser.Node) {
		if node.Type == htmlparser.TextNode {
			builder.WriteString(node.Data)
			return
		}

		if node.Type != htmlparser.ElementNode &&
			node.Type != htmlparser.DocumentNode {
			return
		}

		tag := strings.ToLower(node.Data)

		if tag == "script" || tag == "style" {
			return
		}

		if tag == "br" {
			builder.WriteString("\n")
			return
		}

		isBlock := map[string]bool{
			"p":          true,
			"div":        true,
			"li":         true,
			"ul":         true,
			"ol":         true,
			"blockquote": true,
			"h1":         true,
			"h2":         true,
			"h3":         true,
			"h4":         true,
			"h5":         true,
			"h6":         true,
		}[tag]

		if isBlock && builder.Len() > 0 {
			builder.WriteString("\n")
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}

		if isBlock {
			builder.WriteString("\n")
		}
	}

	walk(doc)

	lines := strings.Split(builder.String(), "\n")
	var result []string

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			result = append(result, line)
		}
	}

	return strings.Join(result, "\n")
}

// ExportExcel godoc
// GET /api/daily-activities/export/excel
func (h *DailyActivityHandler) ExportExcel(c *gin.Context) {
	requesterID, selectedUserID, ok := parseExportUserScope(c)
	if !ok {
		return
	}

	status, ok := parseExportStatus(c)
	if !ok {
		return
	}

	dateStart, ok := parseExportDate(c, "date_start")
	if !ok {
		return
	}

	dateEnd, ok := parseExportDate(c, "date_end")
	if !ok {
		return
	}

	if dateStart != nil && dateEnd != nil && dateStart.After(*dateEnd) {
		response.Error(c, http.StatusBadRequest, "date_start cannot be after date_end")
		return
	}

	activities, err := h.service.FindAllForExport(
		c.Request.Context(),
		requesterID,
		selectedUserID,
		status,
		dateStart,
		dateEnd,
	)
	if err != nil {
		if errors.Is(err, service.ErrDailyActivityUserNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}

		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve daily activity export data",
		)
		return
	}

	// LANJUTKAN DENGAN KODE LAMA MULAI DARI:
	// file := excelize.NewFile()

	file := excelize.NewFile()
	defer func() {
		_ = file.Close()
	}()

	sheetName := "Laporan Aktivitas Harian"

	defaultSheet := file.GetSheetName(0)
	if err := file.SetSheetName(defaultSheet, sheetName); err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to create Excel sheet")
		return
	}

	headers := []interface{}{
		"No",
		"Tanggal",
		"Nama Pegawai",
		"Deskripsi Aktivitas",
		"Status",
	}

	for col, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(col+1, 1)
		if err := file.SetCellValue(sheetName, cell, header); err != nil {
			response.Error(c, http.StatusInternalServerError, "failed to write Excel header")
			return
		}
	}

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
	})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to create Excel header style")
		return
	}

	if err := file.SetCellStyle(
		sheetName,
		"A1",
		"E1",
		headerStyle,
	); err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to apply Excel header style")
		return
	}

	bodyStyle, err := file.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{
			Vertical: "top",
			WrapText: true,
		},
		Border: []excelize.Border{
			{Type: "bottom", Color: "D9E1F2", Style: 1},
		},
	})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to create Excel body style")
		return
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	// statusNames := map[int16]string{
	// 	1: "Draft",
	// 	2: "Submitted",
	// 	3: "Approved",
	// 	4: "Revision",
	// }

	statusNames := map[int16]string{
		1: "Draf",
		2: "Diajukan",
		3: "Disetujui",
		4: "Perlu Perbaikan",
	}

	for i, activity := range activities {
		row := i + 2

		values := []interface{}{
			i + 1,
			activity.ActivityDate.In(loc).Format("02-01-2006"),
			activity.UserName,
			stripHTMLContent(activity.Description),
			statusNames[activity.Status],
		}

		for col, value := range values {
			cell, _ := excelize.CoordinatesToCellName(col+1, row)

			if err := file.SetCellValue(sheetName, cell, value); err != nil {
				response.Error(c, http.StatusInternalServerError, "failed to write Excel data")
				return
			}
		}
	}

	if len(activities) > 0 {
		if err := file.SetCellStyle(
			sheetName,
			"A2",
			"E"+strconv.Itoa(len(activities)+1),
			bodyStyle,
		); err != nil {
			response.Error(c, http.StatusInternalServerError, "failed to apply Excel body style")
			return
		}
	}

	columnWidths := map[string]float64{
		"A": 8,
		"B": 16,
		"C": 28,
		"D": 60,
		"E": 18,
	}

	for column, width := range columnWidths {
		if err := file.SetColWidth(sheetName, column, column, width); err != nil {
			response.Error(c, http.StatusInternalServerError, "failed to set Excel column width")
			return
		}
	}

	_ = file.SetRowHeight(sheetName, 1, 25)
	_ = file.SetPanes(sheetName, &excelize.Panes{
		Freeze:      true,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})

	buffer, err := file.WriteToBuffer()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to generate Excel file")
		return
	}

	filename := "laporan_aktivitas_harian"
	if status != nil {
		filename += "_status_" + strconv.Itoa(int(*status))
	}
	filename += ".xlsx"

	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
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
// GET /api/daily-activities/export/pdf
func (h *DailyActivityHandler) ExportPDF(c *gin.Context) {
	requesterID, selectedUserID, ok := parseExportUserScope(c)
	if !ok {
		return
	}

	status, ok := parseExportStatus(c)
	if !ok {
		return
	}

	dateStart, ok := parseExportDate(c, "date_start")
	if !ok {
		return
	}

	dateEnd, ok := parseExportDate(c, "date_end")
	if !ok {
		return
	}

	if dateStart != nil && dateEnd != nil && dateStart.After(*dateEnd) {
		response.Error(c, http.StatusBadRequest, "date_start cannot be after date_end")
		return
	}

	activities, err := h.service.FindAllForExport(
		c.Request.Context(),
		requesterID,
		selectedUserID,
		status,
		dateStart,
		dateEnd,
	)
	if err != nil {
		if errors.Is(err, service.ErrDailyActivityUserNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}

		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to retrieve daily activity export data",
		)
		return
	}

	// LANJUTKAN DENGAN KODE LAMA MULAI DARI:
	// loc, err := time.LoadLocation("Asia/Jakarta")

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}

	// statusNames := map[int16]string{
	// 	1: "Draft",
	// 	2: "Submitted",
	// 	3: "Approved",
	// 	4: "Revision",
	// }

	statusNames := map[int16]string{
		1: "Draf",
		2: "Diajukan",
		3: "Disetujui",
		4: "Perlu Perbaikan",
	}

	pdf := gofpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(5, 10, 5)
	pdf.SetAutoPageBreak(false, 10)

	const (
		rowHeight = 5.0
		padding   = 1.5
	)

	colWidths := []float64{12, 25, 45, 175, 30}
	headers := []string{
		"No",
		"Tanggal",
		"Nama Pegawai",
		"Deskripsi Aktivitas",
		"Status",
	}

	drawHeader := func() {
		pdf.SetFont("Arial", "B", 8)
		pdf.SetFillColor(41, 98, 163)
		pdf.SetTextColor(255, 255, 255)

		for i, header := range headers {
			pdf.CellFormat(
				colWidths[i],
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
	}

	pdf.AddPage()
	pdf.SetFont("Arial", "B", 14)
	pdf.CellFormat(0, 8, "LAPORAN AKTIVITAS HARIAN", "", 1, "C", false, 0, "")
	pdf.Ln(3)

	pdf.SetFont("Arial", "", 8)
	if status != nil {
		pdf.CellFormat(
			0,
			5,
			"Status: "+statusNames[*status],
			"",
			1,
			"L",
			false,
			0,
			"",
		)
	} else {
		pdf.CellFormat(0, 5, "Status: Semua Status", "", 1, "L", false, 0, "")
	}
	pdf.Ln(2)

	drawHeader()

	for i, activity := range activities {
		date := activity.ActivityDate.In(loc).Format("02-01-2006")
		//description := activity.Description
		description := stripHTMLContent(activity.Description)
		employeeName := activity.UserName
		statusName := statusNames[activity.Status]

		// Hitung tinggi baris berdasarkan panjang deskripsi.
		descriptionLines := pdf.SplitText(description, colWidths[3]-2*padding)
		nameLines := pdf.SplitText(employeeName, colWidths[2]-2*padding)

		maxLines := len(descriptionLines)
		if len(nameLines) > maxLines {
			maxLines = len(nameLines)
		}
		if maxLines < 1 {
			maxLines = 1
		}

		height := float64(maxLines)*rowHeight + 2*padding

		// Pindah halaman jika baris tidak cukup.
		if pdf.GetY()+height > 195 {
			pdf.AddPage()
			drawHeader()
		}

		x := pdf.GetX()
		y := pdf.GetY()

		values := []string{
			strconv.Itoa(i + 1),
			date,
			employeeName,
			description,
			statusName,
		}

		pdf.SetFont("Arial", "", 8)

		for col, value := range values {
			width := colWidths[col]

			pdf.Rect(x, y, width, height, "D")

			if col == 3 {
				pdf.SetXY(x+padding, y+padding)
				pdf.MultiCell(width-2*padding, rowHeight, value, "", "L", false)
			} else {
				pdf.SetXY(x, y+(height-rowHeight)/2)
				align := "C"
				pdf.CellFormat(width, rowHeight, value, "", 0, align, false, 0, "")
			}

			x += width
		}

		pdf.SetXY(5, y+height)
	}

	var buffer bytes.Buffer
	if err := pdf.Output(&buffer); err != nil {
		c.Error(err)
		response.Error(c, http.StatusInternalServerError, "failed to generate PDF")
		return
	}

	filename := "laporan_aktivitas_harian"
	if status != nil {
		filename += "_status_" + strconv.Itoa(int(*status))
	}
	filename += ".pdf"

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	c.Header("Content-Type", "application/pdf")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/pdf", buffer.Bytes())
}
