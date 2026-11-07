package handler

import (
	"errors"
	"net/http"
	"strings"

	ecomservice "biteshare-api/ecommerce-api/service"
	"biteshare-api/internal/payment"
	"github.com/gin-gonic/gin"
)

type PaymentHandler struct {
	service  payment.PaymentService
	uploader *ecomservice.ImageKitUploader
}

func NewPaymentHandler(paymentService payment.PaymentService, uploader *ecomservice.ImageKitUploader) *PaymentHandler {
	return &PaymentHandler{service: paymentService, uploader: uploader}
}

// SubmitProof handles POST /payments/proof.
func (h *PaymentHandler) SubmitProof(c *gin.Context) {
	if err := c.Request.ParseMultipartForm(10 << 20); err != nil {
		writeError(c, http.StatusBadRequest, "request must be multipart/form-data", nil)
		return
	}

	orderNumber := strings.TrimSpace(c.PostForm("order_number"))
	if orderNumber == "" {
		writeError(c, http.StatusBadRequest, "order_number is required", nil)
		return
	}

	file, err := c.FormFile("image")
	if err != nil {
		writeError(c, http.StatusBadRequest, "image is required", nil)
		return
	}
	if h.uploader == nil {
		writeError(c, http.StatusServiceUnavailable, "ImageKit is not configured", nil)
		return
	}

	result, err := h.service.SubmitProof(
		c.Request.Context(),
		orderNumber,
		strings.TrimSpace(c.PostForm("transaction_reference")),
		file,
		h.uploader,
	)
	if err != nil {
		switch {
		case errors.Is(err, payment.ErrPaymentNotFound):
			writeError(c, http.StatusNotFound, "payment not found", nil)
		case errors.Is(err, payment.ErrPaymentAlreadyClosed):
			writeError(c, http.StatusConflict, "payment is already completed", nil)
		default:
			writeError(c, http.StatusBadGateway, "could not upload payment proof", err.Error())
		}
		return
	}

	writeSuccess(c, http.StatusOK, "payment proof submitted successfully", result)
}

// ListProofs handles GET /payments/proofs for admins.
func (h *PaymentHandler) ListProofs(c *gin.Context) {
	proofs, err := h.service.ListProofs(c.Request.Context())
	if err != nil {
		writeInternalError(c, "could not list payment proofs")
		return
	}

	writeSuccess(c, http.StatusOK, "payment proofs retrieved successfully", proofs)
}

// GetProof handles GET /payments/proofs/:order_number for admins.
func (h *PaymentHandler) GetProof(c *gin.Context) {
	orderNumber := strings.TrimSpace(c.Param("order_number"))
	if orderNumber == "" {
		writeError(c, http.StatusBadRequest, "order_number is required", nil)
		return
	}

	proof, err := h.service.GetProof(c.Request.Context(), orderNumber)
	if err != nil {
		if errors.Is(err, payment.ErrPaymentProofNotFound) {
			writeError(c, http.StatusNotFound, "payment proof not found", nil)
			return
		}
		writeInternalError(c, "could not get payment proof")
		return
	}

	writeSuccess(c, http.StatusOK, "payment proof retrieved successfully", proof)
}
