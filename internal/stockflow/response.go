package stockflow

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type validationError struct{ field, message string }

func (e *validationError) Error() string  { return e.message }
func invalid(field, message string) error { return &validationError{field, message} }

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

type response struct {
	Success bool      `json:"success"`
	Message string    `json:"message,omitempty"`
	Data    any       `json:"data,omitempty"`
	Total   *int      `json:"total,omitempty"`
	Meta    any       `json:"meta,omitempty"`
	Error   *apiError `json:"error,omitempty"`
}

func success(c *gin.Context, status int, message string, data any) {
	c.JSON(status, response{Success: true, Message: message, Data: data})
}

func successList(c *gin.Context, message string, data any, total int) {
	c.JSON(http.StatusOK, response{
		Success: true,
		Message: message,
		Data:    data,
		Total:   &total,
	})
}

// Only explicitly approved messages may reach clients.
func classify(err error) (int, apiError) {
	var input *validationError
	switch {
	case errors.As(err, &input):
		return http.StatusBadRequest, apiError{"VALIDATION_ERROR", input.message, input.field}
	case errors.Is(err, errMissing):
		return http.StatusNotFound, apiError{"PRODUCT_NOT_FOUND", errMissing.Error(), "id"}
	case errors.Is(err, errDuplicateSKU):
		return http.StatusConflict, apiError{"PRODUCT_SKU_CONFLICT", errDuplicateSKU.Error(), "sku"}
	case errors.Is(err, errInsufficientStock):
		return http.StatusConflict, apiError{"INSUFFICIENT_STOCK", errInsufficientStock.Error(), "quantity"}
	case errors.Is(err, errSameWarehouse):
		return http.StatusBadRequest, apiError{"SAME_WAREHOUSE", errSameWarehouse.Error(), "to_warehouse_id"}
	case errors.Is(err, errInvalidTransfer):
		return http.StatusBadRequest, apiError{"INVALID_TRANSFER", errInvalidTransfer.Error(), "quantity"}
	case errors.Is(err, errProductActive):
		return http.StatusConflict, apiError{"PRODUCT_ACTIVE", errProductActive.Error(), "is_active"}
	default:
		return http.StatusInternalServerError, apiError{"INTERNAL_ERROR", "Internal server error", ""}
	}
}

func failure(c *gin.Context, status int, detail apiError) {
	c.Abort()
	if !c.Writer.Written() {
		c.JSON(status, response{Error: &detail})
	}
}

func requestLog(c *gin.Context) {
	start := time.Now()
	id := rand.Text()
	c.Header("X-Request-ID", id)
	c.Next()
	log.Printf("request_id=%s method=%s route=%q status=%d duration=%s", id, c.Request.Method, c.FullPath(), c.Writer.Status(), time.Since(start))
}

func handleErrors(c *gin.Context) {
	c.Next()
	if last := c.Errors.Last(); last != nil {
		status, detail := classify(last.Err)
		if status == 500 {
			log.Printf("request_id=%s error=%q", c.Writer.Header().Get("X-Request-ID"), last.Err)
		}
		failure(c, status, detail)
	}
}
