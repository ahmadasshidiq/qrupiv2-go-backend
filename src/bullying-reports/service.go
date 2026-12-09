package bullying_reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/models"
	"clasenna-go-backend/libs/notifications"
	"clasenna-go-backend/libs/stores"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var (
	ErrForbidden = errors.New("Anda tidak memiliki akses ke laporan ini.")
	ErrNotFound  = errors.New("Laporan tidak ditemukan.")
	ErrInvalid   = errors.New("Permintaan tidak valid.")
)

const (
	EventReportCreated notifications.EventType = "bullying_report.created"
	EventReportUpdated notifications.EventType = "bullying_report.updated"
	maxEvidenceFiles                           = 4
	maxImageSize                               = 5 << 20
	maxAttachmentSize                          = 25 << 20
)

var StatusLabels = map[models.BullyingReportStatus]string{
	models.BullyingReportStatusReported:      "Laporan diterima",
	models.BullyingReportStatusVerification:  "Verifikasi",
	models.BullyingReportStatusInvestigation: "Pemeriksaan",
	models.BullyingReportStatusHandling:      "Proses penanganan",
	models.BullyingReportStatusFollowUp:      "Tindak lanjut",
	models.BullyingReportStatusMonitoring:    "Pantau dan arsip",
	models.BullyingReportStatusClosed:        "Selesai",
}

type Service struct {
	DB       *gorm.DB
	Notifier notifications.Publisher
}

func NewService(db *gorm.DB, notifier notifications.Publisher) *Service {
	return &Service{DB: db, Notifier: notifier}
}

type actor struct {
	ID            string
	Name          string
	InstitutionID string
	Role          string
}

func (a actor) isStaff() bool { return helpers.IsSafeSchoolStaff(a.Role) }

func (s *Service) actor(ctx *gin.Context) actor {
	var name string
	s.DB.Table("users").Select("name").Where("id = ?", ctx.GetString("user_id")).Scan(&name)
	return actor{ID: ctx.GetString("user_id"), Name: name, InstitutionID: ctx.GetString("institution_id"), Role: helpers.AuthRoleName(ctx, s.DB)}
}

// scoped returns staff the reports of their institution and other users their own reports.
func (s *Service) scoped(a actor) *gorm.DB {
	query := s.DB.Model(&models.BullyingReport{})
	switch {
	case helpers.IsRole(a.Role, "super_admin"):
		return query
	case a.isStaff():
		return query.Where("institution_id = ?", a.InstitutionID)
	default:
		return query.Where("reporter_id = ?", a.ID)
	}
}

// present hides what a viewer must not see: anonymous reporter identity for staff,
// and internal notes, assignee and evidence for the reporter.
func present(report models.BullyingReport, a actor) map[string]interface{} {
	raw, _ := json.Marshal(report)
	row := map[string]interface{}{}
	_ = json.Unmarshal(raw, &row)
	row["status_label"] = StatusLabels[report.Status]
	isReporter := report.ReporterID.String() == a.ID
	row["is_mine"] = isReporter
	if report.IsAnonymous && !isReporter {
		row["reporter_name"] = "Anonim"
	}
	if !a.isStaff() {
		var timeline []TimelineEntry
		_ = json.Unmarshal(report.Timeline, &timeline)
		for i := range timeline {
			timeline[i].AttachmentCount = len(timeline[i].Attachments)
			timeline[i].Note, timeline[i].ActorName, timeline[i].Attachments = "", "", nil
		}
		row["timeline"] = timeline
		delete(row, "risk_level")
		delete(row, "assignee_id")
		delete(row, "evidence_urls")
	}
	return row
}

