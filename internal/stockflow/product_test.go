package stockflow

import (
	"errors"
	"strings"
	"testing"
)

// A fixture with valid fields lets each test change just one input.
func validProductRequest() CreateProductRequest {
	price := int64(5999)
	return CreateProductRequest{Name: "Headset", SKU: "HS-001", PriceCents: &price}
}

func TestValidatePrice(t *testing.T) {
	zero, negative := int64(0), int64(-1)
	for _, tc := range []struct {
		name        string
		price       *int64
		wantMessage string
	}{
		{"missing", nil, "Price is required"},
		{"free", &zero, ""},
		{"negative", &negative, "Price cannot be negative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := validProductRequest()
			req.PriceCents = tc.price

			err := req.Validate()

			if tc.wantMessage == "" {
				if err != nil {
					t.Fatalf("expected valid price, got %v", err)
				}
				return
			}
			var problem *validationError
			if !errors.As(err, &problem) {
				t.Fatalf("expected validationError, got %v", err)
			}
			if problem.field != "price_cents" || problem.message != tc.wantMessage {
				t.Errorf("got %q: %q, want price_cents: %q", problem.field, problem.message, tc.wantMessage)
			}
		})
	}
}

func BenchmarkValidateProduct(b *testing.B) {
	req := validProductRequest()
	b.ReportAllocs()
	for b.Loop() {
		if err := req.Validate(); err != nil {
			b.Fatal(err)
		}
	}
}

func checkValidation(t *testing.T, err error, field string, valid bool) {
	t.Helper()
	if valid {
		if err != nil {
			t.Fatalf("expected valid %s, got %v", field, err)
		}
		return
	}
	var problem *validationError
	if !errors.As(err, &problem) || problem.field != field {
		t.Fatalf("expected validation error for %s, got %v", field, err)
	}
}

func TestValidateProductName(t *testing.T) {
	for _, tc := range []struct {
		label, value string
		valid        bool
	}{
		{"empty", "", false}, {"short", "AB", false}, {"minimum", "ABC", true},
		{"maximum", strings.Repeat("A", 100), true}, {"long", strings.Repeat("A", 101), false},
		{"unicode", "键盘架", true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			req := validProductRequest()
			req.Name = tc.value
			checkValidation(t, req.Validate(), "name", tc.valid)
		})
	}
}

func TestValidateProductSKU(t *testing.T) {
	for _, tc := range []struct {
		label, value string
		valid        bool
	}{
		{"standard", "KB-001", true}, {"minimum", "ABC", true}, {"empty", "", false}, {"short", "AB", false},
		{"punctuation", "KB@001", false}, {"space", "KB 001", false},
		{"maximum", strings.Repeat("A", 30), true}, {"long", strings.Repeat("A", 31), false},
		{"digits", "123456", false}, {"hyphens", "---", false}, {"no letters", "123-456", false}, {"one letter", "12A", true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			req := validProductRequest()
			req.SKU = tc.value
			checkValidation(t, req.Validate(), "sku", tc.valid)
		})
	}
}

func BenchmarkInvalidProduct(b *testing.B) {
	req := validProductRequest()
	req.SKU = "HS@001"
	b.ReportAllocs()
	for b.Loop() {
		if err := req.Validate(); err == nil {
			b.Fatal("invalid SKU accepted")
		}
	}
}
