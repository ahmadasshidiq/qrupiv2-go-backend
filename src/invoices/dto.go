package invoices

type DefaultFindDTO struct {
	SortBy    string `form:"sortBy"`
	SortOrder string `form:"sortOrder" binding:"omitempty,oneof=asc desc"`
	Limit     int    `form:"limit" binding:"omitempty,min=1"`
	Page      int    `form:"page" binding:"omitempty,min=1"`
}

// CreateDTO is used by Qrupi staff to bill an institution directly
// (e.g. a school onboarded offline that pays by bank transfer).
type CreateDTO struct {
	InstitutionID string `json:"institution_id" binding:"required,uuid"`
	PlanID        string `json:"plan_id" binding:"required,uuid"`
	Type          string `json:"type" binding:"required,oneof=new renewal addon"`
	StudentCount  int    `json:"student_count" binding:"required,min=1"`
	Notes         string `json:"notes" binding:"omitempty,max=1000"`
}

type RenewalDTO struct {
	PlanID *string `json:"plan_id" binding:"omitempty,uuid"`
}

type AddOnDTO struct {
	StudentCount int    `json:"student_count" binding:"required,min=1"`
	Notes        string `json:"notes" binding:"omitempty,max=1000"`
}

type PayDTO struct {
	Method      string `json:"method" binding:"required,oneof=qris va direct_debit"`
	BankCode    string `json:"bank_code" binding:"required_if=Method va,omitempty,numeric,len=3"`
	ProductCode string `json:"product_code" binding:"required_if=Method direct_debit,omitempty,max=50"`
}

// ManualPaymentDTO is bound from multipart form data (proof file in "file").
type ManualPaymentDTO struct {
	Amount int64  `form:"amount" binding:"required,min=1"`
	PaidAt string `form:"paid_at" binding:"required"`
	Method string `form:"method" binding:"omitempty,max=50"`
	Notes  string `form:"notes" binding:"omitempty,max=1000"`
}
