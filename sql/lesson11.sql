-- Run the whole file in one session. ROLLBACK removes the practice schema.
BEGIN;
CREATE SCHEMA lesson11;
SET LOCAL search_path = lesson11;

-- 1. Each category belongs to one organization.
CREATE TABLE organizations (
    id bigint PRIMARY KEY,
    name text NOT NULL
);
CREATE TABLE categories (
    org_id bigint REFERENCES organizations(id),
    id bigint,
    name text NOT NULL,
    PRIMARY KEY (org_id, id),
    UNIQUE (org_id, name)
);

-- 2. A product can have no category. If assigned, it must belong to the same organization.
CREATE TABLE products (
    id bigint PRIMARY KEY,
    org_id bigint NOT NULL REFERENCES organizations(id),
    category_id bigint,
    name text NOT NULL,
    sku text NOT NULL,
    price_cents bigint NOT NULL CHECK (price_cents BETWEEN 0 AND 10000000),
    UNIQUE (org_id, sku),
    FOREIGN KEY (org_id, category_id) REFERENCES categories(org_id, id)
);

INSERT INTO organizations VALUES (1,'TechStore'), (2,'CoffeeHouse');
INSERT INTO categories VALUES (1,1,'Electronics'), (1,2,'Furniture'), (2,1,'Brewing'), (2,3,'Beans');
INSERT INTO products (id, org_id, category_id, name, sku, price_cents) VALUES
    (1,1,1,'Keyboard','ITEM-01',8999),
    (2,1,NULL,'Cable','CB-001',1250),
    (3,2,1,'Coffee grinder','ITEM-01',4500);

-- 3. Only products with matching categories.
SELECT p.name, c.name AS category
FROM products p
JOIN categories c ON c.org_id = p.org_id AND c.id = p.category_id
WHERE p.org_id = 1;

-- 4. Keep uncategorized products too.
SELECT o.name AS store, p.name, COALESCE(c.name,'Uncategorized') AS category
FROM products p
JOIN organizations o ON o.id = p.org_id
LEFT JOIN categories c ON c.org_id = p.org_id AND c.id = p.category_id
WHERE p.org_id = 1
ORDER BY p.id;

-- 5. Start with categories to include empty ones.
SELECT c.name, COUNT(p.id) AS product_count
FROM categories c
LEFT JOIN products p ON p.org_id = c.org_id AND p.category_id = c.id
WHERE c.org_id = 1
GROUP BY c.org_id, c.id, c.name
ORDER BY c.id;

-- Optional checks: each invalid change must fail for the expected reason.
DO $$
BEGIN
    BEGIN
        UPDATE products SET category_id = 3 WHERE id = 1;
        RAISE EXCEPTION 'Cross-organization assignment succeeded';
    EXCEPTION WHEN foreign_key_violation THEN RAISE NOTICE 'Blocked cross-organization category';
    END;
    BEGIN
        UPDATE products SET sku = 'ITEM-01' WHERE id = 2;
        RAISE EXCEPTION 'Duplicate SKU accepted';
    EXCEPTION WHEN unique_violation THEN RAISE NOTICE 'Blocked duplicate SKU';
    END;
    BEGIN
        UPDATE products SET price_cents = -1 WHERE id = 1;
        RAISE EXCEPTION 'Negative price accepted';
    EXCEPTION WHEN check_violation THEN RAISE NOTICE 'Blocked negative price';
    END;
END $$;
ROLLBACK;
