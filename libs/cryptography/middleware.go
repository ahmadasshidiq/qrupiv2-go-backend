package cryptography

import (
	"clasenna-go-backend/libs/billing"
	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/models"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type AccessMiddleware struct {
	DB *gorm.DB
}

func (m *AccessMiddleware) Handler(modelName string, action string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		roleIDVal, exists := ctx.Get("role_id")
		if !exists {
			res := helpers.FormatResponse(ctx.Request.Method, "auth", http.StatusUnauthorized, gin.H{"error": "UNAUTHORIZED", "message": "Sesi Anda telah berakhir. Silakan login kembali."}, nil, nil)
			ctx.JSON(http.StatusUnauthorized, res)
			ctx.Abort()
			return
		}

		roleID, err := uuid.Parse(roleIDVal.(string))
		if err != nil {
			res := helpers.FormatResponse(ctx.Request.Method, "auth", http.StatusBadRequest, nil, nil, err)
			ctx.JSON(http.StatusBadRequest, res)
			ctx.Abort()
			return
		}

		var role models.Role
		if err := m.DB.First(&role, "id = ?", roleID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				res := helpers.FormatResponse(ctx.Request.Method, "auth", http.StatusForbidden, gin.H{"error": "FORBIDDEN", "message": "Anda tidak memiliki izin mengakses data ini."}, nil, nil)
				ctx.JSON(http.StatusForbidden, res)
				ctx.Abort()
				return
			}
			res := helpers.FormatResponse(ctx.Request.Method, "auth", http.StatusInternalServerError, "Database error", nil, err)
			ctx.JSON(http.StatusInternalServerError, res)
			ctx.Abort()
			return
		}

		var permissions []models.PermissionItem
		if err := json.Unmarshal(role.Permissions, &permissions); err != nil {
			res := helpers.FormatResponse(ctx.Request.Method, "auth", http.StatusInternalServerError, "Invalid permission data", nil, err)
			ctx.JSON(http.StatusInternalServerError, res)
			ctx.Abort()
			return
		}

		allowed := false
		for _, p := range permissions {
			if p.Model == modelName && p.Action == action {
				allowed = true
				break
			}
		}

		if !allowed {
			res := helpers.FormatResponse(ctx.Request.Method, "auth", http.StatusForbidden, gin.H{"error": "FORBIDDEN", "message": "Anda tidak memiliki izin mengakses data ini."}, nil, nil)
			ctx.JSON(http.StatusForbidden, res)
			ctx.Abort()
			return
		}

		if institutionID := ctx.GetString("institution_id"); institutionID != "" && !billing.IsReadAction(action) && !billing.IsBillingModel(modelName) {
			state, err := billing.AccessState(m.DB, institutionID)
			if err == nil && state.Restricted {
				res := helpers.FormatResponse(ctx.Request.Method, "subscription", http.StatusPaymentRequired, nil, nil, errors.New(state.Reason))
				ctx.JSON(http.StatusPaymentRequired, res)
				ctx.Abort()
				return
			}
		}

		ctx.Next()
	}
}
