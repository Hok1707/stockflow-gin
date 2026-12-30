package stockflow

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	errInsufficientStock = errors.New("Insufficient stock")
	errSameWarehouse     = errors.New("Source and destination warehouses must differ")
	errInvalidTransfer   = errors.New("Transfer quantity must be positive")
)

type InventoryBalance struct {
	ProductID   int64 `json:"product_id"`
	WarehouseID int64 `json:"warehouse_id"`
	Quantity    int64 `json:"quantity"`
}
type TransferRequest struct {
	ProductID       int64 `json:"product_id"`
	FromWarehouseID int64 `json:"from_warehouse_id"`
	ToWarehouseID   int64 `json:"to_warehouse_id"`
	Quantity        int64 `json:"quantity"`
}
type InventoryTransfer struct {
	ID              int64     `json:"id"`
	ProductID       int64     `json:"product_id"`
	FromWarehouseID int64     `json:"from_warehouse_id"`
	ToWarehouseID   int64     `json:"to_warehouse_id"`
	Quantity        int64     `json:"quantity"`
	CreatedAt       time.Time `json:"created_at"`
}

// Transfer moves all requested units or none. Source is locked before its balance changes.
func (r *postgresRepo) Transfer(ctx context.Context, req TransferRequest) (InventoryTransfer, error) {
	if req.Quantity <= 0 {
		return InventoryTransfer{}, errInvalidTransfer
	}
	if req.FromWarehouseID == req.ToWarehouseID {
		return InventoryTransfer{}, errSameWarehouse
	}
	var result InventoryTransfer
	err := r.write(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var available int64
		err := tx.QueryRow(ctx, `SELECT quantity FROM stockflow.inventory
 WHERE org_id=$1 AND product_id=$2 AND warehouse_id=$3 FOR UPDATE`,
			r.orgID, req.ProductID, req.FromWarehouseID).Scan(&available)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInsufficientStock
		}
		if err != nil {
			return err
		}
		if available < req.Quantity {
			return errInsufficientStock
		}
		tag, err := tx.Exec(ctx, `UPDATE stockflow.inventory
 SET quantity=quantity-$4,updated_at=clock_timestamp()
 WHERE org_id=$1 AND product_id=$2 AND warehouse_id=$3 AND quantity >= $4`,
			r.orgID, req.ProductID, req.FromWarehouseID, req.Quantity)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errInsufficientStock
		}
		_, err = tx.Exec(ctx, `INSERT INTO stockflow.inventory(org_id,product_id,warehouse_id,quantity)
 VALUES($1,$2,$3,$4)
 ON CONFLICT(org_id,product_id,warehouse_id)
 DO UPDATE SET quantity=stockflow.inventory.quantity+EXCLUDED.quantity,updated_at=clock_timestamp()`,
			r.orgID, req.ProductID, req.ToWarehouseID, req.Quantity)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO stockflow.inventory_transfers(org_id,product_id,from_warehouse_id,to_warehouse_id,quantity)
 VALUES($1,$2,$3,$4,$5) RETURNING id,product_id,from_warehouse_id,to_warehouse_id,quantity,created_at`,
			r.orgID, req.ProductID, req.FromWarehouseID, req.ToWarehouseID, req.Quantity).
			Scan(&result.ID, &result.ProductID, &result.FromWarehouseID, &result.ToWarehouseID, &result.Quantity, &result.CreatedAt)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return InventoryTransfer{}, fmt.Errorf("unknown product or warehouse: %w", err)
	}
	return result, err
}

func (h productHandler) createTransfer(c *gin.Context) {
	var req TransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(invalid("", "Invalid transfer request"))
		return
	}
	if req.ProductID <= 0 || req.FromWarehouseID <= 0 || req.ToWarehouseID <= 0 {
		c.Error(invalid("", "IDs must be positive integers"))
		return
	}
	result, err := h.repo.(*postgresRepo).Transfer(c.Request.Context(), req)
	if err != nil {
		c.Error(err)
		return
	}
	success(c, http.StatusCreated, "Inventory transferred successfully", result)
}
