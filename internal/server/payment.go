package server

import (
	"biteshare-api/ecommerce-api/dto"
	"biteshare-api/internal/payment"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Server) paymentWebhookHandler(c *gin.Context) {
	var payload payment.WebhookPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, dto.APIErrorResponse{
			Success: false,
			Message: "invalid payment webhook request",
			Errors:  err.Error(),
		})
		return
	}

	payService := payment.NewService(s.db)
	if err := payService.ProcessWebhook(payload); err != nil {
		c.JSON(http.StatusInternalServerError, dto.APIErrorResponse{
			Success: false,
			Message: "could not process payment webhook",
			Errors:  err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, dto.APIResponse{
		Success: true,
		Message: "payment webhook processed successfully",
	})
}