func (s *Service) getAll(ctx *gin.Context, dto DefaultFindDTO) (*helpers.PaginatedResult, error) {
	a := s.actor(ctx)
	query := s.scoped(a)
	switch dto.Status {
	case "":
	case "active":
		query = query.Where("status <> ?", models.BullyingReportStatusClosed)
	case "in_progress":
		query = query.Where("status NOT IN ?", []models.BullyingReportStatus{models.BullyingReportStatusReported, models.BullyingReportStatusClosed})
	default:
		query = query.Where("status = ?", dto.Status)
	}
	if keyword := strings.TrimSpace(dto.Search); keyword != "" {
		like := "%" + strings.ToLower(keyword) + "%"
		query = query.Where("lower(code) LIKE ? OR lower(victim_name) LIKE ? OR lower(location) LIKE ?", like, like, like)
	}
	page, limit := max(dto.Page, 1), dto.Limit
	if limit == 0 {
		limit = 20
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}
	var reports []models.BullyingReport
	if err := query.Order("created_at desc").Offset((page - 1) * limit).Limit(limit).Find(&reports).Error; err != nil {
		return nil, err
	}
	rows := make([]map[string]interface{}, 0, len(reports))
	for _, report := range reports {
		rows = append(rows, present(report, a))
	}
	return &helpers.PaginatedResult{Data: rows, Meta: helpers.PaginatedMeta{Total: total, Page: page, Limit: limit}}, nil
}

func (s *Service) find(ctx *gin.Context, id string) (*models.BullyingReport, actor, error) {
	a := s.actor(ctx)
	var report models.BullyingReport
	if err := s.scoped(a).First(&report, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, a, ErrNotFound
		}
		return nil, a, err
	}
	return &report, a, nil
}

func (s *Service) getByID(ctx *gin.Context, id string) (map[string]interface{}, error) {
	report, a, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	return present(*report, a), nil
}

// AttachmentStages are the stages where staff may attach optional evidence (photo, video or document).
var AttachmentStages = map[models.BullyingReportStatus]bool{
	models.BullyingReportStatusInvestigation: true,
	models.BullyingReportStatusHandling:      true,
	models.BullyingReportStatusFollowUp:      true,
}

// NoteRequiredStages must be completed with a written note.
var NoteRequiredStages = AttachmentStages

var documentTypes = map[string]bool{
	"application/pdf":    true,
	"application/msword": true,
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
}

// uploadFiles stores the multipart files of field in MinIO. Images and videos are always
// accepted; documents only when allowDocuments (staff attachments).
func (s *Service) uploadFiles(ctx *gin.Context, field, institutionID string, allowDocuments bool) ([]string, error) {
	form, err := ctx.MultipartForm()
	if err != nil || form == nil {
		return []string{}, nil
	}
	files := form.File[field]
	if len(files) > maxEvidenceFiles {
		return nil, fmt.Errorf("%w: maksimal %d lampiran", ErrInvalid, maxEvidenceFiles)
	}
	urls := make([]string, 0, len(files))
	for _, header := range files {
		contentType := header.Header.Get("Content-Type")
		isImage := strings.HasPrefix(contentType, "image/")
		isOther := strings.HasPrefix(contentType, "video/") || (allowDocuments && documentTypes[contentType])
		switch {
		case isImage && header.Size > maxImageSize:
			return nil, fmt.Errorf("%w: gambar maksimal 5 MB", ErrInvalid)
		case isOther && header.Size > maxAttachmentSize:
			return nil, fmt.Errorf("%w: video atau dokumen maksimal 25 MB", ErrInvalid)
		case !isImage && !isOther && allowDocuments:
			return nil, fmt.Errorf("%w: lampiran harus foto, video, PDF, atau Word", ErrInvalid)
		case !isImage && !isOther:
			return nil, fmt.Errorf("%w: bukti harus foto atau video", ErrInvalid)
		}
		file, err := header.Open()
		if err != nil {
			return nil, err
		}
		url, err := stores.UploadToMinio(file, os.Getenv("MINIO_PRODUCT_BUCKET"), "bullying-evidence/"+institutionID, header.Filename, contentType, header.Size)
		file.Close()
		if err != nil {
			return nil, fmt.Errorf("gagal mengunggah lampiran: %w", err)
		}
		urls = append(urls, url)
	}
	return urls, nil
}

