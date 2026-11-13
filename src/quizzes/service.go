package quizzes

import (
	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/models"
	notif "clasenna-go-backend/libs/notifications"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type QuizService struct {
	DB       *gorm.DB
	Notifier notif.Publisher
}

func NewService(db *gorm.DB, notifier ...notif.Publisher) *QuizService {
	s := &QuizService{DB: db}
	if len(notifier) > 0 {
		s.Notifier = notifier[0]
	}
	return s
}

func (s *QuizService) getAll(ctx *gin.Context, dto DefaultFindDTO) (*helpers.PaginatedResult, error) {
	payload := ctx.Request.URL.Query()
	params := make(map[string]interface{})
	for key, values := range payload {
		if len(values) > 0 {
			params[key] = values[0]
		}
	}

	params["q.deleted_at.isnull"] = ""
	if institutionID := ctx.GetString("institution_id"); institutionID != "" {
		params["q.institution_id"] = institutionID
	}
	scopeJoin, err := s.viewerScope(ctx)
	if err != nil {
		return nil, err
	}
	var role string
	if err := s.DB.Table("roles").Select("lower(replace(name, '-', '_'))").Where("id = ?", ctx.GetString("role_id")).Scan(&role).Error; err != nil {
		return nil, err
	}

	sessionJoin := `left join lateral (
		select qs.score, qs.start_time, qs.end_time, qs.answers
		from quiz_sessions qs
		where qs.quiz_id = q.id
		  and qs.status = 'submitted'
		  and qs.deleted_at is null
		order by qs.updated_at desc, qs.id desc
		limit 1
	) qs on true`
	if helpers.IsRole(role, "student") {
		userID, err := uuid.Parse(ctx.GetString("user_id"))
		if err != nil {
			return nil, errors.New("invalid authenticated user id")
		}
		sessionJoin = fmt.Sprintf(`left join lateral (
			select qs.score, qs.start_time, qs.end_time, qs.answers
			from quiz_sessions qs
			where qs.quiz_id = q.id
			  and qs.user_id = '%s'
			  and qs.status = 'submitted'
			  and qs.deleted_at is null
			order by qs.updated_at desc, qs.id desc
			limit 1
		) qs on true`, userID)
	}

	baseQuery := fmt.Sprintf(`
		select
			q.*,
			i.name as institution_name,
			lg.name as learning_group_name,
			u.name as created_user_name,
			qs.score as quiz_score,
			qs.start_time as quiz_start_time,
			qs.end_time as quiz_end_time,
			coalesce(jsonb_array_length(q.quiz_questions), 0) as quiz_count_question,
			coalesce(jsonb_array_length(qs.answers), 0) as quiz_count_answer
		from quizzes q
		join institutions i on i.id = q.institution_id
		join learning_groups lg on lg.id = q.learning_group_id
		join users u on u.id = q.created_user_id
		%s
		%s
	`, sessionJoin, scopeJoin)

	result, err := helpers.BuildPaginatedQuery(
		ctx,
		s.DB,       // DB
		params,     // filter
		"quizzes",  // table name
		baseQuery,  // optional base query
		"",         // optional query group by
		"",         // optional select fields
		dto.SortBy, // optional default sort
	)

	if err != nil {
		return nil, err
	}
	if helpers.IsRole(role, "student") {
		sanitizeQuizResults(result)
	}

	return result, nil
}

func sanitizeQuizResults(result *helpers.PaginatedResult) {
	for _, row := range result.Data {
		if questions, ok := row["quiz_questions"].([]interface{}); ok {
			for _, item := range questions {
				if question, ok := item.(map[string]interface{}); ok {
					delete(question, "correct_answer")
				}
			}
		}
	}
}

func (s *QuizService) viewerScope(ctx *gin.Context) (string, error) {
	userID := ctx.GetString("user_id")
	if userID == "" {
		return "", nil
	}
	var role string
	if err := s.DB.Table("roles").Select("lower(replace(name, '-', '_'))").Where("id = ?", ctx.GetString("role_id")).Scan(&role).Error; err != nil {
		return "", err
	}
	if !helpers.IsRole(role, "teacher") && !helpers.IsRole(role, "student") {
		return "", nil
	}
	id, err := uuid.Parse(userID)
	if err != nil {
		return "", errors.New("invalid authenticated user id")
	}
	if helpers.IsRole(role, "student") {
		return fmt.Sprintf(`join (select distinct q_scope.id
			from quizzes q_scope
			join learning_group_members quiz_lgm on quiz_lgm.learning_group_id = q_scope.learning_group_id
				and quiz_lgm.user_id = '%s' and quiz_lgm.deleted_at is null
		) quiz_scope on quiz_scope.id = q.id`, id), nil
	}
	return fmt.Sprintf(`join (select q_scope.id
		from quizzes q_scope where q_scope.created_user_id = '%s'
		union
		select q_scope.id from quizzes q_scope
		join learning_group_members quiz_lgm on quiz_lgm.learning_group_id = q_scope.learning_group_id
			and quiz_lgm.user_id = '%s' and quiz_lgm.deleted_at is null
	) quiz_scope on quiz_scope.id = q.id`, id, id), nil
}

func (s *QuizService) getByID(ctx *gin.Context, id string) (*models.Quiz, error) {
	var data models.Quiz
	err := s.DB.Preload("Institution").Preload("LearningGroup").Preload("CreatedUser").First(&data, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return &data, err
	}
	var role string
	if err := s.DB.Table("roles").Select("lower(replace(name, '-', '_'))").Where("id = ?", ctx.GetString("role_id")).Scan(&role).Error; err != nil {
		return nil, err
	}
	if helpers.IsRole(role, "student") {
		for i := range data.QuizQuestions {
			data.QuizQuestions[i].CorrectAnswer = ""
		}
	}
	return &data, nil
}

func (s *QuizService) create(dto CreateDTO) (*models.Quiz, error) {
	if err := validateQuizQuestionPoints(dto.QuizQuestions); err != nil {
		return nil, err
	}

	var count int64
	s.DB.Model(&models.Quiz{}).Where("title = ? and learning_group_id = ?", dto.Title, dto.LearningGroupID).Count(&count)
	if count > 0 {
		return nil, errors.New("quiz with the same title already exists in this learning group")
	}

	if !dto.StartTime.Before(dto.EndTime) {
		return nil, errors.New("start_time must be before end_time")
	}

	lgID, err := uuid.Parse(dto.LearningGroupID)
	if err != nil {
		return nil, errors.New("invalid learning_group_id format")
	}

	instID, err := uuid.Parse(dto.InstitutionID)
	if err != nil {
		return nil, errors.New("invalid institution_id format")
	}

	userID, err := uuid.Parse(dto.CreatedUserID)
	if err != nil {
		return nil, errors.New("invalid created_user_id format")
	}

	questions := make(models.QuizQuestions, len(dto.QuizQuestions))

	for i, q := range dto.QuizQuestions {
		options := make([]models.QuizOption, len(q.Options))

		for j, opt := range q.Options {
			options[j] = models.QuizOption{
				Label: opt.Label,
				Value: opt.Value,
			}
		}

		questions[i] = models.QuizQuestion{
			QuestionText:  q.QuestionText,
			Options:       options,
			CorrectAnswer: q.CorrectAnswer,
			Type:          q.Type,
			Points:        q.Points,
			ImageURL:      q.ImageURL,
		}
	}

	data := models.Quiz{
		InstitutionID:          instID,
		LearningGroupID:        lgID,
		CreatedUserID:          userID,
		Title:                  dto.Title,
		Description:            dto.Description,
		QuizQuestions:          questions,
		StartTime:              dto.StartTime,
		EndTime:                dto.EndTime,
		DurationMinutes:        dto.DurationMinutes,
		MaxCheatingWarnings:    dto.MaxCheatingWarnings,
		CheatingPenaltyMinutes: dto.CheatingPenaltyMinutes,
		Type:                   models.QuizType(dto.Type),
	}

	if err := s.DB.Create(&data).Error; err != nil {
		return nil, err
	}
	if s.Notifier != nil {
		var recipients []string
		s.DB.Table("learning_group_members").Where("learning_group_id = ? AND role_in_group = ? AND deleted_at IS NULL", data.LearningGroupID, models.RoleInGroupStudent).Pluck("user_id", &recipients)
		go func() {
			_ = s.Notifier.Publish(context.Background(), notif.Event{Type: notif.EventTypeQuizCreated, Scope: notif.EventScopeUser, Title: "Quiz baru tersedia", Message: "Quiz baru tersedia di learning group kamu.", InstitutionID: data.InstitutionID.String(), RecipientIDs: recipients, EntityID: data.ID.String(), WebURL: "/quizzes/" + data.ID.String(), MobileRoute: "/quizzes/" + data.ID.String(), Data: map[string]interface{}{"title": data.Title}, CreatedAt: time.Now()})
		}()
	}

	return &data, nil
}

func (s *QuizService) update(id string, dto UpdateDTO) (*models.Quiz, error) {
	var data models.Quiz

	if err := s.DB.First(&data, "id = ?", id).Error; err != nil {
		return nil, errors.New("quiz not found")
	}

	if dto.Title != nil {
		var exists int64
		s.DB.Model(&models.Quiz{}).
			Where("title = ? AND learning_group_id = ? AND id != ?", *dto.Title, data.LearningGroupID, id).
			Count(&exists)
		if exists > 0 {
			return nil, errors.New("quiz title already exists in this learning group")
		}
		data.Title = *dto.Title
	}

	if dto.Description != nil {
		data.Description = *dto.Description
	}

	if dto.QuizQuestions != nil {
		if err := validateQuizQuestionPoints(*dto.QuizQuestions); err != nil {
			return nil, err
		}

		b, err := json.Marshal(dto.QuizQuestions)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal quiz questions: %w", err)
		}
		if err := json.Unmarshal(b, &data.QuizQuestions); err != nil {
			return nil, fmt.Errorf("failed to unmarshal quiz questions: %w", err)
		}
	}

	if dto.StartTime != nil {
		data.StartTime = *dto.StartTime
	}

	if dto.EndTime != nil {
		data.EndTime = *dto.EndTime
	}

	if !data.StartTime.Before(data.EndTime) {
		return nil, errors.New("start_time must be before end_time")
	}

	if dto.DurationMinutes != nil {
		data.DurationMinutes = *dto.DurationMinutes
	}

	if dto.MaxCheatingWarnings != nil {
		data.MaxCheatingWarnings = *dto.MaxCheatingWarnings
	}

	if dto.CheatingPenaltyMinutes != nil {
		data.CheatingPenaltyMinutes = *dto.CheatingPenaltyMinutes
	}

	if dto.Type != nil {
		data.Type = models.QuizType(*dto.Type)
	}

	if err := s.DB.Save(&data).Error; err != nil {
		return nil, err
	}

	return &data, nil
}

func validateQuizQuestionPoints(questions []QuizQuestion) error {
	const requiredTotal = 100

	total := 0
	for _, question := range questions {
		total += question.Points
	}

	if total != requiredTotal {
		return fmt.Errorf("total points for quiz questions must be exactly %d (currently %d)", requiredTotal, total)
	}

	return nil
}

func (s *QuizService) removeForUser(ctx *gin.Context, id string, permanent bool) (bool, error) {
	var role string
	if err := s.DB.Table("roles").Select("lower(replace(name, '-', '_'))").Where("id = ?", ctx.GetString("role_id")).Scan(&role).Error; err != nil {
		return false, err
	}
	query := s.DB.Where("id = ?", id)
	switch {
	case helpers.IsRole(role, "super_admin"):
	case helpers.IsRole(role, "institution_admin"):
		query = query.Where("institution_id = ?", ctx.GetString("institution_id"))
	default:
		query = query.Where("institution_id = ?", ctx.GetString("institution_id"))
	}
	if permanent {
		query = query.Unscoped()
	}
	result := query.Delete(&models.Quiz{})
	return result.RowsAffected > 0, result.Error
}
