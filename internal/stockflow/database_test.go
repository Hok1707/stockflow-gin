package stockflow

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReadiness(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		text   string
	}{
		{nil, 200, "Service ready"},
		{errors.New("private detail"), 503, "DATABASE_UNAVAILABLE"},
	} {
		router := newRouter(memoryRepo{})
		router.GET("/ready", readiness(func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("missing ping deadline")
			}
			return tc.err
		}))
		w := request(router, "GET", "/ready", "")
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.text) || strings.Contains(w.Body.String(), "private detail") {
			t.Fatal(w.Code, w.Body)
		}
	}
}

func TestPostgresConnection(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	pool := testPostgres(t)
	var db string
	var count int64
	if err := pool.QueryRow(ctx, "SELECT current_database(), count(*) FROM stockflow.products").Scan(&db, &count); err != nil {
		t.Fatal(err)
	}
	if db != "stockflow" {
		t.Fatalf("unexpected database %q", db)
	}
	t.Logf("database=%s products=%d", db, count)
}

func TestPostgresRepository(t *testing.T) {
	ctx := t.Context()
	pool := testPostgres(t)
	var err error
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	makeRepo := func() *postgresRepo {
		var id int64
		if err := tx.QueryRow(ctx, "INSERT INTO stockflow.organizations(name) VALUES('Test') RETURNING id").Scan(&id); err != nil {
			t.Fatal(err)
		}
		return &postgresRepo{db: tx, orgID: id}
	}
	a, b := makeRepo(), makeRepo()
	checkLifecycle(t, a)
	req := validProductRequest()
	req.Category = "Office"
	p, err := a.Create(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Create(ctx, req); err != nil {
		t.Fatal(err)
	}
	req.Category = "Rollback"
	if _, err = a.Create(ctx, req); !errors.Is(err, errDuplicateSKU) {
		t.Fatalf("duplicate: %v", err)
	}
	var n int
	if err = tx.QueryRow(ctx, "SELECT count(*) FROM stockflow.categories WHERE org_id=$1", a.orgID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("categories: %d %v", n, err)
	}
	if _, err = b.Get(ctx, p.ID); !errors.Is(err, errMissing) {
		t.Fatal("cross-org read", err)
	}
	if _, err = b.Update(ctx, p.ID, ProductChanges{Category: new(string)}); !errors.Is(err, errMissing) {
		t.Fatal("cross-org edit", err)
	}
	if err = b.Delete(ctx, p.ID); !errors.Is(err, errMissing) {
		t.Fatal("cross-org delete", err)
	}
	list, err := a.List(ctx)
	if err != nil || len(list) != 1 || list[0].Category != "Office" {
		t.Fatal(list, err)
	}
	w := request(newRouter(a), "PUT", "/api/v1/products/"+strconv.FormatInt(p.ID, 10), `{"name":"Lamp","sku":"LP-01","price_cents":0,"is_active":false}`)
	got, err := a.Get(ctx, p.ID)
	if w.Code != 200 || err != nil || got.Category != "" || got.IsActive || got.PriceCents != 0 {
		t.Fatal(w.Body, got, err)
	}
}

// testPostgres keeps DB-backed tests opt-in so the normal unit suite needs no
// running database. Each test gets its own pool and closes it automatically.
func testPostgres(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("STOCKFLOW_TEST_DB") != "1" {
		t.Skip("set STOCKFLOW_TEST_DB=1 to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	pool, err := openDatabase(ctx)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// testOrganization scopes fixture rows to one test and removes dependent rows
// in foreign-key order. Cleanup errors should be visible, not silently ignored.
func testOrganization(t *testing.T, pool *pgxpool.Pool, name string) int64 {
	t.Helper()
	var orgID int64
	if err := pool.QueryRow(t.Context(), "INSERT INTO stockflow.organizations(name) VALUES($1) RETURNING id", name).Scan(&orgID); err != nil {
		t.Fatalf("create test organization: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, query := range []string{
			"DELETE FROM stockflow.inventory_transfers WHERE org_id=$1",
			"DELETE FROM stockflow.inventory WHERE org_id=$1",
			"DELETE FROM stockflow.products WHERE org_id=$1",
			"DELETE FROM stockflow.warehouses WHERE org_id=$1",
			"DELETE FROM stockflow.categories WHERE org_id=$1",
			"DELETE FROM stockflow.organizations WHERE id=$1",
		} {
			if _, err := pool.Exec(ctx, query, orgID); err != nil {
				t.Errorf("clean test organization %d: %v", orgID, err)
				return
			}
		}
	})
	return orgID
}
