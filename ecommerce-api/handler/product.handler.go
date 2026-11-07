package handler

import (
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"biteshare-api/ecommerce-api/model"
	"biteshare-api/ecommerce-api/repository"
	"biteshare-api/ecommerce-api/service"
	"biteshare-api/internal/auth"
	"biteshare-api/internal/database"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ProductHandler serves the public product catalog and admin product mutations.
type ProductHandler struct {
	repository *repository.ProductRepository
	uploader   *service.ImageKitUploader
}

func NewProductHandler(db database.Service, uploader *service.ImageKitUploader) *ProductHandler {
	return &ProductHandler{
		repository: repository.NewProductRepository(db),
		uploader:   uploader,
	}
}

// ListProducts returns available products for the public catalog.
func (h *ProductHandler) ListProducts(c *gin.Context) {
	var products []model.Product
	if err := h.repository.ListAvailable(&products); err != nil {
		writeInternalError(c, "could not list products")
		return
	}

	writeSuccess(c, http.StatusOK, "products retrieved successfully", products)
}

// GetProduct returns one available product for the public catalog.
func (h *ProductHandler) GetProduct(c *gin.Context) {
	productID, err := productIDFromPath(c)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid product id", err.Error())
		return
	}

	var product model.Product
	if err := h.repository.FindAvailable(productID, &product); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeError(c, http.StatusNotFound, "product not found", nil)
			return
		}
		writeInternalError(c, "could not get product")
		return
	}

	writeSuccess(c, http.StatusOK, "product retrieved successfully", product)
}

// CreateProduct creates a product and uploads its image to ImageKit.
func (h *ProductHandler) CreateProduct(c *gin.Context) {
	adminID, ok := auth.AdminID(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "invalid admin identity", nil)
		return
	}

	_, product, image, err := parseProductForm(c, true)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid product request", err.Error())
		return
	}
	if h.uploader == nil {
		writeError(c, http.StatusServiceUnavailable, "ImageKit is not configured", nil)
		return
	}

	imageURL, fileID, err := h.uploader.Upload(c.Request.Context(), image)
	if err != nil {
		writeError(c, http.StatusBadGateway, "could not upload product image", err.Error())
		return
	}

	product.AdminID = int32(adminID)
	productImage := model.ProductImage{ImageURL: imageURL, FileID: &fileID, IsPrimary: true}
	if err := h.repository.Create(int32(adminID), &product, &productImage); err != nil {
		writeInternalError(c, "could not create product")
		return
	}
	product.Images = []model.ProductImage{productImage}

	writeSuccess(c, http.StatusCreated, "product created successfully", product)
}

// UpdateProduct updates product fields and optionally replaces its primary image.
func (h *ProductHandler) UpdateProduct(c *gin.Context) {
	adminID, ok := auth.AdminID(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "invalid admin identity", nil)
		return
	}
	productID, err := productIDFromPath(c)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid product id", err.Error())
		return
	}

	values, _, image, err := parseProductForm(c, false)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid product request", err.Error())
		return
	}
	if len(values) == 0 && image == nil {
		writeError(c, http.StatusBadRequest, "at least one product field or image is required", nil)
		return
	}

	var uploadedImage *model.ProductImage
	if image != nil {
		if h.uploader == nil {
			writeError(c, http.StatusServiceUnavailable, "ImageKit is not configured", nil)
			return
		}
		imageURL, fileID, uploadErr := h.uploader.Upload(c.Request.Context(), image)
		if uploadErr != nil {
			writeError(c, http.StatusBadGateway, "could not upload product image", uploadErr.Error())
			return
		}
		uploadedImage = &model.ProductImage{ImageURL: imageURL, FileID: &fileID, IsPrimary: true}
	}

	if err := h.repository.Update(int32(adminID), productID, values, uploadedImage); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeError(c, http.StatusNotFound, "product not found", nil)
			return
		}
		writeInternalError(c, "could not update product")
		return
	}

	writeSuccess(c, http.StatusOK, "product updated successfully", nil)
}

