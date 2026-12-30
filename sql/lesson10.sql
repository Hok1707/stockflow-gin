-- Run in the stockflow database. Keep practice data separate from future migrations.
BEGIN;
CREATE SCHEMA IF NOT EXISTS lesson10;

CREATE TABLE IF NOT EXISTS lesson10.products (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 3 AND 100),
    sku TEXT NOT NULL UNIQUE,
    category TEXT NOT NULL DEFAULT '' CHECK (char_length(category) <= 50),
    price_cents BIGINT NOT NULL CHECK (price_cents BETWEEN 0 AND 10000000),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Keep existing practice rows when running the lesson again.
INSERT INTO lesson10.products (name, sku, price_cents, is_active) VALUES
    ('Mechanical Keyboard', 'KB-001', 8999, TRUE),
    ('Wireless Mouse', 'MS-001', 2999, TRUE),
    ('USB-C Cable', 'CB-001', 1250, FALSE)
ON CONFLICT (sku) DO NOTHING;
COMMIT;

-- Read active products, most expensive first.
SELECT id, name, sku, price_cents, price_cents / 100.0 AS price_usd
FROM lesson10.products
WHERE is_active
ORDER BY price_cents DESC, id;

-- Practice on a new row. If the SKU is already taken, the transaction fails safely.
BEGIN;
INSERT INTO lesson10.products (name, sku, price_cents)
VALUES ('Desk Lamp', 'LAMP-DEMO', 2500)
RETURNING id, sku, price_cents;

SELECT name, price_cents FROM lesson10.products WHERE sku = 'LAMP-DEMO';

UPDATE lesson10.products
SET price_cents = 1999, is_active = FALSE, updated_at = clock_timestamp()
WHERE sku = 'LAMP-DEMO'
RETURNING sku, price_cents, is_active;

DELETE FROM lesson10.products
WHERE sku = 'LAMP-DEMO' AND NOT is_active
RETURNING sku;

ROLLBACK;
