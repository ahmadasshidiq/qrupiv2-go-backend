package sos_alerts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/models"
	"clasenna-go-backend/libs/notifications"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var (
	ErrForbidden    = errors.New("Anda tidak memiliki akses ke SOS ini.")
	ErrNotFound     = errors.New("SOS tidak ditemukan.")
	ErrInvalidState = errors.New("Status SOS sudah tidak dapat diubah.")
)

const (
	EventSosCreated   notifications.EventType = "sos.created"
	EventSosCancelled notifications.EventType = "sos.cancelled"
	EventSosResponded notifications.EventType = "sos.responded"
	EventSosResolved  notifications.EventType = "sos.resolved"
	activeWindow                              = 6 * time.Hour
	duplicateWindow                           = 10 * time.Minute
)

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

func (s *Service) actor(ctx *gin.Context) actor {
	var name string
	s.DB.Table("users").Select("name").Where("id = ?", ctx.GetString("user_id")).Scan(&name)
	return actor{ID: ctx.GetString("user_id"), Name: name, InstitutionID: ctx.GetString("institution_id"), Role: helpers.AuthRoleName(ctx, s.DB)}
}

func (a actor) isStudent() bool { return helpers.IsRole(a.Role, "student") }
func (a actor) isStaff() bool   { return helpers.IsSafeSchoolStaff(a.Role) }

// scoped limits alerts to the ones the actor may see.
func (s *Service) scoped(a actor) (*gorm.DB, error) {
	query := s.DB.Model(&models.SosAlert{})
	switch {
	case a.isStudent():
		return query.Where("student_id = ?", a.ID), nil
	case helpers.IsRole(a.Role, "super_admin"):
		return query, nil
	case helpers.IsRole(a.Role, "institution_admin"):
		return query.Where("institution_id = ?", a.InstitutionID), nil
	case a.isStaff():
		return query.Where("institution_id = ? AND recipient_ids @> jsonb_build_array(?::text)", a.InstitutionID, a.ID), nil
	}
	return nil, ErrForbidden
}

func (s *Service) getAll(ctx *gin.Context, dto DefaultFindDTO) (*helpers.PaginatedResult, error) {
	query, err := s.scoped(s.actor(ctx))
	if err != nil {
		return nil, err
	}
	if dto.Status != "" {
		query = query.Where("status = ?", dto.Status)
	}
	page, limit := max(dto.Page, 1), dto.Limit
	if limit == 0 {
		limit = 20
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}
	var alerts []models.SosAlert
	if err := query.Order("created_at desc").Offset((page - 1) * limit).Limit(limit).Find(&alerts).Error; err != nil {
		return nil, err
	}
	return &helpers.PaginatedResult{Data: toMaps(alerts), Meta: helpers.PaginatedMeta{Total: total, Page: page, Limit: limit}}, nil
}

func (s *Service) getActive(ctx *gin.Context) ([]models.SosAlert, error) {
	a := s.actor(ctx)
	if !a.isStaff() {
		return nil, ErrForbidden
	}
	query, err := s.scoped(a)
	if err != nil {
		return nil, err
	}
	alerts := []models.SosAlert{}
	err = query.Where("status IN ? AND created_at >= ?", []models.SosAlertStatus{models.SosAlertStatusActive, models.SosAlertStatusHandled}, time.Now().Add(-activeWindow)).
		Order("created_at desc").Limit(20).Find(&alerts).Error
	return alerts, err
}

func (s *Service) find(ctx *gin.Context, id string) (*models.SosAlert, actor, error) {
	a := s.actor(ctx)
	query, err := s.scoped(a)
	if err != nil {
		return nil, a, err
	}
	var alert models.SosAlert
	if err := query.First(&alert, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, a, ErrNotFound
		}
		return nil, a, err
	}
	return &alert, a, nil
}

func (s *Service) getByID(ctx *gin.Context, id string) (*models.SosAlert, error) {
	alert, _, err := s.find(ctx, id)
	return alert, err
}

func (s *Service) create(ctx *gin.Context, dto CreateDTO) (*models.SosAlert, error) {
	a := s.actor(ctx)
	if !a.isStudent() {
		return nil, ErrForbidden
	}
	institutionID, err := uuid.Parse(a.InstitutionID)
	if err != nil {
		return nil, ErrForbidden
	}
	var existing models.SosAlert
	err = s.DB.Where("student_id = ? AND status = ? AND created_at >= ?", a.ID, models.SosAlertStatusActive, time.Now().Add(-duplicateWindow)).
		Order("created_at desc").First(&existing).Error
	if err == nil {
		return &existing, nil
	}
	recipients := helpers.SafeSchoolResponderIDs(s.DB, a.InstitutionID, a.ID)
	rawRecipients, _ := json.Marshal(recipients)
	alert := &models.SosAlert{
		ID: uuid.New(), InstitutionID: institutionID, StudentID: uuid.MustParse(a.ID), StudentName: a.Name,
		GroupName: helpers.StudentGroupName(s.DB, a.ID), Latitude: dto.Latitude, Longitude: dto.Longitude,
		LocationNote: dto.LocationNote, Status: models.SosAlertStatusActive,
		Responders: datatypes.JSON("[]"), RecipientIDs: datatypes.JSON(rawRecipients),
	}
	if err := s.DB.Create(alert).Error; err != nil {
		return nil, err
	}
	s.publish(EventSosCreated, alert, recipients, "SOS darurat dari "+describeStudent(alert), describeLocation(alert))
	return alert, nil
}

