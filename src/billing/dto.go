package billing_public

// CheckoutDTO accepts JSON or multipart (multipart may carry a "logo" file).
// Method is optional: without it the school is registered and the buyer
// picks a payment method afterwards via /checkout/:id/pay.
type CheckoutDTO struct {
	Name            string `json:"name" form:"name" binding:"required,min=2,max=255"`
	Email           string `json:"email" form:"email" binding:"required,email"`
	Phone           string `json:"phone" form:"phone" binding:"required,numeric,min=8,max=17"`
	Password        string `json:"password" form:"password" binding:"required,min=8,max=72"`
	InstitutionName string `json:"institution_name" form:"institution_name" binding:"required,min=2,max=255"`
	PlanID          string `json:"plan_id" form:"plan_id" binding:"required,uuid"`
	StudentCount    int    `json:"student_count" form:"student_count" binding:"required,min=1,max=100000"`
	Method          string `json:"method" form:"method" binding:"omitempty,oneof=qris va direct_debit"`
	BankCode        string `json:"bank_code" form:"bank_code" binding:"required_if=Method va,omitempty,numeric,len=3"`
	ProductCode     string `json:"product_code" form:"product_code" binding:"required_if=Method direct_debit,omitempty,max=50"`
}

type PayDTO struct {
	Method      string `json:"method" binding:"required,oneof=qris va direct_debit"`
	BankCode    string `json:"bank_code" binding:"required_if=Method va,omitempty,numeric,len=3"`
	ProductCode string `json:"product_code" binding:"required_if=Method direct_debit,omitempty,max=50"`
}

type TokenDTO struct {
	Token string `form:"token" binding:"required,len=48"`
}
