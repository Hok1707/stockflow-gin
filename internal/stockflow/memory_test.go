package stockflow

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

// Only the legacy fixture tests use the in-memory catalog.
type memoryRepo struct{}

func (memoryRepo) Get(_ context.Context, id int64) (Product, error) {
	p, ok := findProduct(id)
	if !ok {
		return Product{}, errMissing
	}
	return p, nil
}
func (memoryRepo) Create(_ context.Context, req CreateProductRequest) (Product, error) {
	p, ok := insertProduct(req.Name, req.SKU, req.Category, *req.PriceCents)
	if !ok {
		return Product{}, errDuplicateSKU
	}
	return p, nil
}

var productsMu sync.RWMutex

var lastProductID = int64(3)
var seedTime = time.Now().UTC()
var products = []Product{
	{
		ID:         1,
		Name:       "Mechanical Keyboard",
		SKU:        "KB-001",
		PriceCents: 8999,
		IsActive:   true,
		CreatedAt:  seedTime,
		UpdatedAt:  seedTime,
	},
	{
		ID:         2,
		Name:       "Wireless Mouse",
		SKU:        "MS-001",
		PriceCents: 2999,
		IsActive:   true,
		CreatedAt:  seedTime,
		UpdatedAt:  seedTime,
	},
	{
		ID:         3,
		Name:       "USB-C Cable",
		SKU:        "CB-001",
		PriceCents: 1250,
		IsActive:   false,
		CreatedAt:  seedTime,
		UpdatedAt:  seedTime,
	},
}

func findProduct(id int64) (Product, bool) {
	productsMu.RLock()
	defer productsMu.RUnlock()

	for _, product := range products {
		if product.ID == id {
			return product, true
		}
	}
	return Product{}, false
}

func insertProduct(name, sku, category string, priceCents int64) (Product, bool) {
	productsMu.Lock()
	defer productsMu.Unlock()

	for _, product := range products {
		if product.SKU == sku {
			return Product{}, false
		}

	}

	lastProductID++
	now := time.Now().UTC()
	product := Product{
		ID:         lastProductID,
		Name:       name,
		SKU:        sku,
		Category:   category,
		PriceCents: priceCents,
		IsActive:   true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	products = append(products, product)
	return product, true
}
func (memoryRepo) Update(_ context.Context, id int64, changes ProductChanges) (Product, error) {
	productsMu.Lock()
	defer productsMu.Unlock()

	for i, current := range products {
		if current.ID != id {
			continue
		}
		next, err := changes.merge(current)
		if err != nil {
			return Product{}, err
		}
		for _, other := range products {
			if other.ID != id && other.SKU == next.SKU {
				return Product{}, errDuplicateSKU
			}
		}
		if next != current {
			next.UpdatedAt = time.Now().UTC()
			products[i] = next
		}
		return next, nil
	}
	return Product{}, errMissing
}

func (memoryRepo) Delete(_ context.Context, id int64) error {
	productsMu.Lock()
	defer productsMu.Unlock()
	for i, p := range products {
		if p.ID == id {
			if p.IsActive {
				return errProductActive
			}
			products = slices.Delete(products, i, i+1)
			return nil
		}
	}
	return errMissing
}

func (memoryRepo) Transfer(context.Context, TransferRequest) (InventoryTransfer, error) {
	return InventoryTransfer{}, errors.New("test repository does not implement transfers")
}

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
