package stockflow

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func request(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}

func TestCreateProduct(t *testing.T) {
	original := slices.Clone(products)
	lastID := lastProductID
	t.Cleanup(func() { products = original; lastProductID = lastID })
	router := newRouter(memoryRepo{})
	const path = "/api/v1/products"
	body := `{"name":" Headset ","sku":" hs-001 ","price_cents":0,"id":99,"is_active":false}`
	w := request(router, "POST", path, body)
	if w.Code != 201 || w.Header().Get("Location") != path+"/4" {
		t.Fatal(w.Code, w.Body)
	}
	var result struct{ Data Product }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	p := result.Data
	if p.ID != 4 || p.SKU != "HS-001" || p.Name != "Headset" || !p.IsActive || p.PriceCents != 0 || p.CreatedAt.IsZero() || !p.CreatedAt.Equal(p.UpdatedAt) {
		t.Fatal(p)
	}
	if got := request(router, "GET", path+"/4", ""); got.Code != 200 || !strings.Contains(got.Body.String(), "HS-001") {
		t.Fatal(got.Body)
	}
	if got := request(router, "GET", path+"/3", ""); !strings.Contains(got.Body.String(), `"is_active":false`) {
		t.Fatal(got.Body)
	}
	if got := request(router, "POST", path, `{"name":"Other","sku":"HS-001","price_cents":10}`); got.Code != 409 {
		t.Fatal(got.Code)
	}
}

func TestConcurrentCreate(t *testing.T) {
	original := slices.Clone(products)
	lastID := lastProductID
	t.Cleanup(func() { products = original; lastProductID = lastID })
	router := newRouter(memoryRepo{})
	const path = "/api/v1/products"
	codes := make(chan int, 10)
	for range 10 {
		go func() {
			request(router, "GET", path, "")
			codes <- request(router, "POST", path, `{"name":"Stand","sku":"ST-1","price_cents":550}`).Code
		}()
	}
	counts := map[int]int{}
	for range 10 {
		counts[<-codes]++
	}
	if counts[201] != 1 || counts[409] != 9 || len(products) != len(original)+1 {
		t.Fatal(counts)
	}
}

func TestProductValidation(t *testing.T) {
	router := newRouter(memoryRepo{})
	const path = "/api/v1/products"
	const badJSON = "Invalid JSON or field type"
	const nameLength = "Product name must be between 3 and 100 characters"
	const skuLength = "SKU must be between 3 and 30 characters"
	const skuFormat = "SKU must contain only letters, numbers and hyphens"
	cases := []struct {
		label, body string
		status      int
		message     string
	}{
		{"malformed", "{", 400, badJSON},
		{"missing name", `{"sku":"ABC","price_cents":10}`, 400, "Product name is required"},
		{"blank name", `{"name":"   ","sku":"ABC","price_cents":10}`, 400, "Product name is required"},
		{"padded name", `{"name":" A ","sku":"ABC","price_cents":10}`, 400, nameLength},
		{"short name", `{"name":"AB","sku":"ABC","price_cents":10}`, 400, nameLength},
		{"long name", `{"name":"` + strings.Repeat("a", 101) + `","sku":"ABC","price_cents":10}`, 400, nameLength},
		{"blank SKU", `{"name":"Mouse","sku":" ","price_cents":10}`, 400, "SKU is required"},
		{"padded SKU", `{"name":"Mouse","sku":" A ","price_cents":10}`, 400, skuLength},
		{"long SKU", `{"name":"Mouse","sku":"` + strings.Repeat("a", 31) + `","price_cents":10}`, 400, skuLength},
		{"punctuation", `{"name":"Mouse","sku":"KB@001","price_cents":10}`, 400, skuFormat},
		{"internal space", `{"name":"Mouse","sku":"KB 001","price_cents":10}`, 400, skuFormat},
		{"missing price", `{"name":"Mouse","sku":"ABC"}`, 400, "Price is required"},
		{"negative price", `{"name":"Mouse","sku":"ABC","price_cents":-1}`, 400, "Price cannot be negative"},
		{"fractional price", `{"name":"Mouse","sku":"ABC","price_cents":1.2}`, 400, badJSON},
		{"duplicate", `{"name":"Mouse","sku":" kb-001 ","price_cents":10}`, 409, "SKU already exists"},
		{"minimum lengths", `{"name":"Pen","sku":"ABC","price_cents":0}`, 201, ""},
		{"valid SKU", `{"name":"Keyboard","sku":"KB-002","price_cents":10}`, 201, ""},
		{"padded maximum lengths", `{"name":" ` + strings.Repeat("猫", 100) + ` ","sku":" ` + strings.Repeat("a", 30) + ` ","price_cents":10}`, 201, ""},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			original := slices.Clone(products)
			lastID := lastProductID
			t.Cleanup(func() { products = original; lastProductID = lastID })
			w := request(router, "POST", path, tc.body)
			var response struct{ Error apiError }
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || response.Error.Message != tc.message {
				t.Errorf("got %d %s, want %d %q", w.Code, w.Body, tc.status, tc.message)
			}
			if tc.status != 201 && len(products) != len(original) {
				t.Error("invalid request inserted a product")
			}
		})
	}
}