func (s *Service) nextCode(tx *gorm.DB, now time.Time) (string, error) {
	prefix := fmt.Sprintf("QS-%d-", now.Year())
	var count int64
	if err := tx.Unscoped().Model(&models.BullyingReport{}).Where("code LIKE ?", prefix+"%").Count(&count).Error; err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%06d", prefix, count+1), nil
}

func timelineJSON(entries ...TimelineEntry) datatypes.JSON {
	raw, _ := json.Marshal(entries)
	return datatypes.JSON(raw)
}

func (s *Service) create(ctx *gin.Context, dto CreateDTO) (map[string]interface{}, error) {
	a := s.actor(ctx)
	institutionID, err := uuid.Parse(a.InstitutionID)
	if err != nil {
		return nil, ErrForbidden
	}
	if dto.ReporterRole != "victim" && strings.TrimSpace(dto.VictimName) == "" {
		return nil, fmt.Errorf("%w: nama korban wajib diisi", ErrInvalid)
	}
	incidentDate, _ := time.ParseInLocation("2006-01-02", dto.IncidentDate, time.Local)
	if incidentDate.After(time.Now()) {
		return nil, fmt.Errorf("%w: tanggal kejadian tidak boleh di masa depan", ErrInvalid)
	}
	evidence, err := s.uploadFiles(ctx, "evidence", a.InstitutionID, false)
	if err != nil {
		return nil, err
	}
	victimName := strings.TrimSpace(dto.VictimName)
	if dto.ReporterRole == "victim" {
		victimName = a.Name
	}
	types, _ := json.Marshal(dto.Types)
	evidenceJSON, _ := json.Marshal(evidence)
	now := time.Now()
	report := &models.BullyingReport{
		ID: uuid.New(), InstitutionID: institutionID, ReporterID: uuid.MustParse(a.ID), ReporterName: a.Name,
		ReporterRole: dto.ReporterRole, IsAnonymous: dto.IsAnonymous, VictimName: victimName,
		PerpetratorName: strings.TrimSpace(dto.PerpetratorName), Source: dto.Source, GuardianRelation: dto.GuardianRelation,
		ChildAware: dto.ChildAware, Description: strings.TrimSpace(dto.Description), IncidentDate: incidentDate,
		Location: strings.TrimSpace(dto.Location), Types: datatypes.JSON(types), EvidenceURLs: datatypes.JSON(evidenceJSON),
		Status:   models.BullyingReportStatusReported,
		Timeline: timelineJSON(TimelineEntry{Status: string(models.BullyingReportStatusReported), At: now.Format(time.RFC3339)}),
	}
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		code, err := s.nextCode(tx, now)
		if err != nil {
			return err
		}
		report.Code = code
		return tx.Create(report).Error
	})
	if err != nil {
		return nil, err
	}
	recipients := helpers.SafeSchoolResponderIDs(s.DB, a.InstitutionID, a.ID)
	s.publish(EventReportCreated, report, recipients, "Laporan perundungan baru "+report.Code, "Laporan baru menunggu verifikasi.")
	return present(*report, a), nil
}

func (s *Service) appendTimeline(report *models.BullyingReport, entry TimelineEntry) datatypes.JSON {
	var timeline []TimelineEntry
	_ = json.Unmarshal(report.Timeline, &timeline)
	return timelineJSON(append(timeline, entry)...)
}

func (s *Service) staffReport(ctx *gin.Context, id string) (*models.BullyingReport, actor, error) {
	report, a, err := s.find(ctx, id)
	if err != nil {
		return nil, a, err
	}
	if !a.isStaff() {
		return nil, a, ErrForbidden
	}
	return report, a, nil
}

