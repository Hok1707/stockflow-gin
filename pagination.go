package main

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type ProductListQuery struct {
	Limit  int
	Offset int
	Search string
	Active *bool
}
type pageMeta struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

func parseProductListQuery(c *gin.Context) (ProductListQuery, error) {
	q := ProductListQuery{Limit: 20}
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return q, invalid("limit", "Limit must be between 1 and 100")
		}
		q.Limit = n
	}
	if raw := c.Query("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return q, invalid("offset", "Offset must be zero or greater")
		}
		q.Offset = n
	}
	q.Search = strings.TrimSpace(c.Query("search"))
	if raw := c.Query("active"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return q, invalid("active", "Active must be true or false")
		}
		q.Active = &value
	}
	return q, nil
}
func (r *postgresRepo) ListPage(ctx context.Context, q ProductListQuery) ([]Product, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conditions := []string{"p.org_id=$1"}
	args := []any{r.orgID}
	if q.Active != nil {
		args = append(args, *q.Active)
		conditions = append(conditions, fmt.Sprintf("p.is_active=$%d", len(args)))
	}
	if q.Search != "" {
		args = append(args, "%"+q.Search+"%")
		conditions = append(conditions, fmt.Sprintf("(p.name ILIKE $%d OR p.sku ILIKE $%d OR c.name ILIKE $%d)", len(args), len(args), len(args)))
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	var total int
	countSQL := "SELECT count(*) FROM stockflow.products p LEFT JOIN stockflow.categories c ON c.org_id=p.org_id AND c.id=p.category_id" + where
	if err := r.db.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, q.Limit, q.Offset)
	query := productQuery + strings.ReplaceAll(where, " WHERE ", " AND ") // productQuery already filters organization
	query += fmt.Sprintf(" ORDER BY p.id LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, p)
	}
	return items, total, rows.Err()
}
func (h productHandler) listProductsPage(c *gin.Context) {
	q, err := parseProductListQuery(c)
	if err != nil {
		c.Error(err)
		return
	}
	repo, ok := h.repo.(interface {
		ListPage(context.Context, ProductListQuery) ([]Product, int, error)
	})
	if !ok {
		c.Error(fmt.Errorf("repository does not support paginated product listing"))
		return
	}
	items, total, err := repo.ListPage(c.Request.Context(), q)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, response{Success: true, Message: "Products retrieved successfully", Data: items, Total: &total, Meta: &pageMeta{q.Limit, q.Offset}})
}

// Keep the test repository behavior aligned with PostgreSQL pagination.
func (memoryRepo) ListPage(_ context.Context, q ProductListQuery) ([]Product, int, error) {
	productsMu.RLock()
	defer productsMu.RUnlock()
	filtered := make([]Product, 0, len(products))
	needle := strings.ToLower(q.Search)
	for _, p := range products {
		if q.Active != nil && p.IsActive != *q.Active {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(p.Name+" "+p.SKU+" "+p.Category), needle) {
			continue
		}
		filtered = append(filtered, p)
	}
	total := len(filtered)
	if q.Offset >= total {
		return []Product{}, total, nil
	}
	end := min(q.Offset+q.Limit, total)
	return filtered[q.Offset:end], total, nil
}
