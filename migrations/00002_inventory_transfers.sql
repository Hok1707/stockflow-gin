-- +goose Up
ALTER TABLE stockflow.products ADD CONSTRAINT products_org_id_id_key UNIQUE (org_id, id);

CREATE TABLE stockflow.warehouses (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    org_id bigint NOT NULL REFERENCES stockflow.organizations(id),
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
    UNIQUE (org_id, name),
    UNIQUE (org_id, id)
);

CREATE TABLE stockflow.inventory (
    org_id bigint NOT NULL,
    product_id bigint NOT NULL,
    warehouse_id bigint NOT NULL,
    quantity bigint NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, product_id, warehouse_id),
    FOREIGN KEY (org_id, product_id)
        REFERENCES stockflow.products(org_id, id),
    FOREIGN KEY (org_id, warehouse_id)
        REFERENCES stockflow.warehouses(org_id, id)
);

CREATE TABLE stockflow.inventory_transfers (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    org_id bigint NOT NULL,
    product_id bigint NOT NULL,
    from_warehouse_id bigint NOT NULL,
    to_warehouse_id bigint NOT NULL,
    quantity bigint NOT NULL CHECK (quantity > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (from_warehouse_id <> to_warehouse_id),
    FOREIGN KEY (org_id, product_id)
        REFERENCES stockflow.products(org_id, id),
    FOREIGN KEY (org_id, from_warehouse_id)
        REFERENCES stockflow.warehouses(org_id, id),
    FOREIGN KEY (org_id, to_warehouse_id)
        REFERENCES stockflow.warehouses(org_id, id)
);

-- +goose Down
DROP TABLE stockflow.inventory_transfers;
DROP TABLE stockflow.inventory;
DROP TABLE stockflow.warehouses;
ALTER TABLE stockflow.products DROP CONSTRAINT products_org_id_id_key;
