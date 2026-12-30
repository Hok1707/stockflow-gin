-- +goose Up
CREATE SCHEMA stockflow;

CREATE TABLE stockflow.organizations (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE stockflow.categories (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    org_id bigint NOT NULL REFERENCES stockflow.organizations(id),
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 50),
    UNIQUE (org_id, name),
    UNIQUE (org_id, id)
);

CREATE TABLE stockflow.products (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    org_id bigint NOT NULL REFERENCES stockflow.organizations(id),
    category_id bigint,
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 3 AND 100),
    sku text NOT NULL CHECK (sku ~ '^[A-Z0-9-]{3,30}$' AND sku ~ '[A-Z]'),
    price_cents bigint NOT NULL CHECK (price_cents BETWEEN 0 AND 10000000),
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, sku),
    FOREIGN KEY (org_id, category_id) REFERENCES stockflow.categories(org_id, id)
);

-- +goose Down
DROP TABLE stockflow.products;
DROP TABLE stockflow.categories;
DROP TABLE stockflow.organizations;
DROP SCHEMA stockflow;
