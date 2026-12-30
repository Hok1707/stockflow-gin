package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"

	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

func health(c *gin.Context) {
	success(c, http.StatusOK, "Service healthy", gin.H{
		"service": "stockflow-api",
		"status":  "ok",
	})
}

func welcome(c *gin.Context) {
	success(c, http.StatusOK, "Welcome to StockFlow API", gin.H{
		"version": "1.0.0",
	})
}

func (h productHandler) listProducts(c *gin.Context) {
	h.listProductsPage(c)
}

func productID(c *gin.Context) (int64, bool) {
	idParam := c.Param("id")

	id, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || id <= 0 {
		c.Error(invalid("id", "Product ID must be a positive integer"))
		return 0, false
	}
	return id, true
}

func (h productHandler) getProductByID(c *gin.Context) {
	id, ok := productID(c)
	if !ok {
		return
	}
	product, err := h.repo.Get(c.Request.Context(), id)
	if err == nil {
		success(c, http.StatusOK, "Product retrieved successfully", product)
		return
	}

	c.Error(err)
}

func (h productHandler) createProduct(c *gin.Context) {
	var req CreateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		var typeErr *json.UnmarshalTypeError
		field := ""
		if errors.As(err, &typeErr) {
			field = typeErr.Field
		}
		c.Error(invalid(field, "Invalid JSON or field type"))
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Category = strings.TrimSpace(req.Category)
	req.SKU = strings.ToUpper(strings.TrimSpace(req.SKU))

	if err := req.Validate(); err != nil {
		c.Error(err)
		return
	}

	product, err := h.repo.Create(c.Request.Context(), req)
	if err != nil {
		c.Error(err)
		return
	}

	c.Header("Location", "/api/v1/products/"+strconv.FormatInt(product.ID, 10))
	success(c, http.StatusCreated, "Product created successfully", product)
}

func newRouter(repo ProductRepository) *gin.Engine {
	h := productHandler{repo: repo}
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(requestLog, handleErrors, gin.CustomRecovery(func(c *gin.Context, cause any) {
		c.Abort()
		c.Error(errors.New("handler panicked"))
	}))
	router.NoRoute(func(c *gin.Context) {
		failure(c, http.StatusNotFound, apiError{Code: "ROUTE_NOT_FOUND", Message: "Route not found"})
	})
	router.NoMethod(func(c *gin.Context) {
		failure(c, http.StatusMethodNotAllowed, apiError{Code: "METHOD_NOT_ALLOWED", Message: "Method not allowed"})
	})
	router.GET("/health", health)
	router.GET("/", welcome)
	router.GET("/api/v1/products", h.listProducts)
	router.GET("/api/v1/products/:id", h.getProductByID)

	router.POST("/api/v1/products", h.createProduct)
	router.PUT("/api/v1/products/:id", h.updateProduct)
	router.PATCH("/api/v1/products/:id", h.updateProduct)
	router.DELETE("/api/v1/products/:id", h.deleteProduct)
	router.POST("/api/v1/inventory/transfers", h.createTransfer)
	return router
}

func run(ctx context.Context) error {
	pool, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	orgID, err := strconv.ParseInt(os.Getenv("STOCKFLOW_ORG_ID"), 10, 64)
	if err != nil || orgID <= 0 {
		return errors.New("set STOCKFLOW_ORG_ID to a positive organization ID")
	}
	var exists bool
	check, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = pool.QueryRow(check, "SELECT EXISTS(SELECT 1 FROM stockflow.organizations WHERE id=$1)", orgID).Scan(&exists)
	cancel()
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("STOCKFLOW_ORG_ID does not exist")
	}
	router := newRouter(&postgresRepo{db: pool, orgID: orgID})
	router.GET("/ready", readiness(pool.Ping))
	port := os.Getenv("STOCKFLOW_PORT")
	if port == "" {
		port = "8081"
	}
	server := &http.Server{
		Addr: "127.0.0.1:" + port, Handler: router,
		ReadHeaderTimeout: 5 * time.Second,
	}
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServe() }()
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
		// The signal context is already canceled. Give active requests their own deadline.
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			server.Close()
			return err
		}
		return nil
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}
