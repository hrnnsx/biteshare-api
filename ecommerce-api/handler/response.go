package handler

import (
	"biteshare-api/ecommerce-api/dto"
	"net/http"

	"github.com/gin-gonic/gin"
)

func writeSuccess(c *gin.Context, status int, message string, data any) {
	c.JSON(status, dto.APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	})
}

func writeError(c *gin.Context, status int, message string, details any) {
	c.JSON(status, dto.APIErrorResponse{
		Success: false,
		Message: message,
		Errors:  details,
	})
}

func writeInternalError(c *gin.Context, message string) {
	writeError(c, http.StatusInternalServerError, message, nil)
}
