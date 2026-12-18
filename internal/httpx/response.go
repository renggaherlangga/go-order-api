// Package httpx holds what every HTTP handler shares: the JSON response shape,
// request parsing, and middleware.
package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/renggaherlangga/go-order-api/internal/apperror"
)

// Meta describes one page of a list.
type Meta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

type errorBody struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
}

// JSON writes {"data": data}.
func JSON(c *gin.Context, status int, data any) {
	c.JSON(status, gin.H{"data": data})
}

// List writes {"data": data, "meta": meta}.
func List(c *gin.Context, data any, meta Meta) {
	c.JSON(http.StatusOK, gin.H{"data": data, "meta": meta})
}

// Error writes err as {"error": {...}}. An *apperror.Error keeps its code and
// message. Anything else is a bug or an outage: the client gets a generic 500,
// and the real cause goes to the log through the Logger middleware.
func Error(c *gin.Context, err error) {
	if e, ok := apperror.As(err); ok {
		writeError(c, statusOf(e.Kind), e.Code, e.Message, e.Fields)
		return
	}
	_ = c.Error(err)
	writeError(c, http.StatusInternalServerError, "internal_error", "internal server error", nil)
}

// Abort writes err like Error and stops the remaining handlers.
func Abort(c *gin.Context, err error) {
	Error(c, err)
	c.Abort()
}

func writeError(c *gin.Context, status int, code, message string, fields map[string]string) {
	c.JSON(status, gin.H{"error": errorBody{
		Code:      code,
		Message:   message,
		Fields:    fields,
		RequestID: RequestIDFrom(c),
	}})
}

func statusOf(k apperror.Kind) int {
	switch k {
	case apperror.KindInvalid:
		return http.StatusBadRequest
	case apperror.KindNotFound:
		return http.StatusNotFound
	case apperror.KindConflict:
		return http.StatusConflict
	case apperror.KindUnauthorized:
		return http.StatusUnauthorized
	default:
		return http.StatusInternalServerError
	}
}

// RouteNotFound and MethodNotAllowed keep the error shape for unknown routes.
func RouteNotFound(c *gin.Context) {
	writeError(c, http.StatusNotFound, "route_not_found", "route not found", nil)
}

func MethodNotAllowed(c *gin.Context) {
	writeError(c, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed", nil)
}
