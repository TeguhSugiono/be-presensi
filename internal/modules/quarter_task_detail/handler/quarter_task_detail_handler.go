package handler

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	htmlparser "golang.org/x/net/html"

	"be-presensi/internal/modules/auth/middleware"
	detailService "be-presensi/internal/modules/quarter_task_detail/service"
	"be-presensi/internal/response"

	quarterTaskDTO "be-presensi/internal/modules/quarter_task/dto"
	detailDTO "be-presensi/internal/modules/quarter_task_detail/dto"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

type QuarterTaskDetailHandler struct {
	service *detailService.QuarterTaskDetailService
}

func NewQuarterTaskDetailHandler(
	quarterTaskDetailService *detailService.QuarterTaskDetailService,
) *QuarterTaskDetailHandler {
	return &QuarterTaskDetailHandler{
		service: quarterTaskDetailService,
	}
}

func (h *QuarterTaskDetailHandler) FindAllTasks(c *gin.Context) {
	tasks, err := h.service.FindAllTasks(c.Request.Context())
	if err != nil {
		h.handleError(c, err)
		return
	}

	data := make([]interface{}, 0, len(tasks))
	for _, task := range tasks {
		data = append(data, quarterTaskDTO.ToQuarterTaskResponse(task))
	}

	response.Success(
		c,
		http.StatusOK,
		"quarter tasks retrieved successfully",
		data,
	)
}

func (h *QuarterTaskDetailHandler) Upsert(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	quarterTaskID, ok := parseQuarterTaskID(c)
	if !ok {
		response.Error(c, http.StatusBadRequest, "invalid quarter task id")
		return
	}

	var req detailDTO.UpsertQuarterTaskDetailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid quarter task detail request")
		return
	}

	detail, err := h.service.Upsert(
		c.Request.Context(),
		userID,
		quarterTaskID,
		&req,
	)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"quarter task detail saved successfully",
		detailDTO.ToQuarterTaskDetailResponse(detail),
	)
}

func (h *QuarterTaskDetailHandler) GetByTask(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok || userID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	quarterTaskID, ok := parseQuarterTaskID(c)
	if !ok {
		response.Error(c, http.StatusBadRequest, "invalid quarter task id")
		return
	}

	detail, err := h.service.GetByTask(
		c.Request.Context(),
		userID,
		quarterTaskID,
	)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response.Success(
		c,
		http.StatusOK,
		"quarter task detail retrieved successfully",
		detailDTO.ToQuarterTaskDetailResponse(detail),
	)
}

func parseQuarterTaskID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	return id, err == nil && id > 0
}

func parseSubmissionExportFilters(
	c *gin.Context,
) (string, *int, *int, int64, bool) {
	search := strings.TrimSpace(c.Query("search"))

	var year *int

	if value := strings.TrimSpace(c.Query("tahun")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 2000 {
			response.Error(
				c,
				http.StatusBadRequest,
				"tahun must be a valid year",
			)
			return "", nil, nil, 0, false
		}
		year = &parsed
	}

	var quarterID *int

	if value := strings.TrimSpace(c.Query("quarter_id")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			response.Error(
				c,
				http.StatusBadRequest,
				"quarter_id must be a positive integer",
			)
			return "", nil, nil, 0, false
		}
		quarterID = &parsed
	}

	var selectedUserID int64

	if value := strings.TrimSpace(c.Query("user_id")); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil || parsed < 1 {
			response.Error(
				c,
				http.StatusBadRequest,
				"user_id must be a positive integer",
			)
			return "", nil, nil, 0, false
		}
		selectedUserID = parsed
	}

	return search, year, quarterID, selectedUserID, true
}

func quarterTaskStatusLabel(status *int16) string {
	if status == nil {
		return "-"
	}

	switch *status {
	case 1:
		return "Draf"
	case 2:
		return "Diajukan"
	case 3:
		return "Disetujui"
	case 4:
		return "Perlu Perbaikan"
	default:
		return "Tidak Diketahui"
	}
}

func quarterTaskString(value *string) string {
	if value == nil {
		return "-"
	}
	return *value
}

