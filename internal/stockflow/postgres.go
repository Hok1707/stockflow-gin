package stockflow

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Both a pgx pool and a test transaction support these operations.
type database interface {
	Begin(context.Context) (pgx.Tx, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type postgresRepo struct {
	db    database
	orgID int64
}

const productQuery = `
 SELECT p.id,p.name,COALESCE(c.name,''),p.sku,p.price_cents,p.is_active,p.created_at,p.updated_at
 FROM stockflow.products p
 LEFT JOIN stockflow.categories c ON c.org_id=p.org_id AND c.id=p.category_id
 WHERE p.org_id=$1`

func scanProduct(row pgx.Row) (Product, error) {
	var p Product
	err := row.Scan(&p.ID, &p.Name, &p.Category, &p.SKU, &p.PriceCents, &p.IsActive, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, errMissing
	}
	return p, err
}

func (r *postgresRepo) List(ctx context.Context) ([]Product, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := r.db.Query(ctx, productQuery+" ORDER BY p.id", r.orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (r *postgresRepo) Get(ctx context.Context, id int64) (Product, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return scanProduct(r.db.QueryRow(ctx, productQuery+" AND p.id=$2", r.orgID, id))
}

// A failed product write must also roll back any new category.
func (r *postgresRepo) write(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error { return fn(ctx, tx) })
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "products_org_id_sku_key" {
		return errDuplicateSKU
	}
	return err
}

func (r *postgresRepo) categoryID(ctx context.Context, tx pgx.Tx, name string) (*int64, error) {
	if name == "" {
		return nil, nil
	}
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO stockflow.categories(org_id,name) VALUES ($1,$2)
 ON CONFLICT (org_id,name) DO UPDATE SET name=EXCLUDED.name RETURNING id`, r.orgID, name).Scan(&id)
	return &id, err
}

func (r *postgresRepo) Create(ctx context.Context, req CreateProductRequest) (Product, error) {
	var p Product
	err := r.write(ctx, func(ctx context.Context, tx pgx.Tx) error {
		category, err := r.categoryID(ctx, tx, req.Category)
		if err != nil {
			return err
		}
		p, err = scanProduct(tx.QueryRow(ctx, `INSERT INTO stockflow.products(org_id,name,sku,price_cents,category_id)
 VALUES($1,$2,$3,$4,$5)
 RETURNING id,name,$6::text,sku,price_cents,is_active,created_at,updated_at`,
			r.orgID, req.Name, req.SKU, *req.PriceCents, category, req.Category))
		return err
	})
	return p, err
}

// Lock only the product row until the update or deletion commits.
func (r *postgresRepo) lock(ctx context.Context, tx pgx.Tx, id int64) (Product, error) {
	return scanProduct(tx.QueryRow(ctx, productQuery+" AND p.id=$2 FOR UPDATE OF p", r.orgID, id))
}

func (r *postgresRepo) Update(ctx context.Context, id int64, changes ProductChanges) (Product, error) {
	var result Product
	err := r.write(ctx, func(ctx context.Context, tx pgx.Tx) error {
		current, err := r.lock(ctx, tx, id)
		if err != nil {
			return err
		}
		next, err := changes.merge(current)
		if err != nil {
			return err
		}
		if next == current {
			result = current
			return nil
		}
		category, err := r.categoryID(ctx, tx, next.Category)
		if err != nil {
			return err
		}
		result, err = scanProduct(tx.QueryRow(ctx, `UPDATE stockflow.products SET
 name=$3,sku=$4,price_cents=$5,is_active=$6,category_id=$7,updated_at=clock_timestamp()
 WHERE org_id=$1 AND id=$2
 RETURNING id,name,$8::text,sku,price_cents,is_active,created_at,updated_at`,
			r.orgID, id, next.Name, next.SKU, next.PriceCents, next.IsActive, category, next.Category))
		return err
	})
	return result, err
}

func (r *postgresRepo) Delete(ctx context.Context, id int64) error {
	return r.write(ctx, func(ctx context.Context, tx pgx.Tx) error {
		p, err := r.lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.IsActive {
			return errProductActive
		}
		_, err = tx.Exec(ctx, "DELETE FROM stockflow.products WHERE org_id=$1 AND id=$2", r.orgID, id)
		return err
	})
}
