-- Run the whole script together. ROLLBACK keeps the original products intact.
BEGIN;

-- 1. Keep only active products.
SELECT name FROM lesson10.products WHERE is_active ORDER BY id;

-- 2. Compare cents and display dollars.
SELECT name, price_cents / 100.0 AS usd
FROM lesson10.products WHERE price_cents > 2000 ORDER BY id;

-- 3. Break price ties using the smallest ID.
SELECT name, price_cents FROM lesson10.products
ORDER BY price_cents DESC, id LIMIT 1;

-- 4. Count active and inactive products together.
SELECT COUNT(*) AS total_products FROM lesson10.products;

-- 5. Insert a new monitor. A duplicate SKU aborts the transaction.
INSERT INTO lesson10.products (name, sku, category, price_cents)
VALUES ('Gaming Monitor', 'MON-010', 'Electronics', 29999)
RETURNING sku, price_cents, is_active;

-- 6. Change the price and refresh the timestamp.
UPDATE lesson10.products SET price_cents = 24999, updated_at = clock_timestamp()
WHERE sku = 'MON-010' RETURNING sku, price_cents;

-- 7. Deactivate first, then delete only the inactive monitor.
UPDATE lesson10.products SET is_active = FALSE, updated_at = clock_timestamp()
WHERE sku = 'MON-010' RETURNING sku, is_active;

DELETE FROM lesson10.products WHERE sku = 'MON-010' AND NOT is_active
RETURNING sku;

ROLLBACK;
