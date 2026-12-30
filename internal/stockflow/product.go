package stockflow

import (
	"regexp"

	"time"
	"unicode/utf8"
)

type Product struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Category   string    `json:"category"`
	SKU        string    `json:"sku"`
	PriceCents int64     `json:"price_cents"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type CreateProductRequest struct {
	Name       string `json:"name"`
	Category   string `json:"category"`
	SKU        string `json:"sku"`
	PriceCents *int64 `json:"price_cents"`
}

const (
	maxPriceCents    int64 = 10_000_000
	maxCategoryRunes       = 50
)

var skuLetterPattern = regexp.MustCompile(`[A-Z]`)
var skuPattern = regexp.MustCompile(`^[A-Z0-9-]+$`)

// Validate checks the normalized values that will be stored.
func (req CreateProductRequest) Validate() error {
	if req.Name == "" {
		return invalid("name", "Product name is required")
	}
	if n := utf8.RuneCountInString(req.Name); n < 3 || n > 100 {
		return invalid("name", "Product name must be between 3 and 100 characters")
	}

	if req.SKU == "" {
		return invalid("sku", "SKU is required")
	}
	if !skuPattern.MatchString(req.SKU) {
		return invalid("sku", "SKU must contain only letters, numbers and hyphens")
	}
	if len(req.SKU) < 3 || len(req.SKU) > 30 {
		return invalid("sku", "SKU must be between 3 and 30 characters")
	}

	if !skuLetterPattern.MatchString(req.SKU) {
		return invalid("sku", "SKU must contain at least one letter")
	}

	if req.PriceCents == nil {
		return invalid("price_cents", "Price is required")
	}
	if *req.PriceCents < 0 {
		return invalid("price_cents", "Price cannot be negative")
	}
	if *req.PriceCents > maxPriceCents {
		return invalid("price_cents", "Price exceeds the maximum allowed amount")
	}
	if utf8.RuneCountInString(req.Category) > maxCategoryRunes {
		return invalid("category", "Category cannot exceed 50 characters")
	}
	return nil
}
