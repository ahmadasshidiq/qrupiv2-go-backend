package export

import (
	"bytes"
	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/models"
	bullyingreports "clasenna-go-backend/src/bullying-reports"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
)

var (
	typeLabels     = map[string]string{"verbal": "Verbal", "physical": "Fisik", "cyber": "Siber"}
	reporterLabels = map[string]string{"victim": "Korban", "witness": "Saksi", "guardian": "Wali/Guru"}
	riskLabels     = map[string]string{"low": "Ringan", "medium": "Sedang", "high": "Berat"}
	monthNames     = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
)

func idDate(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return fmt.Sprintf("%d %s %d", t.Day(), monthNames[t.Month()-1], t.Year())
}

func idDateTime(t time.Time) string {
	local := t.In(time.Local)
	return fmt.Sprintf("%s, pukul %s", idDate(local), local.Format("15.04"))
}

// progressLabel names the stage in progress; the stored status is the last completed one.
func progressLabel(status models.BullyingReportStatus) string {
	if status == models.BullyingReportStatusClosed {
		return "Kasus selesai"
	}
	for i, stage := range models.BullyingReportStages {
		if stage == status && i+1 < len(models.BullyingReportStages) {
			return "Sedang berjalan: " + bullyingreports.StatusLabels[models.BullyingReportStages[i+1]]
		}
	}
	return bullyingreports.StatusLabels[status]
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}

var (
	errBullyingForbidden = errors.New("hanya petugas Safe School yang dapat mengunduh laporan")
	errBullyingNotFound  = errors.New("laporan tidak ditemukan")
)

