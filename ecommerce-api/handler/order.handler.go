package handler

import (
	"errors"
	"net/http"

	"biteshare-api/ecommerce-api/dto"
	"biteshare-api/ecommerce-api/repository"
	"biteshare-api/ecommerce-api/service"
	"github.com/gin-gonic/gin"
)

type OrderHandler struct {
	service *service.OrderService
}

func NewOrderHandler(orderService *service.OrderService) *OrderHandler {
	return &OrderHandler{service: orderService}
}

// Checkout handles POST /ecom/checkout.
func (h *OrderHandler) Checkout(c *gin.Context) {
	var input dto.CheckoutRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, "invalid checkout request", err.Error())
		return
	}

	order, err := h.service.Checkout(c.Request.Context(), input)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrDuplicateProduct),
			errors.Is(err, repository.ErrProductUnavailable),
			errors.Is(err, repository.ErrInsufficientStock):
			writeError(c, http.StatusConflict, "checkout could not be completed", err.Error())
		default:
			writeInternalError(c, "could not create order")
		}
		return
	}

	writeSuccess(c, http.StatusCreated, "checkout completed successfully", order)
}