// stripQuarterTaskHTML membersihkan HTML dari teks pencapaian,
// mengubah elemen blok dan <br> menjadi baris baru, serta decode HTML entities.
func stripQuarterTaskHTML(input string) string {
	if strings.TrimSpace(input) == "" {
		return ""
	}

	root, err := htmlparser.Parse(strings.NewReader(input))
	if err != nil {
		return strings.TrimSpace(input)
	}

	var builder strings.Builder
	var walk func(*htmlparser.Node)
	walk = func(node *htmlparser.Node) {
		if node.Type == htmlparser.ElementNode {
			switch strings.ToLower(node.Data) {
			case "script", "style":
				return
			case "br":
				builder.WriteByte('\n')
				return
			case "p", "div", "li", "ul", "ol", "h1", "h2", "h3",
				"h4", "h5", "h6", "blockquote", "tr":
				builder.WriteByte('\n')
			}
		}

		if node.Type == htmlparser.TextNode {
			builder.WriteString(node.Data)
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}

		if node.Type == htmlparser.ElementNode {
			switch strings.ToLower(node.Data) {
			case "p", "div", "li", "ul", "ol", "h1", "h2", "h3",
				"h4", "h5", "h6", "blockquote", "tr":
				builder.WriteByte('\n')
			}
		}
	}

	walk(root)

	lines := strings.Split(builder.String(), "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	return strings.Join(cleaned, "\n")
}

func quarterTaskYear(value *int) string {
	if value == nil {
		return "-"
	}
	return strconv.Itoa(*value)
}

func quarterTaskSubmittedAt(value *time.Time) string {
	if value == nil {
		return "-"
	}
	return value.Format("02-01-2006 15:04:05")
}

func (h *QuarterTaskDetailHandler) ExportPDF(c *gin.Context) {
	requesterID, ok := middleware.GetUserID(c)
	if !ok || requesterID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	search, year, quarterID, selectedUserID, ok :=
		parseSubmissionExportFilters(c)
	if !ok {
		return
	}

	details, err := h.service.FindAllSubmissionsForExport(
		c.Request.Context(),
		requesterID,
		selectedUserID,
		search,
		year,
		quarterID,
	)
	if err != nil {
		c.Error(err)

		if errors.Is(err, detailService.ErrQuarterTaskSubmissionUserNotFound) {
			response.Error(
				c,
				http.StatusNotFound,
				"quarter task submission user not found",
			)
			return
		}

		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to export quarter task submissions",
		)
		return
	}

	pdf := gofpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(10, 10, 10)
	pdf.SetAutoPageBreak(true, 10)
	pdf.AddPage()

	pdf.SetFont("Arial", "B", 14)
	pdf.CellFormat(
		0, 10,
		"LAPORAN TARGET TRIWULAN",
		"",
		1,
		"C",
		false,
		0,
		"",
	)
	pdf.Ln(3)

	headers := []string{
		"No",
		"Tahun",
		"Triwulan",
		"Nama Target",
		"Nama Pegawai",
		"Pencapaian",
		"Status",
		"Tanggal Submit",
	}

	widths := []float64{10, 18, 20, 45, 38, 85, 25, 36}

	pdf.SetFillColor(230, 230, 230)
	pdf.SetTextColor(0, 0, 0)
	pdf.SetFont("Arial", "B", 8)

	for i, header := range headers {
		pdf.CellFormat(
			widths[i],
			9,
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
	pdf.SetFont("Arial", "", 8)

	for i, detail := range details {
		values := []string{
			strconv.Itoa(i + 1),
			quarterTaskYear(detail.Year),
			quarterTaskString(detail.Quarter),
			quarterTaskString(detail.Title),
			quarterTaskString(detail.UserName),
			stripQuarterTaskHTML(quarterTaskString(detail.AchievementText)),
			quarterTaskStatusLabel(detail.Status),
			quarterTaskSubmittedAt(detail.SubmittedAt),
		}

		lineCount := 1

		for col, value := range values {
			lines := pdf.SplitLines(
				[]byte(value),
				widths[col]-2,
			)
			if len(lines) > lineCount {
				lineCount = len(lines)
			}
		}

		rowHeight := float64(lineCount) * 4.5
		if rowHeight < 8 {
			rowHeight = 8
		}

		if pdf.GetY()+rowHeight > 190 {
			pdf.AddPage()
			pdf.SetFillColor(230, 230, 230)
			pdf.SetTextColor(0, 0, 0)
			pdf.SetFont("Arial", "B", 8)

			for col, header := range headers {
				pdf.CellFormat(
					widths[col],
					9,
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
			pdf.SetFont("Arial", "", 8)
		}

		startX := pdf.GetX()
		startY := pdf.GetY()

		currentX := startX

		for col, value := range values {
			pdf.SetXY(currentX, startY)

			pdf.Rect(
				currentX,
				startY,
				widths[col],
				rowHeight,
				"D",
			)

			pdf.MultiCell(
				widths[col],
				4.5,
				value,
				"",
				"L",
				false,
			)

			currentX += widths[col]
		}

		pdf.SetXY(startX, startY+rowHeight)
	}

	var buffer bytes.Buffer
	if err := pdf.Output(&buffer); err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to generate PDF file")
		return
	}

	filename := fmt.Sprintf(
		"laporan_target_triwulan_%s.pdf",
		time.Now().Format("20060102_150405"),
	)

	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.Data(
		http.StatusOK,
		"application/pdf",
		buffer.Bytes(),
	)
}

func (h *QuarterTaskDetailHandler) ExportExcel(c *gin.Context) {
	requesterID, ok := middleware.GetUserID(c)
	if !ok || requesterID <= 0 {
		response.Error(c, http.StatusUnauthorized, "invalid authenticated user")
		return
	}

	search, year, quarterID, selectedUserID, ok :=
		parseSubmissionExportFilters(c)
	if !ok {
		return
	}

	details, err := h.service.FindAllSubmissionsForExport(
		c.Request.Context(),
		requesterID,
		selectedUserID,
		search,
		year,
		quarterID,
	)
	if err != nil {
		c.Error(err)

		if errors.Is(err, detailService.ErrQuarterTaskSubmissionUserNotFound) {
			response.Error(
				c,
				http.StatusNotFound,
				"quarter task submission user not found",
			)
			return
		}

		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to export quarter task submissions",
		)
		return
	}

	f := excelize.NewFile()
	defer f.Close()

	sheet := "Laporan Target Triwulan"
	index, err := f.NewSheet(sheet)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to create Excel sheet")
		return
	}

	f.DeleteSheet("Sheet1")
	f.SetActiveSheet(index)

	headers := []string{
		"No",
		"Tahun",
		"Triwulan",
		"Nama Target",
		"Nama Pegawai",
		"Pencapaian",
		"Status",
		"Tanggal Submit",
	}

	for col, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(col+1, 1)
		f.SetCellValue(sheet, cell, header)
	}

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{
			Bold: true,
		},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
		},
		Border: []excelize.Border{
			{Type: "bottom", Color: "000000", Style: 1},
		},
	})
	if err == nil {
		f.SetCellStyle(sheet, "A1", "H1", headerStyle)
	}

	for i, detail := range details {
		row := i + 2

		values := []interface{}{
			i + 1,
			quarterTaskYear(detail.Year),
			quarterTaskString(detail.Quarter),
			quarterTaskString(detail.Title),
			quarterTaskString(detail.UserName),
			stripQuarterTaskHTML(quarterTaskString(detail.AchievementText)),
			quarterTaskStatusLabel(detail.Status),
			quarterTaskSubmittedAt(detail.SubmittedAt),
		}

		for col, value := range values {
			cell, _ := excelize.CoordinatesToCellName(col+1, row)
			f.SetCellValue(sheet, cell, value)
		}
	}

	widths := map[string]float64{
		"A": 8,
		"B": 12,
		"C": 14,
		"D": 30,
		"E": 25,
		"F": 60,
		"G": 16,
		"H": 22,
	}

	for col, width := range widths {
		f.SetColWidth(sheet, col, col, width)
	}

	f.SetRowHeight(sheet, 1, 24)

	var buffer bytes.Buffer
	if err := f.Write(&buffer); err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to generate Excel file")
		return
	}

	filename := fmt.Sprintf(
		"laporan_target_triwulan_%s.xlsx",
		time.Now().Format("20060102_150405"),
	)

	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.Data(
		http.StatusOK,
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		buffer.Bytes(),
	)
}