func (s *Service) cancel(ctx *gin.Context, id string) (*models.SosAlert, error) {
	alert, a, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	if alert.StudentID.String() != a.ID {
		return nil, ErrForbidden
	}
	if alert.Status != models.SosAlertStatusActive {
		return nil, ErrInvalidState
	}
	if err := s.DB.Model(alert).Update("status", models.SosAlertStatusCancelled).Error; err != nil {
		return nil, err
	}
	var recipients []string
	_ = json.Unmarshal(alert.RecipientIDs, &recipients)
	s.publish(EventSosCancelled, alert, recipients, "SOS dibatalkan", describeStudent(alert)+" membatalkan permintaan bantuan.")
	return alert, nil
}

func (s *Service) respond(ctx *gin.Context, id string) (*models.SosAlert, error) {
	alert, a, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	if !a.isStaff() {
		return nil, ErrForbidden
	}
	if alert.Status != models.SosAlertStatusActive && alert.Status != models.SosAlertStatusHandled {
		return nil, ErrInvalidState
	}
	var responders []Responder
	_ = json.Unmarshal(alert.Responders, &responders)
	for _, responder := range responders {
		if responder.UserID == a.ID {
			return alert, nil
		}
	}
	responders = append(responders, Responder{UserID: a.ID, Name: a.Name, RespondedAt: time.Now().Format(time.RFC3339)})
	raw, _ := json.Marshal(responders)
	if err := s.DB.Model(alert).Updates(map[string]interface{}{"responders": datatypes.JSON(raw), "status": models.SosAlertStatusHandled}).Error; err != nil {
		return nil, err
	}
	s.publish(EventSosResponded, alert, []string{alert.StudentID.String()}, "Bantuan sedang menuju", a.Name+" sedang menuju lokasimu.")
	return alert, nil
}

func (s *Service) resolve(ctx *gin.Context, id string, dto ResolveDTO) (*models.SosAlert, error) {
	alert, a, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	if !a.isStaff() {
		return nil, ErrForbidden
	}
	if alert.Status == models.SosAlertStatusResolved || alert.Status == models.SosAlertStatusCancelled {
		return nil, ErrInvalidState
	}
	now := time.Now()
	actorID := uuid.MustParse(a.ID)
	err = s.DB.Model(alert).Updates(map[string]interface{}{
		"status": models.SosAlertStatusResolved, "resolved_at": &now, "resolved_by_id": &actorID, "resolution_note": dto.Note,
	}).Error
	if err != nil {
		return nil, err
	}
	s.publish(EventSosResolved, alert, []string{alert.StudentID.String()}, "Bantuan selesai", a.Name+" menandai SOS kamu selesai.")
	return alert, nil
}

func (s *Service) publish(eventType notifications.EventType, alert *models.SosAlert, recipients []string, title, message string) {
	if len(recipients) == 0 {
		return
	}
	go func() {
		_ = s.Notifier.Publish(context.Background(), notifications.Event{
			Type: eventType, Scope: notifications.EventScopeUser, Title: title, Message: message,
			Category: "Safe School", CategoryKey: "safe_school", InstitutionID: alert.InstitutionID.String(),
			RecipientIDs: recipients, EntityID: alert.ID.String(), MobileRoute: "/sos/" + alert.ID.String(),
			Data:      map[string]interface{}{"sos_id": alert.ID.String(), "student_name": alert.StudentName, "group_name": alert.GroupName, "status": string(alert.Status)},
			CreatedAt: time.Now(),
		})
	}()
}

func describeStudent(alert *models.SosAlert) string {
	if alert.GroupName == "" {
		return alert.StudentName
	}
	return fmt.Sprintf("%s (%s)", alert.StudentName, alert.GroupName)
}

func describeLocation(alert *models.SosAlert) string {
	if alert.LocationNote != "" {
		return "Lokasi: " + alert.LocationNote
	}
	if alert.Latitude != nil && alert.Longitude != nil {
		return "Lokasi GPS dibagikan. Segera buka aplikasi."
	}
	return "Segera buka aplikasi Qrupi Instruktur."
}

func toMaps(alerts []models.SosAlert) []map[string]interface{} {
	rows := make([]map[string]interface{}, 0, len(alerts))
	raw, _ := json.Marshal(alerts)
	_ = json.Unmarshal(raw, &rows)
	return rows
}