// invite is verification step 1: summon the victim or witness. The reporter sees the invitation time.
func (s *Service) invite(ctx *gin.Context, id string, dto InviteDTO) (map[string]interface{}, error) {
	report, a, err := s.staffReport(ctx, id)
	if err != nil {
		return nil, err
	}
	if report.Status != models.BullyingReportStatusReported {
		return nil, fmt.Errorf("%w: laporan sudah diverifikasi", ErrInvalid)
	}
	invitationAt, err := time.Parse(time.RFC3339, dto.InvitationAt)
	if err != nil {
		return nil, fmt.Errorf("%w: waktu undangan tidak valid", ErrInvalid)
	}
	now := time.Now()
	updates := map[string]interface{}{
		"invitation_at": invitationAt, "assignee_id": uuid.MustParse(a.ID), "assignee_name": a.Name,
		"timeline": s.appendTimeline(report, TimelineEntry{
			Status: string(models.BullyingReportStatusVerification), Action: "invitation", Note: strings.TrimSpace(dto.Note),
			ActorName: a.Name, InvitationAt: invitationAt.Format(time.RFC3339), At: now.Format(time.RFC3339),
		}),
	}
	if err := s.DB.Model(report).Updates(updates).Error; err != nil {
		return nil, err
	}
	when := invitationAt.In(time.Local).Format("02-01-2006 pukul 15.04")
	key := "invitation:" + invitationAt.Format(time.RFC3339)
	s.notifyReporter(report, key, "Kamu diundang ke ruang BK pada "+when+". Identitas pelapor tetap dirahasiakan.")
	s.notifyStaff(report, a, key, a.Name+" memanggil korban/saksi ke ruang BK pada "+when+".")
	return present(*report, a), nil
}

// assess is verification step 2: set the risk level, which completes verification.
func (s *Service) assess(ctx *gin.Context, id string, dto AssessDTO) (map[string]interface{}, error) {
	report, a, err := s.staffReport(ctx, id)
	if err != nil {
		return nil, err
	}
	if report.Status != models.BullyingReportStatusReported {
		return nil, fmt.Errorf("%w: laporan sudah diverifikasi", ErrInvalid)
	}
	if report.InvitationAt == nil {
		return nil, fmt.Errorf("%w: panggil korban atau saksi terlebih dahulu", ErrInvalid)
	}
	updates := map[string]interface{}{
		"status": models.BullyingReportStatusVerification, "risk_level": dto.RiskLevel,
		"timeline": s.appendTimeline(report, TimelineEntry{
			Status: string(models.BullyingReportStatusVerification), Action: "assessment", Note: strings.TrimSpace(dto.Note),
			ActorName: a.Name, At: time.Now().Format(time.RFC3339),
		}),
	}
	if err := s.DB.Model(report).Updates(updates).Error; err != nil {
		return nil, err
	}
	report.Status, report.RiskLevel = models.BullyingReportStatusVerification, dto.RiskLevel
	s.notifyReporter(report, string(report.Status), reporterMessages[report.Status])
	s.notifyStaff(report, a, string(report.Status), a.Name+" menyelesaikan verifikasi dengan risiko "+riskLabels[dto.RiskLevel]+".")
	return present(*report, a), nil
}

func stageIndex(status models.BullyingReportStatus) int {
	for i, stage := range models.BullyingReportStages {
		if stage == status {
			return i
		}
	}
	return -1
}

// updateStatus completes the next stage in order, with an optional note and attachments.
func (s *Service) updateStatus(ctx *gin.Context, id string, dto StatusDTO) (map[string]interface{}, error) {
	report, a, err := s.staffReport(ctx, id)
	if err != nil {
		return nil, err
	}
	next := models.BullyingReportStatus(dto.Status)
	current := stageIndex(report.Status)
	if current < stageIndex(models.BullyingReportStatusVerification) {
		return nil, fmt.Errorf("%w: verifikasi laporan terlebih dahulu", ErrInvalid)
	}
	if stageIndex(next) != current+1 {
		return nil, fmt.Errorf("%w: tahap harus diselesaikan berurutan", ErrInvalid)
	}
	note := strings.TrimSpace(dto.Note)
	if NoteRequiredStages[next] && note == "" {
		return nil, fmt.Errorf("%w: catatan wajib diisi", ErrInvalid)
	}
	attachments, err := s.uploadFiles(ctx, "attachments", a.InstitutionID, true)
	if err != nil {
		return nil, err
	}
	if len(attachments) > 0 && !AttachmentStages[next] {
		return nil, fmt.Errorf("%w: lampiran tidak tersedia untuk tahap ini", ErrInvalid)
	}
	updates := map[string]interface{}{
		"status":   next,
		"timeline": s.appendTimeline(report, TimelineEntry{Status: string(next), Note: note, ActorName: a.Name, Attachments: attachments, At: time.Now().Format(time.RFC3339)}),
	}
	if err := s.DB.Model(report).Updates(updates).Error; err != nil {
		return nil, err
	}
	report.Status = next
	s.notifyReporter(report, string(report.Status), reporterMessages[report.Status])
	s.notifyStaff(report, a, string(report.Status), a.Name+" menyelesaikan tahap "+strings.ToLower(StatusLabels[report.Status])+".")
	return present(*report, a), nil
}

