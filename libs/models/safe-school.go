package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type SosAlertStatus string

const (
	SosAlertStatusActive    SosAlertStatus = "active"
	SosAlertStatusHandled   SosAlertStatus = "handled"
	SosAlertStatusResolved  SosAlertStatus = "resolved"
	SosAlertStatusCancelled SosAlertStatus = "cancelled"
)

type SosAlert struct {
	ID             uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	InstitutionID  uuid.UUID      `gorm:"type:uuid;not null;index" json:"institution_id"`
	StudentID      uuid.UUID      `gorm:"type:uuid;not null;index" json:"student_id"`
	StudentName    string         `gorm:"type:varchar(255);not null" json:"student_name"`
	GroupName      string         `gorm:"type:varchar(100)" json:"group_name"`
	Latitude       *float64       `gorm:"type:decimal(10,8)" json:"latitude,omitempty"`
	Longitude      *float64       `gorm:"type:decimal(11,8)" json:"longitude,omitempty"`
	LocationNote   string         `gorm:"type:varchar(255)" json:"location_note"`
	Status         SosAlertStatus `gorm:"type:varchar(20);not null;default:'active';index" json:"status"`
	Responders     datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'" json:"responders"`
	RecipientIDs   datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'" json:"-"`
	ResolvedByID   *uuid.UUID     `gorm:"type:uuid" json:"resolved_by_id,omitempty"`
	ResolvedAt     *time.Time     `json:"resolved_at,omitempty"`
	ResolutionNote string         `gorm:"type:text" json:"resolution_note"`
	CreatedAt      time.Time      `gorm:"autoCreateTime;index" json:"created_at"`
	UpdatedAt      time.Time      `gorm:"autoUpdateTime" json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`
}

type BullyingReportStatus string

const (
	BullyingReportStatusReported      BullyingReportStatus = "reported"
	BullyingReportStatusVerification  BullyingReportStatus = "verification"
	BullyingReportStatusInvestigation BullyingReportStatus = "investigation"
	BullyingReportStatusHandling      BullyingReportStatus = "handling"
	BullyingReportStatusFollowUp      BullyingReportStatus = "follow_up"
	BullyingReportStatusMonitoring    BullyingReportStatus = "monitoring"
	BullyingReportStatusClosed        BullyingReportStatus = "closed"
)

// BullyingReportStages is the ordered case flow shown on the reporter timeline.
var BullyingReportStages = []BullyingReportStatus{
	BullyingReportStatusReported,
	BullyingReportStatusVerification,
	BullyingReportStatusInvestigation,
	BullyingReportStatusHandling,
	BullyingReportStatusFollowUp,
	BullyingReportStatusMonitoring,
	BullyingReportStatusClosed,
}

type BullyingReport struct {
	ID               uuid.UUID            `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Code             string               `gorm:"type:varchar(30);uniqueIndex;not null" json:"code"`
	InstitutionID    uuid.UUID            `gorm:"type:uuid;not null;index" json:"institution_id"`
	ReporterID       uuid.UUID            `gorm:"type:uuid;not null;index" json:"-"`
	ReporterName     string               `gorm:"type:varchar(255)" json:"reporter_name"`
	ReporterRole     string               `gorm:"type:varchar(20);not null" json:"reporter_role"`
	IsAnonymous      bool                 `gorm:"not null;default:true" json:"is_anonymous"`
	VictimName       string               `gorm:"type:varchar(255)" json:"victim_name"`
	PerpetratorName  string               `gorm:"type:varchar(255)" json:"perpetrator_name"`
	Source           string               `gorm:"type:varchar(50)" json:"source"`
	GuardianRelation string               `gorm:"type:varchar(30)" json:"guardian_relation"`
	ChildAware       *bool                `json:"child_aware,omitempty"`
	Description      string               `gorm:"type:text;not null" json:"description"`
	IncidentDate     time.Time            `gorm:"type:date;not null" json:"incident_date"`
	Location         string               `gorm:"type:varchar(255)" json:"location"`
	Types            datatypes.JSON       `gorm:"type:jsonb;not null;default:'[]'" json:"types"`
	EvidenceURLs     datatypes.JSON       `gorm:"type:jsonb;not null;default:'[]'" json:"evidence_urls"`
	Status           BullyingReportStatus `gorm:"type:varchar(20);not null;default:'reported';index" json:"status"`
	RiskLevel        string               `gorm:"type:varchar(20)" json:"risk_level"`
	AssigneeID       *uuid.UUID           `gorm:"type:uuid;index" json:"assignee_id,omitempty"`
	AssigneeName     string               `gorm:"type:varchar(255)" json:"assignee_name"`
	InvitationAt     *time.Time           `gorm:"type:timestamptz" json:"invitation_at,omitempty"`
	Timeline         datatypes.JSON       `gorm:"type:jsonb;not null;default:'[]'" json:"timeline"`
	CreatedAt        time.Time            `gorm:"autoCreateTime;index" json:"created_at"`
	UpdatedAt        time.Time            `gorm:"autoUpdateTime" json:"updated_at"`
	DeletedAt        gorm.DeletedAt       `gorm:"index" json:"-"`
}
