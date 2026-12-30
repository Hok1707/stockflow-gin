package stockflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"strings"

	"github.com/gin-gonic/gin"
)

// A nil pointer means the client omitted this field.
type ProductChanges struct {
	Name       *string
	SKU        *string
	Category   *string
	PriceCents *int64
	IsActive   *bool
}

func readChanges(body io.Reader, replace bool) (ProductChanges, error) {
	var changes ProductChanges
	var fields map[string]json.RawMessage
	decoder := json.NewDecoder(body)
	if decoder.Decode(&fields) != nil || decoder.Decode(new(any)) != io.EOF {
		return changes, invalid("", "Expected one JSON object")
	}
	if len(fields) == 0 {
		return changes, invalid("", "Provide at least one product field")
	}

	// Check the keys explicitly so nulls and misspelled fields never become silent no-ops.
	allowed := map[string]any{
		"category": &changes.Category,
		"name":     &changes.Name, "sku": &changes.SKU,
		"price_cents": &changes.PriceCents, "is_active": &changes.IsActive,
	}
	for key, value := range fields {
		dest, ok := allowed[key]
		if !ok {
			return changes, invalid(key, "Unknown or read-only field: "+key)
		}
		if string(value) == "null" || json.Unmarshal(value, dest) != nil {
			return changes, invalid(key, "Invalid value for "+key)
		}
	}
	if replace && (changes.Name == nil || changes.SKU == nil || changes.PriceCents == nil || changes.IsActive == nil) {
		return changes, invalid("", "PUT requires name, sku, price_cents and is_active")
	}
	// PUT resets omitted optional fields. PATCH leaves them unchanged.
	if replace && changes.Category == nil {
		changes.Category = new(string)
	}
	return changes, nil
}

func (h productHandler) updateProduct(c *gin.Context) {
	id, ok := productID(c)
	if !ok {
		return
	}
	changes, err := readChanges(c.Request.Body, c.Request.Method == http.MethodPut)
	if err != nil {
		c.Error(err)
		return
	}
	product, err := h.repo.Update(c.Request.Context(), id, changes)
	if err != nil {
		c.Error(fmt.Errorf("update product %d: %w", id, err))
		return
	}
	success(c, http.StatusOK, "Product updated successfully", product)
}

var errProductActive = errors.New("Deactivate the product before deleting it")
var errMissing = errors.New("Product not found")
var errDuplicateSKU = errors.New("SKU already exists")

func (changes ProductChanges) merge(current Product) (Product, error) {
	next := current
	if changes.Name != nil {
		next.Name = strings.TrimSpace(*changes.Name)
	}
	if changes.SKU != nil {
		next.SKU = strings.ToUpper(strings.TrimSpace(*changes.SKU))
	}
	if changes.Category != nil {
		next.Category = strings.TrimSpace(*changes.Category)
	}
	if changes.PriceCents != nil {
		next.PriceCents = *changes.PriceCents
	}
	if changes.IsActive != nil {
		next.IsActive = *changes.IsActive
	}

	fields := CreateProductRequest{Name: next.Name, SKU: next.SKU, Category: next.Category, PriceCents: &next.PriceCents}
	if err := fields.Validate(); err != nil {
		return Product{}, err
	}
	return next, nil
}

func (h productHandler) deleteProduct(c *gin.Context) {
	id, ok := productID(c)
	if !ok {
		return
	}
	if err := h.repo.Delete(c.Request.Context(), id); err != nil {
		c.Error(fmt.Errorf("delete product %d: %w", id, err))
		return
	}
	c.Status(http.StatusNoContent)
}