func TestProductLimits(t *testing.T) {
	router := newRouter(memoryRepo{})
	const path = "/api/v1/products"
	category := strings.Repeat("猫", 50)
	for _, method := range []string{"POST", "PUT", "PATCH"} {
		for _, tc := range []struct {
			label           string
			price           int64
			category, field string
		}{
			{"both limits", 10_000_000, category, ""},
			{"one cent over", 10_000_001, "Office", "price_cents"},
			{"one rune over", 500, category + "猫", "category"},
		} {
			t.Run(method+"/"+tc.label, func(t *testing.T) {
				original, lastID := slices.Clone(products), lastProductID
				t.Cleanup(func() { products, lastProductID = original, lastID })
				payload := map[string]any{"name": "New stand", "sku": "ST-NEW", "price_cents": tc.price, "category": tc.category}
				url, want := path, 201
				if method != "POST" {
					url += "/1"
					want = 200
					payload["is_active"] = false
				}
				body, err := json.Marshal(payload)
				if err != nil {
					t.Fatal(err)
				}
				w := request(router, method, url, string(body))
				var got struct {
					Success bool
					Data    Product
					Error   *apiError
				}
				if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if tc.field == "" {
					if w.Code != want || !got.Success || got.Data.Category != tc.category || got.Data.PriceCents != tc.price {
						t.Fatalf("%d %s", w.Code, w.Body)
					}
					return
				}
				if w.Code != 400 || got.Success || got.Error == nil || got.Error.Code != "VALIDATION_ERROR" || got.Error.Field != tc.field {
					t.Fatalf("%d %s", w.Code, w.Body)
				}
				if !slices.Equal(original, products) || lastID != lastProductID {
					t.Fatal("rejected request changed product state")
				}
			})
		}
	}
}

func TestEmptyProductList(t *testing.T) {
	original := products
	t.Cleanup(func() { products = original })
	products = []Product{}
	w := request(newRouter(memoryRepo{}), "GET", "/api/v1/products", "")
	var got struct {
		Success bool
		Total   *int
		Data    []Product
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || !got.Success || got.Total == nil || *got.Total != 0 || got.Data == nil || len(got.Data) != 0 {
		t.Fatal(w.Body)
	}
}

func TestProductLifecycle(t *testing.T) {
	original, lastID := slices.Clone(products), lastProductID
	t.Cleanup(func() { products, lastProductID = original, lastID })
	checkLifecycle(t, memoryRepo{})
}
func checkLifecycle(t *testing.T, repo ProductRepository) {
	t.Helper()
	router := newRouter(repo)
	const collection = "/api/v1/products"
	call := func(method, path, body string, status int, code string) Product {
		t.Helper()
		w := request(router, method, path, body)
		if w.Code != status {
			t.Fatalf("%s %s: want %d, got %d %s", method, path, status, w.Code, w.Body)
		}
		if status == http.StatusNoContent {
			if w.Body.Len() != 0 {
				t.Fatal("204 response must be empty")
			}
			return Product{}
		}
		var got struct {
			Success bool
			Data    Product
			Error   *apiError
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if code != "" {
			if got.Success || got.Error == nil || got.Error.Code != code {
				t.Fatalf("expected %s, got %s", code, w.Body)
			}
		} else if !got.Success || got.Error != nil {
			t.Fatalf("unexpected response: %s", w.Body)
		}
		return got.Data
	}
	created := call("POST", collection, `{"name":"Desk Lamp","sku":"DL-101","price_cents":2500}`, 201, "")
	if created.ID <= 0 || !created.IsActive || created.PriceCents != 2500 {
		t.Fatalf("unexpected new product: %+v", created)
	}
	path := collection + "/" + strconv.FormatInt(created.ID, 10)
	if got := call("GET", path, "", 200, ""); got != created {
		t.Fatal("retrieved product differs from POST response")
	}
	call("PATCH", path, `{"price_cents":1999}`, 200, "")
	if got := call("GET", path, "", 200, ""); got.PriceCents != 1999 {
		t.Fatalf("saved price = %d, want 1999", got.PriceCents)
	}
	call("DELETE", path, "", 409, "PRODUCT_ACTIVE")
	call("PATCH", path, `{"is_active":false}`, 200, "")
	call("DELETE", path, "", 204, "")
	call("GET", path, "", 404, "PRODUCT_NOT_FOUND")
}
