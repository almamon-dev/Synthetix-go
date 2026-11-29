package httpx

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ErrorBody represents a standardized API error payload.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// OK writes a 200 JSON response wrapped in { "data": ... }.
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"data": data})
}

// Created writes a 201 JSON response wrapped in { "data": ... }.
func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, gin.H{"data": data})
}

// Error writes an error JSON response wrapped in { "error": { "code", "message" } }.
func Error(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{
		"error": ErrorBody{
			Code:    code,
			Message: message,
		},
	})
}

// CORS returns a permissive configurable CORS middleware for local/SaaS web clients.
func CORS(allowOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowOrigins))
	for _, o := range allowOrigins {
		allowed[o] = struct{}{}
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if _, ok := allowed[origin]; ok {
			c.Header("Access-Control-Allow-Origin", origin)
		} else if _, wildcard := allowed["*"]; wildcard {
			c.Header("Access-Control-Allow-Origin", "*")
		} else if isLocalhostSubdomainOrigin(origin) {
			c.Header("Access-Control-Allow-Origin", origin)
		}
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Tenant-ID, X-Request-ID")
		c.Header("Access-Control-Expose-Headers", "X-Subscription-Warning")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func isLocalhostSubdomainOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	trimmed := strings.TrimPrefix(strings.TrimPrefix(origin, "http://"), "https://")
	host := strings.Split(trimmed, ":")[0]
	return host == "localhost" || strings.HasSuffix(host, ".localhost")
}

