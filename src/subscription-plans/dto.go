package subscription_plans

type DefaultFindDTO struct {
	Search    string `form:"search"`
	SortBy    string `form:"sortBy" binding:"omitempty,oneof=name duration_months price_per_student created_at"`
	SortOrder string `form:"sortOrder" binding:"omitempty,oneof=asc desc"`
	Limit     int    `form:"limit" binding:"omitempty,min=1"`
	Page      int    `form:"page" binding:"omitempty,min=1"`
}

type CreateDTO struct {
	Name            string `json:"name" binding:"required,max=255"`
	Description     string `json:"description"`
	DurationMonths  int    `json:"duration_months" binding:"required,oneof=6 12 24"`
	PricePerStudent int64  `json:"price_per_student" binding:"required,min=1"`
	MinStudents     int    `json:"min_students" binding:"omitempty,min=1"`
	IsActive        *bool  `json:"is_active"`
}

type UpdateDTO struct {
	Name            *string `json:"name" binding:"omitempty,max=255"`
	Description     *string `json:"description"`
	DurationMonths  *int    `json:"duration_months" binding:"omitempty,oneof=6 12 24"`
	PricePerStudent *int64  `json:"price_per_student" binding:"omitempty,min=1"`
	MinStudents     *int    `json:"min_students" binding:"omitempty,min=1"`
	IsActive        *bool   `json:"is_active"`
}