// generateBullyingReportPDF renders a one-report case summary for Safe School staff.
// Photos are listed by count, not embedded, so evidence stays inside the app.
func (s *ExportService) generateBullyingReportPDF(ctx *gin.Context, id string) ([]byte, string, error) {
	role := helpers.AuthRoleName(ctx, s.DB)
	if !helpers.IsSafeSchoolStaff(role) {
		return nil, "", errBullyingForbidden
	}
	query := s.DB.Where("id = ?", id)
	if !helpers.IsRole(role, "super_admin") {
		query = query.Where("institution_id = ?", ctx.GetString("institution_id"))
	}
	var report models.BullyingReport
	if err := query.First(&report).Error; err != nil {
		return nil, "", errBullyingNotFound
	}
	var printedBy string
	s.DB.Table("users").Select("name").Where("id = ?", ctx.GetString("user_id")).Scan(&printedBy)
	var institution models.Institution
	_ = s.DB.Select("name").First(&institution, "id = ?", report.InstitutionID).Error

	var types []string
	_ = json.Unmarshal(report.Types, &types)
	typeNames := make([]string, 0, len(types))
	for _, t := range types {
		typeNames = append(typeNames, typeLabels[t])
	}
	var evidence []string
	_ = json.Unmarshal(report.EvidenceURLs, &evidence)
	var timeline []bullyingreports.TimelineEntry
	_ = json.Unmarshal(report.Timeline, &timeline)
	reporter := reporterLabels[report.ReporterRole] + ", " + orDash(report.ReporterName)
	if report.IsAnonymous {
		reporter = reporterLabels[report.ReporterRole] + ", Anonim"
	}
	invitation := "-"
	if report.InvitationAt != nil {
		invitation = idDateTime(*report.InvitationAt)
	}

	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetTitle("Ringkasan Laporan "+report.Code, false)
	pdf.SetMargins(18, 18, 18)
	pdf.SetAutoPageBreak(true, 20)
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-14)
		pdf.SetFont("Arial", "I", 8)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, 5, tr(fmt.Sprintf("RAHASIA - hanya untuk petugas Safe School. Dicetak %s oleh %s. Hal. %d", idDate(time.Now()), printedBy, pdf.PageNo())), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()
	width, _ := pdf.GetPageSize()
	content := width - 36

	pdf.SetFont("Arial", "B", 15)
	pdf.SetTextColor(28, 69, 158)
	pdf.CellFormat(0, 8, tr("Ringkasan Laporan Perundungan"), "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(90, 90, 90)
	pdf.CellFormat(0, 5, tr(orDash(institution.Name)+" - Qrupi Safe School"), "", 1, "L", false, 0, "")
	pdf.Ln(4)

	pdf.SetFillColor(238, 242, 250)
	pdf.SetTextColor(30, 30, 30)
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(content/2, 10, tr(" "+report.Code), "", 0, "L", true, 0, "")
	pdf.SetFont("Arial", "", 10)
	pdf.CellFormat(content/2, 10, tr(progressLabel(report.Status)+" "), "", 1, "R", true, 0, "")
	pdf.Ln(4)

	section := func(title string) {
		pdf.Ln(2)
		pdf.SetFont("Arial", "B", 11)
		pdf.SetTextColor(28, 69, 158)
		pdf.CellFormat(0, 7, tr(title), "B", 1, "L", false, 0, "")
		pdf.SetTextColor(30, 30, 30)
		pdf.Ln(2)
	}
	row := func(label, value string) {
		pdf.SetFont("Arial", "", 10)
		pdf.SetTextColor(100, 100, 100)
		pdf.CellFormat(45, 6, tr(label), "", 0, "L", false, 0, "")
		pdf.SetTextColor(30, 30, 30)
		pdf.MultiCell(content-45, 6, tr(value), "", "L", false)
	}

	section("Informasi kasus")
	row("Dilaporkan", idDate(report.CreatedAt))
	row("Pelapor", reporter)
	row("Korban", orDash(report.VictimName))
	row("Terlapor", orDash(report.PerpetratorName))
	row("Jenis", orDash(strings.Join(typeNames, ", ")))
	row("Tanggal kejadian", idDate(report.IncidentDate))
	row("Lokasi", orDash(report.Location))
	row("Tingkat risiko", orDash(riskLabels[report.RiskLevel]))
	row("Petugas", orDash(report.AssigneeName))
	row("Undangan korban/saksi", invitation)
	attachments := &attachmentIndex{}
	evidenceCodes := attachments.add("Bukti dari pelapor", evidence)
	evidenceText := "-"
	if len(evidenceCodes) > 0 {
		evidenceText = fmt.Sprintf("%d file, lihat %s", len(evidenceCodes), strings.Join(evidenceCodes, ", "))
	}
	row("Bukti pelapor", evidenceText)

	section("Kronologi")
	pdf.SetFont("Arial", "", 10)
	pdf.MultiCell(content, 5.5, tr(report.Description), "", "L", false)

	section("Riwayat penanganan")
	for _, entry := range timeline {
		at, _ := time.Parse(time.RFC3339, entry.At)
		pdf.SetFont("Arial", "B", 10)
		title := bullyingreports.StatusLabels[models.BullyingReportStatus(entry.Status)]
		switch entry.Action {
		case "invitation":
			title += " - pemanggilan korban/saksi"
		case "assessment":
			title += " - penilaian risiko"
		}
		pdf.CellFormat(content*0.6, 6, tr(title), "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 9)
		pdf.SetTextColor(100, 100, 100)
		meta := idDate(at)
		if entry.ActorName != "" {
			meta += " - " + entry.ActorName
		}
		pdf.CellFormat(content*0.4, 6, tr(meta), "", 1, "R", false, 0, "")
		pdf.SetTextColor(30, 30, 30)
		if entry.Note != "" {
			pdf.SetFont("Arial", "", 10)
			pdf.MultiCell(content, 5.5, tr(entry.Note), "", "L", false)
		}
		if entry.InvitationAt != "" {
			if invitedAt, err := time.Parse(time.RFC3339, entry.InvitationAt); err == nil {
				pdf.SetFont("Arial", "", 10)
				pdf.CellFormat(0, 5.5, tr("Jadwal: "+idDateTime(invitedAt)), "", 1, "L", false, 0, "")
			}
		}
		if codes := attachments.add(title, entry.Attachments); len(codes) > 0 {
			pdf.SetFont("Arial", "I", 9)
			pdf.CellFormat(0, 5, tr("Lampiran: "+strings.Join(codes, ", ")), "", 1, "L", false, 0, "")
		}
		pdf.Ln(2)
	}

	renderAttachments(pdf, tr, content, attachments.items)

	var buffer bytes.Buffer
	if err := pdf.Output(&buffer); err != nil {
		return nil, "", err
	}
	return buffer.Bytes(), "laporan-" + report.Code + ".pdf", nil
}