// DeleteProduct removes a product and its database image records.
func (h *ProductHandler) DeleteProduct(c *gin.Context) {
	adminID, ok := auth.AdminID(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "invalid admin identity", nil)
		return
	}
	productID, err := productIDFromPath(c)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid product id", err.Error())
		return
	}

	fileIDs, err := h.repository.ImageFileIDs(int32(adminID), productID)
	if err != nil {
		writeInternalError(c, "could not find product images")
		return
	}
	if len(fileIDs) > 0 && h.uploader == nil {
		writeError(c, http.StatusServiceUnavailable, "ImageKit is not configured", nil)
		return
	}
	for _, fileID := range fileIDs {
		if err := h.uploader.Delete(c.Request.Context(), fileID); err != nil {
			writeError(c, http.StatusBadGateway, "could not delete product image", err.Error())
			return
		}
	}

	if err := h.repository.Delete(int32(adminID), productID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeError(c, http.StatusNotFound, "product not found", nil)
			return
		}
		writeInternalError(c, "could not delete product")
		return
	}

	writeSuccess(c, http.StatusOK, "product deleted successfully", nil)
}

func parseProductForm(c *gin.Context, required bool) (map[string]interface{}, model.Product, *multipart.FileHeader, error) {
	if err := c.Request.ParseMultipartForm(10 << 20); err != nil {
		return nil, model.Product{}, nil, fmt.Errorf("request must be multipart/form-data")
	}

	values := make(map[string]interface{})
	product := model.Product{}
	fields := c.Request.MultipartForm.Value

	name, exists := fields["product_name"]
	if required && (!exists || strings.TrimSpace(first(name)) == "") {
		return nil, product, nil, fmt.Errorf("product_name is required")
	}
	if exists {
		product.Name = strings.TrimSpace(first(name))
		values["product_name"] = product.Name
	}

	if err := parseFloatField(fields, "price", required, &product.Price, values); err != nil {
		return nil, product, nil, err
	}
	if err := parseFloatField(fields, "stock", required, &product.Stock, values); err != nil {
		return nil, product, nil, err
	}

	unit, exists := fields["unit"]
	if required && (!exists || strings.TrimSpace(first(unit)) == "") {
		return nil, product, nil, fmt.Errorf("unit is required")
	}
	if exists {
		product.Unit = strings.TrimSpace(first(unit))
		values["unit"] = product.Unit
	}

	for _, field := range []string{"description", "status"} {
		if fieldValues, exists := fields[field]; exists {
			value := strings.TrimSpace(first(fieldValues))
			values[field] = value
			if field == "description" {
				product.Description = &value
			}
			if field == "status" {
				product.Status = value
			}
		}
	}
	if required && values["status"] == nil {
		values["status"] = "available"
		product.Status = "available"
	}

	if expiry, exists := fields["expiry_date"]; exists {
		expiryValue := strings.TrimSpace(first(expiry))
		if expiryValue == "" {
			values["expiry_date"] = nil
		} else {
			parsed, err := time.Parse("2006-01-02", expiryValue)
			if err != nil {
				return nil, product, nil, fmt.Errorf("expiry_date must use YYYY-MM-DD")
			}
			product.ExpiryDate = &parsed
			values["expiry_date"] = parsed
		}
	}

	image, err := c.FormFile("image")
	if required && err != nil {
		return nil, product, nil, fmt.Errorf("image is required")
	}
	if err != nil {
		image = nil
	}

	return values, product, image, nil
}

func parseFloatField(fields map[string][]string, name string, required bool, productValue *float64, values map[string]interface{}) error {
	field, exists := fields[name]
	if !exists && required {
		return fmt.Errorf("%s is required", name)
	}
	if !exists {
		return nil
	}

	parsed, err := strconv.ParseFloat(strings.TrimSpace(first(field)), 64)
	if err != nil || parsed < 0 {
		return fmt.Errorf("%s must be a non-negative number", name)
	}
	*productValue = parsed
	values[name] = parsed
	return nil
}

func productIDFromPath(c *gin.Context) (int32, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid product id")
	}
	return int32(id), nil
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
