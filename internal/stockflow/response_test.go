package stockflow

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestResponseContract(t *testing.T) {
	r := newRouter(memoryRepo{})
	r.GET("/test/error", func(c *gin.Context) { c.Error(errors.New("private detail")) })
	r.GET("/test/panic", func(c *gin.Context) { panic("private detail") })
	const path = "/api/v1/products"
	ids := map[string]bool{}
	for _, tc := range []struct {
		method, path, body string
		status             int
		code, field        string
	}{
		{"GET", "/health", "", 200, "", ""},
		{"GET", path, "", 200, "", ""},
		{"GET", path + "/abc", "", 400, "VALIDATION_ERROR", "id"},
		{"GET", path + "/999", "", 404, "PRODUCT_NOT_FOUND", "id"},
		{"PATCH", path + "/1", `{"price_cents":-1}`, 400, "VALIDATION_ERROR", "price_cents"},
		{"POST", path, `{"name":"Cable","sku":"CB-001","price_cents":100}`, 409, "PRODUCT_SKU_CONFLICT", "sku"},
		{"PATCH", path + "/1", `{"sku":"MS-001"}`, 409, "PRODUCT_SKU_CONFLICT", "sku"},
		{"DELETE", path + "/1", "", 409, "PRODUCT_ACTIVE", "is_active"},
		{"GET", "/unknown", "", 404, "ROUTE_NOT_FOUND", ""},
		{"POST", "/health", "", 405, "METHOD_NOT_ALLOWED", ""},
		{"GET", "/test/error", "", 500, "INTERNAL_ERROR", ""},
		{"GET", "/test/panic", "", 500, "INTERNAL_ERROR", ""},
	} {
		w := request(r, tc.method, tc.path, tc.body)
		id := w.Header().Get("X-Request-ID")
		if id == "" || ids[id] {
			t.Fatalf("missing or repeated ID %q", id)
		}
		ids[id] = true
		var got struct {
			Success *bool
			Error   *apiError
			Data    json.RawMessage
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s: %v", tc.path, err)
		}
		if w.Code != tc.status || got.Success == nil || *got.Success != (tc.status < 400) {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body)
		}
		if tc.code == "" {
			if got.Error != nil || got.Data == nil {
				t.Error(w.Body)
			}
		} else if got.Error == nil || got.Error.Code != tc.code || got.Error.Field != tc.field || got.Error.Message == "" || got.Data != nil || strings.Contains(w.Body.String(), "private detail") {
			t.Error(w.Body)
		}
	}
}

func TestWelcome(t *testing.T) {
	router := newRouter(memoryRepo{})
	w := request(router, "GET", "/", "")
	if w.Code != 200 {
		t.Fatalf("GET / returned %d: %s", w.Code, w.Body)
	}
	var got struct {
		Success bool
		Message string
		Data    struct{ Version string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Success || got.Message != "Welcome to StockFlow API" || got.Data.Version == "" {
		t.Errorf("unexpected welcome response: %s", w.Body)
	}
}
