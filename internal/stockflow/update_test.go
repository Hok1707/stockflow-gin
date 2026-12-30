package stockflow

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestProductEdits(t *testing.T) {
	original, lastID := slices.Clone(products), lastProductID
	t.Cleanup(func() { products, lastProductID = original, lastID })
	r := newRouter(memoryRepo{})
	check := func(method, id, body string, status int) {
		t.Helper()
		w := request(r, method, "/api/v1/products"+id, body)
		if w.Code != status || (status == 204 && w.Body.Len() != 0) {
			t.Fatalf("%s %s %s: got %d %s, want %d", method, id, body, w.Code, w.Body, status)
		}
	}
	check("PATCH", "/1", `{"price_cents":0,"is_active":false}`, 200)
	p, _ := findProduct(1)
	if p.PriceCents != 0 || p.IsActive || p.Name != original[0].Name || p.SKU != original[0].SKU || p.CreatedAt != original[0].CreatedAt {
		t.Fatal(p)
	}
	for _, body := range []string{`{}`, `{"id":2}`, `{"name":null}`, `{"price_cents":-1}`, `{"is_active":"false"}`, `{"sku":" A "}`, `{"name":"New"}{}`} {
		check("PATCH", "/1", body, 400)
	}
	check("PATCH", "/1", `{"name":"Changed","sku":" ms-001 "}`, 409)
	check("PUT", "/1", `{"name":"New"}`, 400)
	if got, _ := findProduct(1); got != p {
		t.Fatal("failed edit changed product")
	}
	body := `{"name":" New keyboard ","sku":" kb-001 ","price_cents":200,"is_active":true}`
	check("PUT", "/1", body, 200)
	replaced, _ := findProduct(1)
	if replaced.Name != "New keyboard" || replaced.SKU != "KB-001" || replaced.PriceCents != 200 || !replaced.IsActive || replaced.CreatedAt != p.CreatedAt {
		t.Fatal(replaced)
	}
	check("PUT", "/1", body, 200)
	if got, _ := findProduct(1); got != replaced {
		t.Fatal("repeated PUT changed product")
	}
	check("DELETE", "/2", "", 409)
	if got, ok := findProduct(2); !ok || got != original[1] {
		t.Fatal("rejected deletion changed the active product")
	}
	check("PATCH", "/2", `{"is_active":false}`, 200)
	check("DELETE", "/2", "", 204)
	check("GET", "/2", "", 404)
	check("DELETE", "/3", "", 204)
	check("GET", "/3", "", 404)
	for method, payload := range map[string]string{"DELETE": "", "PATCH": body, "PUT": body} {
		check(method, "/3", payload, 404)
		check(method, "/abc", payload, 400)
	}
	check("POST", "", `{"name":"Stand","sku":"ST-002","price_cents":50}`, 201)
	check("GET", "/4", "", 200)
	check("GET", "/3", "", 404)
}

func TestProductCategory(t *testing.T) {
	original, lastID := slices.Clone(products), lastProductID
	t.Cleanup(func() { products, lastProductID = original, lastID })
	router := newRouter(memoryRepo{})
	path := "/api/v1/products"
	send := func(method, body string, status int, want string) Product {
		t.Helper()
		w := request(router, method, path, body)
		if w.Code != status {
			t.Fatalf("%s: got %d %s, want %d", method, w.Code, w.Body, status)
		}
		var response struct{ Data Product }
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response.Data.Category != want || !strings.Contains(w.Body.String(), `"category":`) {
			t.Fatalf("%s: want category %q, got %s", method, want, w.Body)
		}
		return response.Data
	}
	before := send("POST", `{"name":"Stand","sku":"ST-2","price_cents":1500,"category":" Accessories "}`, 201, "Accessories")
	path += "/4"
	after := send("PATCH", `{"category":" Office "}`, 200, "Office")
	before.Category = "Office"
	before.UpdatedAt = after.UpdatedAt
	if before != after {
		t.Fatalf("category edit changed other fields: %+v", after)
	}
	send("GET", "", 200, "Office")
	send("PATCH", `{"price_cents":0}`, 200, "Office")
	send("PATCH", `{"category":""}`, 200, "")
	send("PUT", `{"name":"Stand","sku":"ST-2","price_cents":100,"is_active":true,"category":"Desk"}`, 200, "Desk")
	for _, body := range []string{`{"category":null}`, `{"category":123}`} {
		if w := request(router, "PATCH", path, body); w.Code != 400 {
			t.Fatal(w.Code, w.Body)
		}
	}
	if w := request(router, "PUT", path, `{"name":"Stand","sku":"ST-2","price_cents":100,"category":"Desk"}`); w.Code != 400 {
		t.Fatal(w.Code, w.Body)
	}
	send("GET", "", 200, "Desk")
	send("PUT", `{"name":"Stand","sku":"ST-2","price_cents":100,"is_active":true}`, 200, "")
}
