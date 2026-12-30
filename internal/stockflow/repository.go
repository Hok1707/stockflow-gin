package stockflow

import "context"

// Each repository serves one organization. HTTP handlers never accept an org ID from the body.
type ProductRepository interface {
	ListPage(context.Context, ProductListQuery) ([]Product, int, error)
	Get(context.Context, int64) (Product, error)
	Create(context.Context, CreateProductRequest) (Product, error)
	Update(context.Context, int64, ProductChanges) (Product, error)
	Delete(context.Context, int64) error
	Transfer(context.Context, TransferRequest) (InventoryTransfer, error)
}

type productHandler struct{ repo ProductRepository }