var riskLabels = map[string]string{"low": "ringan", "medium": "sedang", "high": "berat"}

// reporterMessages tell the reporter which stage finished and what comes next.
var reporterMessages = map[models.BullyingReportStatus]string{
	models.BullyingReportStatusVerification:  "Laporanmu sudah diverifikasi. Sekolah lanjut memeriksa kejadian.",
	models.BullyingReportStatusInvestigation: "Pemeriksaan selesai. Sekolah lanjut ke proses penanganan.",
	models.BullyingReportStatusHandling:      "Proses penanganan selesai. Sekolah sedang menentukan tindak lanjut.",
	models.BullyingReportStatusFollowUp:      "Tindak lanjut sudah ditetapkan. Sekolah akan memantau kondisimu.",
	models.BullyingReportStatusMonitoring:    "Pemantauan selesai dan kasus diarsipkan.",
	models.BullyingReportStatusClosed:        "Kasus sudah selesai ditangani. Terima kasih sudah berani melapor.",
}

// notifyStaff tells the other counselors handling the report (group instructors and the assignee) about a step.
func (s *Service) notifyStaff(report *models.BullyingReport, a actor, key, message string) {
	recipients := helpers.SafeSchoolResponderIDs(s.DB, report.InstitutionID.String(), report.ReporterID.String())
	if report.AssigneeID != nil {
		recipients = append(recipients, report.AssigneeID.String())
	}
	seen := map[string]bool{a.ID: true, report.ReporterID.String(): true}
	others := make([]string, 0, len(recipients))
	for _, id := range recipients {
		if !seen[id] {
			seen[id] = true
			others = append(others, id)
		}
	}
	s.publishKeyed(EventReportUpdated, report, others, "staff:"+key, "Laporan "+report.Code+" diperbarui", message)
}

// notifyReporter sends one notification per key; the notification service dedupes (user, event, entity).
func (s *Service) notifyReporter(report *models.BullyingReport, key, message string) {
	s.publishKeyed(EventReportUpdated, report, []string{report.ReporterID.String()}, key, "Laporan "+report.Code+" diperbarui", message)
}

func (s *Service) publish(eventType notifications.EventType, report *models.BullyingReport, recipients []string, title, message string) {
	s.publishKeyed(eventType, report, recipients, "", title, message)
}

func (s *Service) publishKeyed(eventType notifications.EventType, report *models.BullyingReport, recipients []string, key, title, message string) {
	if len(recipients) == 0 {
		return
	}
	entityID := report.ID.String()
	if key != "" {
		entityID = uuid.NewSHA1(report.ID, []byte(key)).String()
	}
	go func() {
		_ = s.Notifier.Publish(context.Background(), notifications.Event{
			Type: eventType, Scope: notifications.EventScopeUser, Title: title, Message: message,
			Category: "Safe School", CategoryKey: "safe_school", InstitutionID: report.InstitutionID.String(),
			RecipientIDs: recipients, EntityID: entityID, MobileRoute: "/bullying-reports/" + report.ID.String(),
			Data:      map[string]interface{}{"report_id": report.ID.String(), "code": report.Code, "status": string(report.Status)},
			CreatedAt: time.Now(),
		})
	}()
}
