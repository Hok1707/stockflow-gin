package stockflow

import (
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestPaginationQueryValidation(t *testing.T) {
	for _, tc := range []struct {
		query string
		valid bool
	}{
		{"", true}, {"?limit=1&offset=0", true}, {"?limit=100", true},
		{"?limit=0", false}, {"?limit=101", false}, {"?limit=x", false},
		{"?offset=-1", false}, {"?offset=x", false}, {"?active=maybe", false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			c, _ := gin.CreateTestContext(nil)
			c.Request = httptest.NewRequest("GET", "/api/v1/products"+tc.query, nil)
			_, err := parseProductListQuery(c)
			if (err == nil) != tc.valid {
				t.Fatalf("query %q err=%v", tc.query, err)
			}
		})
	}
}

func TestPostgresPagination(t *testing.T) {
	pool := testPostgres(t)
	org := testOrganization(t, pool, "pagination test")
	var err error
	for i := 1; i <= 5; i++ {
		if _, err = pool.Exec(t.Context(), "INSERT INTO stockflow.products(org_id,name,sku,price_cents,is_active) VALUES($1,$2,$3,100,$4)", org, fmt.Sprintf("Product %d", i), fmt.Sprintf("PG-%02d", i), i%2 == 1); err != nil {
			t.Fatal(err)
		}
	}
	repo := &postgresRepo{db: pool, orgID: org}
	items, total, err := repo.ListPage(t.Context(), ProductListQuery{Limit: 2, Offset: 1})
	if err != nil || total != 5 || len(items) != 2 || items[0].Name != "Product 2" {
		t.Fatalf("items=%+v total=%d err=%v", items, total, err)
	}
	active := true
	items, total, err = repo.ListPage(t.Context(), ProductListQuery{Limit: 10, Active: &active, Search: "PG-"})
	if err != nil || total != 3 || len(items) != 3 {
		t.Fatalf("filtered items=%d total=%d err=%v", len(items), total, err)
	}
}
