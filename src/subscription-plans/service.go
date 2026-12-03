package subscription_plans

import (
	"errors"

	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Service struct{ DB *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{DB: db} }

func (s *Service) getAll(x *gin.Context, d DefaultFindDTO) (*helpers.PaginatedResult, error) {
	params := map[string]interface{}{}
	for k, v := range x.Request.URL.Query() {
		if len(v) > 0 {
			params[k] = v[0]
		}
	}
	params["subscription_plans.deleted_at.isnull"] = ""
	return helpers.BuildPaginatedQuery(x, s.DB, params, "subscription_plans", "", "", "", d.SortBy)
}

func (s *Service) getPublic() ([]models.SubscriptionPlan, error) {
	var v []models.SubscriptionPlan
	return v, s.DB.Where("is_active = ?", true).Order("duration_months asc").Find(&v).Error
}

func (s *Service) getByID(id string) (*models.SubscriptionPlan, error) {
	var v models.SubscriptionPlan
	e := s.DB.First(&v, "id = ?", id).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, e
}

func (s *Service) create(d CreateDTO) (*models.SubscriptionPlan, error) {
	v := &models.SubscriptionPlan{Name: d.Name, Description: d.Description, DurationMonths: d.DurationMonths,
		PricePerStudent: d.PricePerStudent, MinStudents: max(d.MinStudents, 1), IsActive: d.IsActive == nil || *d.IsActive}
	return v, s.DB.Create(v).Error
}

func (s *Service) update(id string, d UpdateDTO) (*models.SubscriptionPlan, error) {
	v, e := s.getByID(id)
	if e != nil || v == nil {
		return v, e
	}
	u := map[string]interface{}{}
	if d.Name != nil {
		u["name"] = *d.Name
	}
	if d.Description != nil {
		u["description"] = *d.Description
	}
	if d.DurationMonths != nil {
		u["duration_months"] = *d.DurationMonths
	}
	if d.PricePerStudent != nil {
		u["price_per_student"] = *d.PricePerStudent
	}
	if d.MinStudents != nil {
		u["min_students"] = *d.MinStudents
	}
	if d.IsActive != nil {
		u["is_active"] = *d.IsActive
	}
	return v, s.DB.Model(v).Updates(u).Error
}

func (s *Service) archive(id string) (bool, error) {
	r := s.DB.Delete(&models.SubscriptionPlan{}, "id = ?", id)
	return r.RowsAffected > 0, r.Error
}

func (s *Service) delete(id string) (bool, error) {
	r := s.DB.Unscoped().Delete(&models.SubscriptionPlan{}, "id = ?", id)
	return r.RowsAffected > 0, r.Error
}
