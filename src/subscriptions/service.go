package subscriptions

import (
	"errors"

	"clasenna-go-backend/libs/billing"
	"clasenna-go-backend/libs/helpers"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Service struct{ DB *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{DB: db} }

const baseQuery = `select s.*, i.name as institution_name from subscriptions s join institutions i on i.id = s.institution_id`

func (s *Service) getAll(x *gin.Context, d DefaultFindDTO) (*helpers.PaginatedResult, error) {
	params := map[string]interface{}{}
	for k, v := range x.Request.URL.Query() {
		if len(v) > 0 {
			params[k] = v[0]
		}
	}
	params["s.deleted_at.isnull"] = ""
	if id := x.GetString("institution_id"); id != "" {
		params["s.institution_id"] = id
	}
	sortBy := d.SortBy
	if sortBy == "" {
		sortBy = "created_at"
	}
	return helpers.BuildPaginatedQuery(x, s.DB, params, "subscriptions", baseQuery, "", "", sortBy)
}

func (s *Service) getByID(x *gin.Context, id string) (map[string]interface{}, error) {
	q := s.DB.Raw(baseQuery+" where s.id = ? and s.deleted_at is null", id)
	if inst := x.GetString("institution_id"); inst != "" {
		q = s.DB.Raw(baseQuery+" where s.id = ? and s.institution_id = ? and s.deleted_at is null", id, inst)
	}
	var v map[string]interface{}
	e := q.Take(&v).Error
	if errors.Is(e, gorm.ErrRecordNotFound) || len(v) == 0 {
		return nil, nil
	}
	return v, e
}

func (s *Service) current(x *gin.Context) (*billing.State, error) {
	id := x.GetString("institution_id")
	if id == "" {
		return &billing.State{}, nil
	}
	v, e := billing.AccessState(s.DB, id)
	return &v, e
}
