package sos_alerts

type DefaultFindDTO struct {
	Status string `form:"status" binding:"omitempty,oneof=active handled resolved cancelled"`
	Limit  int    `form:"limit" binding:"omitempty,min=1,max=100"`
	Page   int    `form:"page" binding:"omitempty,min=1"`
}

type CreateDTO struct {
	Latitude     *float64 `json:"latitude" binding:"omitempty,min=-90,max=90"`
	Longitude    *float64 `json:"longitude" binding:"omitempty,min=-180,max=180"`
	LocationNote string   `json:"location_note" binding:"omitempty,max=255"`
}

type ResolveDTO struct {
	Note string `json:"note" binding:"omitempty,max=1000"`
}

type Responder struct {
	UserID      string `json:"user_id"`
	Name        string `json:"name"`
	RespondedAt string `json:"responded_at"`
}
