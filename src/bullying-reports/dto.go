package bullying_reports

type DefaultFindDTO struct {
	Search string `form:"search" binding:"omitempty,max=100"`
	Status string `form:"status" binding:"omitempty,oneof=reported verification investigation handling follow_up monitoring closed active in_progress"`
	Limit  int    `form:"limit" binding:"omitempty,min=1,max=100"`
	Page   int    `form:"page" binding:"omitempty,min=1"`
}

type CreateDTO struct {
	ReporterRole     string   `form:"reporter_role" binding:"required,oneof=victim witness guardian"`
	IsAnonymous      bool     `form:"is_anonymous"`
	VictimName       string   `form:"victim_name" binding:"omitempty,max=255"`
	PerpetratorName  string   `form:"perpetrator_name" binding:"omitempty,max=255"`
	Source           string   `form:"source" binding:"omitempty,oneof=direct told child other"`
	GuardianRelation string   `form:"guardian_relation" binding:"omitempty,oneof=parent teacher"`
	ChildAware       *bool    `form:"child_aware"`
	Description      string   `form:"description" binding:"required,min=5,max=5000"`
	IncidentDate     string   `form:"incident_date" binding:"required,datetime=2006-01-02"`
	Location         string   `form:"location" binding:"omitempty,max=255"`
	Types            []string `form:"types" binding:"required,min=1,dive,oneof=verbal physical cyber"`
}

// InviteDTO is verification step 1: the counselor summons the victim or witness.
type InviteDTO struct {
	InvitationAt string `json:"invitation_at" binding:"required"`
	Note         string `json:"note" binding:"required,min=3,max=2000"`
}

// AssessDTO is verification step 2: the counselor sets the risk level.
type AssessDTO struct {
	RiskLevel string `json:"risk_level" binding:"required,oneof=low medium high"`
	Note      string `json:"note" binding:"required,min=3,max=2000"`
}

// StatusDTO completes the next stage; multipart may carry optional "attachments" for AttachmentStages.
type StatusDTO struct {
	Status string `json:"status" form:"status" binding:"required,oneof=investigation handling follow_up monitoring closed"`
	Note   string `json:"note" form:"note" binding:"omitempty,max=2000"`
}

// TimelineEntry records a completed step. Action distinguishes the two verification steps.
type TimelineEntry struct {
	Status       string   `json:"status"`
	Action       string   `json:"action,omitempty"`
	Note         string   `json:"note,omitempty"`
	ActorName    string   `json:"actor_name,omitempty"`
	InvitationAt string   `json:"invitation_at,omitempty"`
	Attachments  []string `json:"attachment_urls,omitempty"`
	// AttachmentCount replaces Attachments for non-staff so reporters only see that evidence exists.
	AttachmentCount int    `json:"attachment_count,omitempty"`
	At              string `json:"at"`
}
