package stockflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestTransferValidationAndConcurrency(t *testing.T) {
	pool := testPostgres(t)
	var err error
	var org, product, source, targetA, targetB int64
	org = testOrganization(t, pool, "transfer test")
	if err = pool.QueryRow(t.Context(), "INSERT INTO stockflow.products(org_id,name,sku,price_cents) VALUES($1,'Transfer item','TX-01',100) RETURNING id", org).Scan(&product); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name string
		id   *int64
	}{{"Source", &source}, {"Target A", &targetA}, {"Target B", &targetB}} {
		if err = pool.QueryRow(t.Context(), "INSERT INTO stockflow.warehouses(org_id,name) VALUES($1,$2) RETURNING id", org, item.name).Scan(item.id); err != nil {
			t.Fatal(err)
		}
	}
	repo := &postgresRepo{db: pool, orgID: org}
	if _, err = pool.Exec(t.Context(), "INSERT INTO stockflow.inventory(org_id,product_id,warehouse_id,quantity) VALUES($1,$2,$3,10)", org, product, source); err != nil {
		t.Fatal(err)
	}
	// Use an isolated trigger to force a failure after the source debit.
	trigger := fmt.Sprintf("reject_transfer_%d", org)
	function := fmt.Sprintf("reject_transfer_fn_%d", org)
	_, err = pool.Exec(t.Context(), fmt.Sprintf(`CREATE FUNCTION stockflow.%s() RETURNS trigger LANGUAGE plpgsql AS $body$ BEGIN IF NEW.org_id=%d AND NEW.warehouse_id=%d THEN RAISE EXCEPTION 'forced destination failure'; END IF; RETURN NEW; END $body$`, function, org, targetB))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP FUNCTION IF EXISTS stockflow.%s()", function))
	})
	if _, err = pool.Exec(t.Context(), fmt.Sprintf("CREATE TRIGGER %s BEFORE INSERT OR UPDATE ON stockflow.inventory FOR EACH ROW EXECUTE FUNCTION stockflow.%s()", trigger, function)); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Transfer(t.Context(), TransferRequest{product, source, targetB, 1}); err == nil {
		t.Fatal("expected forced transfer failure")
	}
	if _, err = pool.Exec(t.Context(), fmt.Sprintf("DROP TRIGGER %s ON stockflow.inventory", trigger)); err != nil {
		t.Fatal(err)
	}
	var stock int64
	if err = pool.QueryRow(t.Context(), "SELECT quantity FROM stockflow.inventory WHERE org_id=$1 AND product_id=$2 AND warehouse_id=$3", org, product, source).Scan(&stock); err != nil || stock != 10 {
		t.Fatalf("source after rollback=%d err=%v", stock, err)
	}
	var wg sync.WaitGroup
	outcomes := make(chan error, 2)
	for _, dest := range []int64{targetA, targetB} {
		wg.Add(1)
		go func(d int64) {
			defer wg.Done()
			_, e := repo.Transfer(context.Background(), TransferRequest{product, source, d, 7})
			outcomes <- e
		}(dest)
	}
	wg.Wait()
	close(outcomes)
	success, short := 0, 0
	for e := range outcomes {
		if e == nil {
			success++
		} else if errors.Is(e, errInsufficientStock) {
			short++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || short != 1 {
		t.Fatalf("success=%d insufficient=%d", success, short)
	}
	if err = pool.QueryRow(t.Context(), "SELECT quantity FROM stockflow.inventory WHERE org_id=$1 AND product_id=$2 AND warehouse_id=$3", org, product, source).Scan(&stock); err != nil || stock != 3 {
		t.Fatalf("source=%d err=%v", stock, err)
	}
	var n int
	if err = pool.QueryRow(t.Context(), "SELECT count(*) FROM stockflow.inventory_transfers WHERE org_id=$1", org).Scan(&n); err != nil || n != 1 {
		t.Fatalf("transfer rows=%d err=%v", n, err)
	}
	body := fmt.Sprintf(`{"product_id":%d,"from_warehouse_id":%d,"to_warehouse_id":%d,"quantity":0}`, product, source, targetA)
	w := request(newRouter(repo), "POST", "/api/v1/inventory/transfers", body)
	var responseBody struct{ Error *apiError }
	if w.Code != 400 || json.Unmarshal(w.Body.Bytes(), &responseBody) != nil || responseBody.Error == nil || responseBody.Error.Code != "INVALID_TRANSFER" {
		t.Fatal(w.Code, w.Body)
	}
}
