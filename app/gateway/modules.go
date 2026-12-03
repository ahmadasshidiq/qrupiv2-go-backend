package main

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"clasenna-go-backend/libs/cryptography"
	"clasenna-go-backend/libs/helpers"
	"clasenna-go-backend/libs/httpserver"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func RegisterAllModules(router *gin.Engine, logger *slog.Logger) {
	router.GET("/docs/*any", httpserver.SwaggerSecurityHeaders(), ginSwagger.WrapHandler(swaggerFiles.Handler))
	router.Any("/api/v1/*path", func(c *gin.Context) {
		path := c.Param("path")
		target := helpers.ConfigString("CORE_SERVICE_URL", "http://localhost:3002")
		switch {
		case strings.HasPrefix(path, "/dashboard"):
			target = helpers.ConfigString("DASHBOARD_SERVICE_URL", "http://localhost:3008")
		case strings.HasPrefix(path, "/auth/"):
			target = helpers.ConfigString("AUTH_SERVICE_URL", "http://localhost:3001")
		case path == "/quizzes/import-questions":
			target = helpers.ConfigString("REPORTING_SERVICE_URL", "http://localhost:3005")
		case isLearningRoute(path):
			target = helpers.ConfigString("LEARNING_SERVICE_URL", "http://localhost:3003")
		case isActivityRoute(path):
			target = helpers.ConfigString("ACTIVITY_SERVICE_URL", "http://localhost:3006")
		case isRegionRoute(path):
			target = helpers.ConfigString("REGION_SERVICE_URL", "http://localhost:3007")
		case path == "/notifications" || strings.HasPrefix(path, "/notifications/"):
			target = helpers.ConfigString("NOTIFICATION_SERVICE_URL", "http://localhost:3004")
		case strings.HasPrefix(path, "/reports/"):
			target = helpers.ConfigString("REPORTING_SERVICE_URL", "http://localhost:3005")
		case strings.HasPrefix(path, "/export/"):
			target = helpers.ConfigString("REPORTING_SERVICE_URL", "http://localhost:3005")
		case path == "/users/import-excel" || strings.HasPrefix(path, "/users/import-excel/"):
			target = helpers.ConfigString("REPORTING_SERVICE_URL", "http://localhost:3005")
		}
		if !isPublicRoute(c.Request.Method, path) && !authorize(c) {
			return
		}
		upstream, err := url.Parse(target)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "invalid upstream"})
			return
		}
		proxy := httputil.NewSingleHostReverseProxy(upstream)
		proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
			logger.Error("upstream unavailable", "error", err)
			http.Error(w, "upstream unavailable", http.StatusBadGateway)
		}
		proxy.ServeHTTP(c.Writer, c.Request)
	})
}

func isRegionRoute(path string) bool {
	for _, prefix := range []string{"/provinces", "/regencies", "/districts", "/villages"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func isActivityRoute(path string) bool {
	for _, prefix := range []string{"/activities", "/activity-items", "/activity-categories", "/activity-bulk-jobs"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func isLearningRoute(path string) bool {
	for _, prefix := range []string{
		"/attendance-logs",
		"/attendance-absence-reasons",
		"/learning-groups",
		"/learning-group-members",
		"/learning-resources",
		"/quizzes",
		"/quiz-sessions",
	} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func isPublicRoute(method, path string) bool {
	if strings.HasPrefix(path, "/auth/") {
		return true
	}
	if method == http.MethodGet && (path == "/legal-documents" || strings.HasPrefix(path, "/legal-documents/")) {
		return true
	}
	if isPublicBillingRoute(method, path) {
		return true
	}
	return method == http.MethodGet && (path == "/roles/master-permissions" || path == "/users/template-excel")
}

func authorize(c *gin.Context) bool {
	tokenString, _ := c.Cookie(helpers.AuthCookieName(c.Request))
	ok := tokenString != ""
	if !ok {
		tokenString, ok = extractToken(c.GetHeader("Authorization"))
	}
	if !ok {
		httpserver.SafeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi Anda telah berakhir. Silakan login kembali.")
		return false
	}
	_, claims, err := cryptography.ValidateToken(tokenString)
	if err != nil {
		httpserver.SafeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi Anda telah berakhir. Silakan login kembali.")
		return false
	}
	c.Request.Header.Set("Authorization", "Bearer "+tokenString)
	for claim, header := range map[string]string{"user_id": "X-User-ID", "institution_id": "X-Institution-ID", "role_id": "X-Role-ID", "region_level": "X-Region-Level", "region_code": "X-Region-Code"} {
		if value, ok := claims[claim].(string); ok {
			c.Request.Header.Set(header, value)
		}
	}
	return true
}

func extractToken(header string) (string, bool) {
	parts := strings.Fields(header)
	switch {
	case len(parts) == 1 && parts[0] != "" && !strings.EqualFold(parts[0], "Bearer"):
		return parts[0], true
	case len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") && parts[1] != "":
		return parts[1], true
	default:
		return "", false
	}
}

// isPublicBillingRoute lists the company-profile checkout endpoints and the
// JaxPay webhook. They authenticate with a checkout token or an HMAC signature.
func isPublicBillingRoute(method, path string) bool {
	switch {
	case method == http.MethodGet && (path == "/billing/plans" || path == "/billing/payment-methods"):
		return true
	case method == http.MethodPost && (path == "/billing/checkout" || path == "/billing/webhooks/jaxpay"):
		return true
	case strings.HasPrefix(path, "/billing/checkout/"):
		return method == http.MethodGet || (method == http.MethodPost && strings.HasSuffix(path, "/pay"))
	}
	return false
}