func (h *QuarterTaskDetailHandler) handleError(
	c *gin.Context,
	err error,
) {
	switch {
	case errors.Is(err, detailService.ErrQuarterTaskNotFound),
		errors.Is(err, detailService.ErrQuarterTaskDetailNotFound),
		errors.Is(err, gorm.ErrRecordNotFound):
		response.Error(c, http.StatusNotFound, err.Error())

	case errors.Is(err, detailService.ErrQuarterTaskDetailLocked):
		response.Error(c, http.StatusConflict, err.Error())

	case errors.Is(err, detailService.ErrAchievementRequired),
		errors.Is(err, detailService.ErrInvalidQuarterTaskAction):
		response.Error(c, http.StatusBadRequest, err.Error())

	default:
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to process quarter task detail",
		)
	}
}

func (h *QuarterTaskDetailHandler) FindAllSubmissionsPaginated(c *gin.Context) {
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

	var year *int

	if value := c.Query("year"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 2000 {
			response.Error(
				c,
				http.StatusBadRequest,
				"year must be a valid year",
			)
			return
		}
		year = &parsed
	}

	var quarterTaskID *int64

	if value := c.Query("quarter_task_id"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil || parsed < 1 {
			response.Error(
				c,
				http.StatusBadRequest,
				"quarter_task_id must be a positive integer",
			)
			return
		}
		quarterTaskID = &parsed
	}

	details, total, err := h.service.FindAllSubmissionsPaginated(
		c.Request.Context(),
		search,
		year,
		quarterTaskID,
		page,
		perPage,
	)

	if err != nil {
		c.Error(err)
		response.Error(
			c,
			http.StatusInternalServerError,
			"failed to get quarter task submissions",
		)
		return
	}

	data := make([]interface{}, 0, len(details))

	for _, detail := range details {
		data = append(
			data,
			detailDTO.ToQuarterTaskDetailResponse(detail),
		)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "quarter task submissions retrieved successfully",
		"data":    data,
		"meta": gin.H{
			"total":    total,
			"page":     page,
			"per_page": perPage,
		},
	})
}
